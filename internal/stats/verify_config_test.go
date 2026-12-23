package stats

import (
	"testing"

	"caipiao/internal/model"
	"caipiao/internal/strategy"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerifyWithConfigStrategyIsolation(t *testing.T) {
	balls := ssqBalls()
	draws := verifyDraws(80, "ssq", balls)
	req := StatsRequest{LotteryCode: "ssq", Window: "effective"}

	base, err := Verify(draws, balls, req, 10)
	require.NoError(t, err)

	cfg := strategy.Default()
	cfg.Strategy = "omit"
	cfg.PickCount = 8
	cfg.SumSigma = 0.4
	cfg.DistinctExtra = false
	cfg.BandMinPer = 2

	res, err := VerifyWithConfig(draws, balls, req, 10, "", cfg)
	require.NoError(t, err)
	assert.Equal(t, cfg, res.StrategyCfg)
	assert.Equal(t, "omit", res.Strategy)
	assert.Equal(t, 8, res.PickCount)
	assert.Equal(t, 80, res.Summary.TotalPicks)
	assert.Equal(t, int64(80*2), res.Summary.TotalCost)
	for _, p := range res.Periods {
		assert.Len(t, p.Picks, 8)
		assert.Equal(t, int64(16), p.Cost)
	}

	// 固定业务不受策略参数影响：奖级描述、复式理论概率、单注理论命中期望完全一致
	assert.Equal(t, base.PrizeRule, res.PrizeRule)
	assert.Equal(t, base.Summary.ExpectedPerPick, res.Summary.ExpectedPerPick)
	require.Len(t, res.Compound, len(base.Compound))
	for i := range base.Compound {
		assert.Equal(t, base.Compound[i].Combos, res.Compound[i].Combos)
		assert.Equal(t, base.Compound[i].TheoreticalAnyProb, res.Compound[i].TheoreticalAnyProb)
		assert.Equal(t, base.Compound[i].TheoreticalJackpotProb, res.Compound[i].TheoreticalJackpotProb)
		assert.Equal(t, base.Compound[i].FixedROI, res.Compound[i].FixedROI)
	}

	// 确定性
	res2, err := VerifyWithConfig(draws, balls, req, 10, "", cfg)
	require.NoError(t, err)
	assert.Equal(t, res.Periods, res2.Periods)

	// 默认参数与历史 Verify 完全一致（回归保护）
	base2, err := VerifyWithConfig(draws, balls, req, 10, "", strategy.Default())
	require.NoError(t, err)
	assert.Equal(t, base.Periods, base2.Periods)
	assert.Equal(t, base.Summary, base2.Summary)
}

func TestVerifyConfigAffectsGeneration(t *testing.T) {
	balls := []model.BallSpec{{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}}
	draws := verifyDraws(40, "ssq", balls)
	req := StatsRequest{LotteryCode: "ssq", Window: "effective"}

	a, err := VerifyWithConfig(draws, balls, req, 5, "", strategy.Default())
	require.NoError(t, err)

	tight := strategy.Default()
	tight.SumSigma = 0.4
	tight.HyperSigma = 0.4
	b, err := VerifyWithConfig(draws, balls, req, 5, "", tight)
	require.NoError(t, err)
	assert.NotEqual(t, a.Periods[0].Picks, b.Periods[0].Picks)

	// 窄形态下主球位和值应更贴近理论中心
	mean := 6.0 * (1 + 33) / 2.0
	avgDev := func(res *VerifyResult) float64 {
		total, n := 0.0, 0
		for _, p := range res.Periods {
			for _, pk := range p.Picks {
				sum := 0
				for _, v := range pk.Groups[0] {
					sum += v
				}
				total += absFloat(float64(sum) - mean)
				n++
			}
		}
		return total / float64(n)
	}
	assert.Less(t, avgDev(b), avgDev(a), "收紧 σ 后平均和值偏离应下降")
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

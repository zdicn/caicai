package stats

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// syntheticSSQ 用确定性 RNG 生成均匀随机开奖，用于验证实验室不变量
func syntheticSSQ(n int) []model.Draw {
	rng := newVerifyRNG(verifySeed("synthetic-ssq-v1"))
	balls := ssqBalls()
	out := make([]model.Draw, 0, n)
	for i := 0; i < n; i++ {
		m := sampleWithoutReplacement(rng, balls[0].Min, balls[0].Max, balls[0].Count)
		e := sampleWithoutReplacement(rng, balls[1].Min, balls[1].Max, balls[1].Count)
		nums := make([]string, len(m))
		for j, v := range m {
			nums[j] = fmt.Sprintf("%02d", v)
		}
		out = append(out, model.Draw{
			LotteryCode: "ssq",
			Issue:       fmt.Sprintf("2026%03d", i+1),
			DrawDate:    fmt.Sprintf("2026-%02d-%02d", i/28+1, i%28+1),
			Numbers:     joinComma(nums),
			Special:     fmt.Sprintf("%02d", e[0]),
		})
	}
	return out
}

func joinComma(a []string) string {
	s := ""
	for i, v := range a {
		if i > 0 {
			s += ","
		}
		s += v
	}
	return s
}

func TestCommunityLabInvariants(t *testing.T) {
	draws := syntheticSSQ(120)
	balls := ssqBalls()
	res, err := CommunityLab(draws, balls, StatsRequest{LotteryCode: "ssq"}, 60, "", 5)
	require.NoError(t, err)
	require.Equal(t, 60, res.Rounds)
	require.Len(t, res.Strategies, len(CommunityMethods()))

	idx := map[string]CommunityStrategyRow{}
	for _, r := range res.Strategies {
		idx[r.ID] = r
		require.Greater(t, r.ExactWinProb, 0.0)
		require.Less(t, r.ExactWinProb, 1.0)
		require.LessOrEqual(t, r.WilsonCI[0], r.RoundWinRate)
		require.LessOrEqual(t, r.RoundWinRate, r.WilsonCI[1])
		require.Less(t, r.NormalROI, 0.0, "常态 ROI 必须为负")
		require.GreaterOrEqual(t, r.McNemarVsRandomP, 0.0)
		require.LessOrEqual(t, r.McNemarVsRandomP, 1.0)
	}
	// 副球位去重带来可证结构增益
	require.Greater(t, idx["random_dedup"].ExactWinProb, idx["random_plain"].ExactWinProb)
	require.Greater(t, idx["random_dedup"].StructureGain, idx["random_plain"].StructureGain)
	// 前视偏差演示：作弊口径必然 100%
	require.Equal(t, 1.0, res.Leakage.LeakedRoundWinRate)
	require.Less(t, res.Leakage.HonestRoundWinRate, 0.7)
	// 可复现
	res2, err := CommunityLab(draws, balls, StatsRequest{LotteryCode: "ssq"}, 60, "", 5)
	require.NoError(t, err)
	require.Equal(t, res.Strategies, res2.Strategies)
}

func TestExpandDantuoSemantics(t *testing.T) {
	front := []int{1, 2, 4, 7, 10, 14, 16, 18, 23, 26, 32}
	back := []int{2, 4, 6, 9, 12}
	// 双色球 6+1：前 2 胆 + 6 拖、后 1 胆 + 2 拖 → C(6,4)×C(2,0)=15 注
	picks := expandDantuo(front, 2, 6, back, 1, 2, 4, 0, false)
	require.Len(t, picks, 15)
	for _, g := range picks {
		require.Len(t, g[0], 6)
		require.Len(t, g[1], 1)
		require.Contains(t, g[0], 1)
		require.Contains(t, g[0], 2)
		require.Contains(t, g[1], 2)
	}
	// 大乐透 5+2：前 2 胆 + 8 拖、后 1 胆 + 3 拖 → C(8,3)×C(3,1)=168 注
	picks = expandDantuo(front, 2, 8, back, 1, 3, 3, 1, false)
	require.Len(t, picks, 168)
	for _, g := range picks {
		require.Len(t, g[0], 5)
		require.Len(t, g[1], 2)
		require.Contains(t, g[0], 1)
		require.Contains(t, g[0], 2)
		require.Contains(t, g[1], 2)
	}
}

func TestDantuoExactMatchesExpandedDP(t *testing.T) {
	date := "2026-12-21"
	front := []int{1, 2, 4, 7, 10, 14, 16, 18, 23, 26, 32}
	back := []int{2, 4, 6, 9, 12}
	cases := []struct {
		code string
		balls []model.BallSpec
		params [][4]int
	}{
		{"ssq", ssqBalls(), [][4]int{{0, 6, 0, 1}, {0, 6, 1, 1}, {1, 7, 0, 3}, {2, 6, 0, 2}}},
		{"dlt", []model.BallSpec{{Name: "前区", Count: 5, Min: 1, Max: 35}, {Name: "后区", Count: 2, Min: 1, Max: 12}},
			[][4]int{{0, 5, 0, 2}, {1, 6, 1, 2}, {2, 6, 0, 3}}},
	}
	for _, tc := range cases {
		rule := func(m, e int) (string, int) {
			name, rank, _, _ := lottery.JudgeOn(tc.code, date, m, e)
			return name, rank
		}
		main, extra := tc.balls[0], tc.balls[1]
		for _, p := range tc.params {
			kf, tf, kb, tb := p[0], p[1], p[2], p[3]
			tickets := combInt(tf, main.Count-kf) * combInt(tb, extra.Count-kb)
			fast, _, _, err := dantuoExactWinProb(tc.code, date, tc.balls, kf, tf, kb, tb, tickets, rule, false)
			require.NoError(t, err)
			picks := expandDantuo(front, kf, tf, back, kb, tb, main.Count-kf, extra.Count-kb, false)
			require.Equal(t, int(tickets), len(picks))
			th, err := ExactTheoryOf(tc.code, date, tc.balls, picks, rule)
			require.NoError(t, err)
			tol := 1e-5
			if th.Approximate {
				tol = 0.015 // 展开票组过大时 ExactTheoryOf 退化为固定种子 MC，允许抽样噪声
			}
			require.InDelta(t, fast, th.ExactRoundWinProb, tol, "case %s %v approx=%v", tc.code, p, th.Approximate)
		}
	}
}

func TestDantuoSamePoolExactMatchesDP(t *testing.T) {
	date := "2026-12-21"
	balls := []model.BallSpec{{Name: "号码", Count: 7, Min: 1, Max: 30}, {Name: "特别号", Count: 1, Min: 1, Max: 30}}
	front := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	back := []int{20, 21, 22}
	rule := func(m, e int) (string, int) {
		name, rank, _, _ := lottery.JudgeOn("qlc", date, m, e)
		return name, rank
	}
	for _, p := range [][4]int{{0, 7, 0, 1}, {0, 7, 1, 1}, {2, 7, 0, 2}, {3, 6, 0, 1}} {
		kf, tf, kb, tb := p[0], p[1], p[2], p[3]
		tickets := combInt(tf, 7-kf) * combInt(tb, 1-kb)
		fast, _, _, err := dantuoExactWinProb("qlc", date, balls, kf, tf, kb, tb, tickets, rule, true)
		require.NoError(t, err)
		picks := expandDantuo(front, kf, tf, back, kb, tb, 7-kf, 1-kb, true)
		require.Equal(t, int(tickets), len(picks))
		th, err := ExactTheoryOf("qlc", date, balls, picks, rule)
		require.NoError(t, err)
		tol := 1e-5
		if th.Approximate {
			tol = 0.015
		}
		require.InDelta(t, fast, th.ExactRoundWinProb, tol, "qlc case %v approx=%v", p, th.Approximate)
	}
}

func TestDantuoLabInvariants(t *testing.T) {
	draws := syntheticSSQ(80)
	balls := ssqBalls()
	front := []int{1, 2, 4, 7, 10, 14, 16, 18, 23, 26, 32}
	back := []int{2, 4, 6, 9, 12}
	res, err := DantuoLab(draws, balls, StatsRequest{LotteryCode: "ssq"}, front, back, 1680, 840)
	require.NoError(t, err)
	require.NotEmpty(t, res.Structures)
	require.True(t, res.IdentityTest.Identical, "更换具体胆码必须 bit-for-bit 相同")
	require.Equal(t, 0.0, res.Kelly)
	require.Contains(t, res.Optimal, "win")
	require.Contains(t, res.Optimal, "value")

	// 所有结构每元参考 ROI 与固定奖 ROI 恒定（期望线性性）
	ref, fixed := res.Structures[0].ReferenceROI, res.Structures[0].FixedROI
	for _, s := range res.Structures {
		require.InDelta(t, ref, s.ReferenceROI, 1e-4)
		require.InDelta(t, fixed, s.FixedROI, 1e-4)
		require.Less(t, s.ExpectedNet, 0.0)
		require.GreaterOrEqual(t, s.ExactRoundWinProb, s.TicketAnyPrizeProb-1e-6)
		if s.Tickets == 1 {
			require.InDelta(t, s.TicketAnyPrizeProb, s.ExactRoundWinProb, 1e-5, "单注精确概率必须等于官方奖级表任意奖概率")
			require.InDelta(t, 0.0, s.StructureGain, 1e-5)
		}
	}
	// 双色球后区设 1 胆代价显著（>10pp）
	byBackDan := map[int]float64{}
	for _, p := range res.DanPenalty {
		byBackDan[p.BackDan] = p.ExactRoundWinProb
	}
	require.Greater(t, byBackDan[0]-byBackDan[1], 0.10)
}

func TestBettingLabInvariants(t *testing.T) {
	draws := syntheticSSQ(120)
	balls := ssqBalls()
	res, err := BettingLab(draws, balls, StatsRequest{LotteryCode: "ssq"}, 1, 2, 6, 100)
	require.NoError(t, err)
	require.Len(t, res.Steps, 6)
	require.Less(t, res.SingleTicketExpectedNet, 0.0)
	require.Equal(t, 0.0, res.Kelly)
	require.Less(t, res.RoundExpectedNet, 0.0)
	require.Less(t, res.RoundNormalNet, 0.0)
	// 第 5 步 16 注覆盖全部 16 蓝 → 期级任意奖 100%，连败触顶概率归零，但期望仍为负
	require.Equal(t, 1.0, res.Steps[4].ExactWinProb)
	require.Equal(t, 0.0, res.RuinProb)
	require.Equal(t, res.Steps[5].CumulativeCost, res.MaxRoundCost)
	require.LessOrEqual(t, res.Simulation.NetP05, res.Simulation.NetP50)
	require.LessOrEqual(t, res.Simulation.NetP50, res.Simulation.NetP95)

	// 生日号组合占比 = C(31,6)/C(33,6)
	expectedShare := float64(combInt(31, 6)) / float64(combInt(33, 6))
	require.InDelta(t, expectedShare, res.Dilution.AllBirthdayCombosShare, 1e-5)
	require.InDelta(t, 1/expectedShare, res.Dilution.RelativeCollisionMult, 0.01)

	// 步数越多，连败触顶概率越低（每步都有正的中奖概率）
	resShort, err := BettingLab(draws, balls, StatsRequest{LotteryCode: "ssq"}, 1, 2, 3, 100)
	require.NoError(t, err)
	require.Greater(t, resShort.RuinProb, res.RuinProb)
	require.Less(t, resShort.RuinProb, 1.0)
	require.Less(t, resShort.RoundExpectedNet, 0.0)
	require.False(t, math.IsNaN(res.RoundExpectedNet) || math.IsInf(res.RoundExpectedNet, 0))
}

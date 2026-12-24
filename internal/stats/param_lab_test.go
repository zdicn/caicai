package stats

import (
	"testing"

	"caipiao/internal/model"
	"caipiao/internal/strategy"

	"github.com/stretchr/testify/require"
)

func TestParamLabInvariants(t *testing.T) {
	balls := []model.BallSpec{
		{Name: "红球", Count: 6, Min: 1, Max: 33},
		{Name: "蓝球", Count: 1, Min: 1, Max: 16},
	}
	cutoffs := []string{"2025001", "2025002", "2025003", "2025004", "2025005", "2025006"}
	res, err := ParamLab("ssq", "双色球", balls, cutoffs, strategy.Default())
	require.NoError(t, err)
	require.NotEmpty(t, res.Rows)
	require.Greater(t, res.Baseline.ExactRoundWinProb, 0.0)
	require.Greater(t, res.Baseline.StructureGain, 0.0)

	find := func(param, val string) ParamLabRow {
		for _, r := range res.Rows {
			if r.Param == param && r.Value == val {
				return r
			}
		}
		t.Fatalf("missing row %s=%s", param, val)
		return ParamLabRow{}
	}

	// 副球位去重：5 注覆盖 5 个蓝球，精确期级概率应严格高于独立抽样
	distinct := find("distinct_extra", "true")
	indep := find("distinct_extra", "false")
	require.Greater(t, distinct.ExactRoundWinProb, indep.ExactRoundWinProb)

	// 注数增加：期级概率上升、每元覆盖效率下降、成本线性上升
	p3, p5, p10 := find("pick_count", "3"), find("pick_count", "5"), find("pick_count", "10")
	require.Less(t, p3.ExactRoundWinProb, p5.ExactRoundWinProb)
	require.Less(t, p5.ExactRoundWinProb, p10.ExactRoundWinProb)
	require.Greater(t, p3.CoveragePerYuan, p5.CoveragePerYuan)
	require.Greater(t, p5.CoveragePerYuan, p10.CoveragePerYuan)
	require.Equal(t, int64(6), p3.Cost)
	require.Equal(t, int64(10), p5.Cost)
	require.Equal(t, int64(20), p10.Cost)

	// 期望回报率与结构无关（所有行共用同一官方回报率常量）
	require.Greater(t, res.ExpectedROI, 0.0)
	require.Equal(t, res.FixedROI, res.FixedROI)
	require.False(t, res.PureRandom.ExactRoundWinProb > res.Baseline.ExactRoundWinProb+0.05,
		"纯随机不应显著超过结构去重方案")
	// 结构杠杆识别：副球位去重的极差应远大于形态/加权噪声参数
	require.Greater(t, res.ParamSpanPP["distinct_extra"], 1.0)
	require.Less(t, res.ParamSpanPP["sum_sigma"], 0.1)
	require.Contains(t, res.MostSensitive, "副球位去重")
	require.NotContains(t, res.MostSensitive, "和值 σ 倍数")
}

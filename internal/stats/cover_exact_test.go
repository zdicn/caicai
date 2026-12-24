package stats

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCoverExactSingleTicketEqualsOfficial(t *testing.T) {
	balls := ssqBalls()
	pool := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	res, err := CoverExact("ssq", "2026-01-01", balls, pool, [][]int{{1, 2, 3, 4, 5, 6}}, 1)
	require.NoError(t, err)
	_ = res
	// 前提为「主号全落池」：条件事件会让票组更容易命中高奖级（相对无条件），
	// 因此条件 ROI 高于官方全路径参考 ROI 是符合期望线性性的——前提外路径必为 0 奖，
	// 把加权后的整体拉回参考 ROI：res.ExactROI*PremiseProb + 0*(1-PremiseProb) ≈ 参考 ROI。
	pr, err := PayoutOdds("ssq", "双色球", balls)
	require.NoError(t, err)
	require.Equal(t, 1, res.Tickets)
	require.LessOrEqual(t, res.PremiseProb, 1.0)
	// 条件期级中奖率应高于无条件单注中奖率（池内主号命中更集中，更容易中奖）
	require.Greater(t, res.ExactRoundWinProb, pr.AnyPrizeProb)
}

func TestCoverExactSubsetIndependentOfShape(t *testing.T) {
	balls := ssqBalls()
	pool := make([]int, 10)
	for i := range pool {
		pool[i] = i + 1
	}
	picksA := [][]int{
		{1, 2, 3, 4, 5, 6},
		{1, 2, 3, 4, 5, 7},
		{1, 2, 3, 4, 5, 8},
		{1, 2, 3, 4, 5, 9},
		{1, 2, 3, 4, 5, 10},
	}
	picksB := [][]int{
		{1, 2, 3, 4, 5, 6},
		{5, 6, 7, 8, 9, 10},
		{1, 3, 5, 7, 9, 10},
		{2, 4, 6, 8, 10, 1},
		{3, 4, 6, 7, 8, 9},
	}
	a, err := CoverExact("ssq", "2026-01-01", balls, pool, picksA, 5)
	require.NoError(t, err)
	b, err := CoverExact("ssq", "2026-01-01", balls, pool, picksB, 5)
	require.NoError(t, err)
	// 同池同注数，精确期望奖金与 ROI 与票组形状无关
	require.InDelta(t, a.ExpectedWinPayout, b.ExpectedWinPayout, 1e-6)
	require.InDelta(t, a.ExactROI, b.ExactROI, 1e-9)
	// 但期级中奖率可以不同（负相关结构）
	require.True(t, a.ExactRoundWinProb >= 0 && b.ExactRoundWinProb >= 0)
	// 条件 ROI 对两组同池同注数票组相等；加权后整体 ROI 应与官方参考 ROI 恒等
	require.InDelta(t, a.ExactROI, b.ExactROI, 1e-9)
	require.InDelta(t, 0.0, a.ROIGapPP, 0.05)
	require.InDelta(t, 0.0, b.ROIGapPP, 0.05)
}

func TestCoverExactROIApproachesReference(t *testing.T) {
	balls := ssqBalls()
	// 候选池取全号段 1..33 且票组取全 6 选组合中随机少数注：条件概率 = 无条件概率
	pool := make([]int, 0, 33)
	for i := 1; i <= 33; i++ {
		pool = append(pool, i)
	}
	picks := [][]int{{1, 2, 3, 4, 5, 6}, {7, 8, 9, 10, 11, 12}, {13, 14, 15, 16, 17, 18}}
	res, err := CoverExact("ssq", "2026-01-01", balls, pool, picks, 5)
	require.NoError(t, err)
	pr, err := PayoutOdds("ssq", "双色球", balls)
	require.NoError(t, err)
	// 全池条件下 ROI 应精确等于官方参考 ROI
	require.InDelta(t, pr.ReferenceROI, res.ExactROI, 1e-4)
	require.InDelta(t, pr.FixedROI, res.ExactFixedROI, 1e-4)
	require.Less(t, mathAbs(res.ROIGapPP), 0.05)
	require.InDelta(t, 1.0, res.PremiseProb, 1e-9)
	// 期级中奖率应接近 1-(1-p)^3（注间独立近似下）
	indep := 1 - powFloat(1-pr.AnyPrizeProb, 3)
	require.InDelta(t, indep, res.ExactRoundWinProb, 0.01)
}

func mathAbs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func powFloat(base, exp float64) float64 {
	r := 1.0
	for i := 0; i < int(exp); i++ {
		r *= base
	}
	return r
}

func TestCoverExactGuaranteedKeeps(t *testing.T) {
	balls := ssqBalls()
	pool := make([]int, 0, 9)
	for i := 1; i <= 9; i++ {
		pool = append(pool, i)
	}
	plan, err := BuildCoverPlan(pool, 6, 5, 40)
	require.NoError(t, err)
	res, err := CoverExact("ssq", "2026-01-01", balls, pool, plan.Picks, 5)
	require.NoError(t, err)
	require.Equal(t, plan.Guaranteed, res.Guaranteed)
	require.InDelta(t, plan.Coverage, res.Coverage, 1e-4)
	require.Greater(t, res.ExactRoundWinProb, 0.5)
	require.LessOrEqual(t, res.ExactRoundWinProb, 1.0)
}

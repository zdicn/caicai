package stats

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompoundExactDecodeMatchesCompoundOdds(t *testing.T) {
	balls := ssqBalls()
	// 小复式 7+2（CompoundOdds 的小复式档位：各球位 +1）
	res, err := CompoundExactDecode("ssq", "2026-01-01", "双色球", balls, []int{7, 2})
	require.NoError(t, err)
	require.Equal(t, int64(14), res.Combos) // C(7,6)*C(2,1)=7*2
	require.Equal(t, int64(28), res.Cost)
	require.InDelta(t, 14.0/17721088.0, res.JackpotProb, 1e-9)

	// 与 CompoundOdds 小复式档位的 AnyPrizeProb 对齐
	odds, err := CompoundOdds("ssq", "双色球", balls)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(odds.Tiers), 1)
	require.InDelta(t, odds.Tiers[0].AnyPrizeProb, res.AnyPrizeProb, 1e-4)
	require.InDelta(t, odds.Tiers[0].ReferenceROI, res.ROI, 1e-4)
	require.InDelta(t, odds.Tiers[0].FixedROI, res.FixedROI, 1e-4)

	// 逐奖级概率：一等奖应等于头奖概率
	for _, rp := range res.RankProbs {
		if rp.Rank == 1 {
			require.InDelta(t, res.JackpotProb, rp.Prob, 1e-6)
		}
	}
}

func TestCompoundExactDecodeSingleEqualsOfficial(t *testing.T) {
	balls := ssqBalls()
	res, err := CompoundExactDecode("ssq", "2026-01-01", "双色球", balls, []int{6, 1})
	require.NoError(t, err)
	require.Equal(t, int64(1), res.Combos)
	require.Equal(t, int64(2), res.Cost)
	pr, err := PayoutOdds("ssq", "双色球", balls)
	require.NoError(t, err)
	require.InDelta(t, pr.AnyPrizeProb, res.AnyPrizeProb, 1e-6)
	require.InDelta(t, pr.ReferenceROI, res.ROI, 1e-6)
}

func TestCompoundExactDecodeSplitCompare(t *testing.T) {
	balls := ssqBalls()
	large, err := CompoundExactDecode("ssq", "2026-01-01", "双色球", balls, []int{8, 3})
	require.NoError(t, err)
	require.Equal(t, int64(84), large.Combos) // C(8,6)*C(3,1)=28*3
	require.Len(t, large.SplitPlans, 2)
	full, split := large.SplitPlans[0], large.SplitPlans[1]
	// 同注数同池拆单的期级中奖率通常高于复式完整展开（减少注间相关）
	require.GreaterOrEqual(t, split.AnyPrizeProb, full.AnyPrizeProb)
	// 期望奖金与 ROI 两组完全相同（期望线性性）
	require.InDelta(t, full.ExpectedPay, split.ExpectedPay, 1e-6)
	require.InDelta(t, full.ROI, split.ROI, 1e-9)
}

func TestCompoundExactDecodeRejectsBadPool(t *testing.T) {
	balls := ssqBalls()
	// 选号数小于每注取号数应拒绝
	_, err := CompoundExactDecode("ssq", "2026-01-01", "双色球", balls, []int{5, 1})
	require.Error(t, err)
	// 超过号段长度应拒绝
	_, err = CompoundExactDecode("ssq", "2026-01-01", "双色球", balls, []int{34, 1})
	require.Error(t, err)
}

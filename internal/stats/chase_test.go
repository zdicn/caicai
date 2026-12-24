package stats

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChaseLabInvariants(t *testing.T) {
	draws := syntheticSSQ(120)
	balls := ssqBalls()
	res, err := ChaseLab(draws, balls, StatsRequest{LotteryCode: "ssq"}, 1, 2, 6)
	require.NoError(t, err)
	require.Len(t, res.StepTable, 6)
	require.Greater(t, res.TotalCost, 0.0)
	require.Greater(t, res.RuinProb, 0.0)
	require.Less(t, res.RuinProb, 1.0)
	require.Less(t, res.ExpectedNet, 0.0)
	require.Equal(t, 0.0, res.Kelly)
	// 累计投入为等比数列：1+2+4+8+16+32=63 注 ×2 元 = 126 元
	require.InDelta(t, 126.0, res.TotalCost, 1e-6)
	// 每步到达概率递减（前期未中奖概率下降）
	for i := 1; i < len(res.StepTable); i++ {
		require.LessOrEqual(t, res.StepTable[i].ReachProb, res.StepTable[i-1].ReachProb+1e-9)
	}
	// 回本所需奖级金额随累计投入单调不减
	for i := 1; i < len(res.StepTable); i++ {
		require.GreaterOrEqual(t, res.StepTable[i].CumulativeCost, res.StepTable[i-1].CumulativeCost)
	}
}

func TestChaseLabSingleStepEqualsOfficial(t *testing.T) {
	draws := syntheticSSQ(60)
	balls := ssqBalls()
	res, err := ChaseLab(draws, balls, StatsRequest{LotteryCode: "ssq"}, 1, 2, 1)
	require.NoError(t, err)
	pr, err := PayoutOdds("ssq", "双色球", balls)
	require.NoError(t, err)
	require.InDelta(t, pr.AnyPrizeProb, res.SingleTicketHit, 1e-6)
	require.InDelta(t, 1-pr.AnyPrizeProb, res.RuinProb, 1e-6)
}

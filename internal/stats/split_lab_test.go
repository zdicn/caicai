package stats

import (
	"testing"

	"github.com/stretchr/testify/require"

	"caipiao/internal/model"
)

func TestSplitLabInvariants(t *testing.T) {
	balls := ssqBalls()
	// ssq 主球 9 码 + 副球 2 码，预算 20 注
	res, err := SplitLab("ssq", "2026-01-01", balls, []int{9, 2}, 20)
	require.NoError(t, err)
	require.Len(t, res.Schemes, 4)
	idx := map[string]SplitScheme{}
	for _, s := range res.Schemes {
		idx[s.Key] = s
		require.GreaterOrEqual(t, s.AnyPrizeProb, 0.0)
		require.LessOrEqual(t, s.AnyPrizeProb, 1.0)
		require.Equal(t, 20, s.Tickets)
	}
	// 结构效应：票组越分散（同注数），期级中奖率越高；复式展开不应低于重复同注
	require.GreaterOrEqual(t, idx["random"].AnyPrizeProb, idx["repeat"].AnyPrizeProb)
	require.GreaterOrEqual(t, idx["compound"].AnyPrizeProb, idx["repeat"].AnyPrizeProb)
	require.Equal(t, res.BestKey, bestKeyOf(res.Schemes))
	require.NotEmpty(t, res.Conclusion)
}

func TestSplitLabPositionalRejected(t *testing.T) {
	balls := ssqBalls()
	// 位选型彩种拒绝：用 count=1 的球位模拟
	pos := []model.BallSpec{{Min: 0, Max: 9, Count: 1}, {Min: 0, Max: 9, Count: 1}, {Min: 0, Max: 9, Count: 1}}
	_, err := SplitLab("fc3d", "2026-01-01", pos, []int{2, 2, 2}, 10)
	require.Error(t, err)
	_ = balls
}

func bestKeyOf(schemes []SplitScheme) string {
	best := schemes[0]
	for _, s := range schemes[1:] {
		if s.AnyPrizeProb > best.AnyPrizeProb {
			best = s
		}
	}
	return best.Key
}

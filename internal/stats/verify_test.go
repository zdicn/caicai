package stats

import (
	"fmt"
	"testing"

	"caipiao/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func verifyDraws(n int, code string, balls []model.BallSpec) []model.Draw {
	draws := make([]model.Draw, 0, n)
	for i := 0; i < n; i++ {
		d := model.Draw{
			LotteryCode: code,
			Issue:       fmt.Sprintf("%05d", i+1),
			DrawDate:    fmt.Sprintf("2026-%02d-%02d", i/28+1, i%28+1),
		}
		if code == "fc3d" || code == "pl3" {
			d.Numbers = fmt.Sprintf("%d,%d,%d", i%10, (i*3+1)%10, (i*7+2)%10)
		} else {
			nums := make([]int, 0, balls[0].Count)
			for j := 0; j < balls[0].Count; j++ {
				nums = append(nums, balls[0].Min+((i*11+j*7)% (balls[0].Max - balls[0].Min + 1)))
			}
			d.Numbers = joinInts(nums)
			extras := make([]int, 0, len(balls)-1)
			for b := 1; b < len(balls); b++ {
				for j := 0; j < balls[b].Count; j++ {
					extras = append(extras, balls[b].Min+((i*5+b*3+j*9)%(balls[b].Max-balls[b].Min+1)))
				}
			}
			d.Special = joinInts(extras)
		}
		draws = append(draws, d)
	}
	return draws
}

func joinInts(nums []int) string {
	out := ""
	for i, v := range nums {
		if i > 0 {
			out += ","
		}
		out += fmt.Sprintf("%02d", v)
	}
	return out
}

func TestVerifyStructureAndDeterminism(t *testing.T) {
	cases := []struct {
		code  string
		balls []model.BallSpec
	}{
		{"ssq", []model.BallSpec{{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}}},
		{"dlt", []model.BallSpec{{Name: "前区", Count: 5, Min: 1, Max: 35}, {Name: "后区", Count: 2, Min: 1, Max: 12}}},
		{"qlc", []model.BallSpec{{Name: "号码", Count: 7, Min: 1, Max: 30}, {Name: "特别号", Count: 1, Min: 1, Max: 30}}},
		{"fc3d", []model.BallSpec{{Name: "百位", Count: 1, Min: 0, Max: 9}, {Name: "十位", Count: 1, Min: 0, Max: 9}, {Name: "个位", Count: 1, Min: 0, Max: 9}}},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			draws := verifyDraws(80, tc.code, tc.balls)
			req := StatsRequest{LotteryCode: tc.code, Window: "effective"}
			res, err := Verify(draws, tc.balls, req, 30)
			require.NoError(t, err)
			assert.Equal(t, 30, res.Rounds)
			assert.Len(t, res.Periods, 30)
			assert.Equal(t, 150, res.Summary.TotalPicks)
			assert.NotEmpty(t, res.PrizeRule)

			won, prizeSum := 0, 0
			for i, p := range res.Periods {
				assert.Equal(t, i+1, p.Index)
				assert.Len(t, p.Picks, 5)
				assert.Len(t, p.Actual, len(tc.balls))
				for _, pick := range p.Picks {
					require.Len(t, pick.Groups, len(tc.balls))
					for j, spec := range tc.balls {
						assert.Len(t, pick.Groups[j], spec.Count)
						seen := map[int]bool{}
						for _, v := range pick.Groups[j] {
							assert.GreaterOrEqual(t, v, spec.Min)
							assert.LessOrEqual(t, v, spec.Max)
							assert.False(t, seen[v], "重复号码 %d", v)
							seen[v] = true
						}
					}
					assert.Equal(t, pick.MainHit+pick.ExtraHit, pick.Hit)
				}
				bestRank := 0
				for _, pk := range p.Picks {
					if pk.Rank > 0 {
						won++
						prizeSum++
					}
					if pk.Rank > 0 && (bestRank == 0 || pk.Rank < bestRank) {
						bestRank = pk.Rank
					}
				}
				assert.Equal(t, bestRank > 0, p.Won)
			}
			assert.Equal(t, prizeSum, res.Summary.WonPicks)
			assert.Equal(t, 30, res.Summary.WonRounds+countFalse(res.Periods))

			// 确定性复算
			res2, err := Verify(draws, tc.balls, req, 30)
			require.NoError(t, err)
			assert.Equal(t, res.Summary, res2.Summary)
			assert.Equal(t, res.Periods, res2.Periods)
		})
	}
}

func countFalse(periods []VerifyRound) int {
	n := 0
	for _, p := range periods {
		if !p.Won {
			n++
		}
	}
	return n
}

func TestVerifyNoFutureLeak(t *testing.T) {
	balls := []model.BallSpec{{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}}
	base := verifyDraws(40, "ssq", balls)
	alt := append([]model.Draw(nil), base...)
	// 篡改最后两期开奖：核验区间为最后 5 期，其中前 3 期的历史信息集完全相同
	alt[38].Numbers = "01,02,03,04,05,06"
	alt[38].Special = "01"
	alt[39].Numbers = "28,29,30,31,32,33"
	alt[39].Special = "16"
	req := StatsRequest{LotteryCode: "ssq", Window: "effective"}
	a, err := Verify(base, balls, req, 5)
	require.NoError(t, err)
	b, err := Verify(alt, balls, req, 5)
	require.NoError(t, err)
	for i := 0; i < 3; i++ {
		assert.Equal(t, a.Periods[i].Picks, b.Periods[i].Picks, "第 %d 轮使用了未来信息", i+1)
	}
	assert.NotEqual(t, a.Periods[4].Actual, b.Periods[4].Actual)
}

func TestVerifyDistinctExtra(t *testing.T) {
	cases := []struct {
		code     string
		balls    []model.BallSpec
		wantSize int // 5 注副球位并集覆盖个数
	}{
		{"ssq", []model.BallSpec{{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}}, 5},
		{"dlt", []model.BallSpec{{Name: "前区", Count: 5, Min: 1, Max: 35}, {Name: "后区", Count: 2, Min: 1, Max: 12}}, 10},
		{"qlc", []model.BallSpec{{Name: "号码", Count: 7, Min: 1, Max: 30}, {Name: "特别号", Count: 1, Min: 1, Max: 30}}, 5},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			rng := newVerifyRNG(verifySeed(tc.code, "theory", "20250601"))
			picks := generateVerifyPicks(rng, tc.balls, false, 5)
			seen := map[int]bool{}
			for _, g := range picks {
				require.Len(t, g, len(tc.balls))
				groupSeen := map[int]bool{}
				for _, v := range g[1] {
					assert.False(t, groupSeen[v], "注内副球位重复 %d", v)
					groupSeen[v] = true
					seen[v] = true
				}
			}
			assert.Equal(t, tc.wantSize, len(seen), "跨注副球位未完全去重")
		})
	}
}

func TestVerifyFromDate(t *testing.T) {
	balls := []model.BallSpec{{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}}
	base := verifyDraws(80, "ssq", balls)
	req := StatsRequest{LotteryCode: "ssq", Window: "effective"}
	res, err := VerifyFrom(base, balls, req, 10, "2026-02-01")
	require.NoError(t, err)
	assert.Equal(t, 10, res.Rounds)
	assert.Len(t, res.Periods, 10)
	assert.Equal(t, "2026-02-01", res.From)
	assert.Equal(t, "2026-02-10", res.To)
	assert.Equal(t, 28, res.Periods[0].TrainDraws)
	assert.Equal(t, 37, res.Periods[9].TrainDraws)

	// from 之后的核验仍然不得使用未来信息
	alt := append([]model.Draw(nil), base...)
	alt[37].Numbers = "01,02,03,04,05,06"
	alt[37].Special = "01"
	res2, err := VerifyFrom(alt, balls, req, 10, "2026-02-01")
	require.NoError(t, err)
	for i := 0; i < 9; i++ {
		assert.Equal(t, res.Periods[i].Picks, res2.Periods[i].Picks, "第 %d 轮使用了未来信息", i+1)
	}
	assert.NotEqual(t, res.Periods[9].Actual, res2.Periods[9].Actual)

	// 起始日期早于或等于库存首期时，首轮无历史也不得 panic
	first, err := VerifyFrom(base, balls, req, 5, "2026-01-01")
	require.NoError(t, err)
	assert.Equal(t, 0, first.Periods[0].TrainDraws)
	assert.Equal(t, 5, first.Rounds)

	_, err = VerifyFrom(base, balls, req, 10, "2027-01-01")
	assert.Error(t, err)
}

func TestVerifyPositionalHitCounts(t *testing.T) {
	pick := [][]int{{3}, {5}, {7}}
	actual := [][]int{{3}, {5}, {7}}
	m, e := hitCounts(pick, actual, true)
	assert.Equal(t, 3, m)
	assert.Equal(t, 0, e)
	m, e = hitCounts([][]int{{3}, {1}, {7}}, actual, true)
	assert.Equal(t, 2, m)
	assert.Equal(t, 0, e)
	// 选号型：主球位 + 副球位分别计数
	m, e = hitCounts([][]int{{1, 2, 3, 4, 5, 6}, {7}}, [][]int{{1, 2, 3, 4, 5, 6}, {7}}, false)
	assert.Equal(t, 6, m)
	assert.Equal(t, 1, e)
}

func TestVerifyPrizeRules(t *testing.T) {
	ssq, _ := prizeRuleOf("ssq", nil)
	assertPrize(t, ssq, 6, 1, "一等奖", 1)
	assertPrize(t, ssq, 6, 0, "二等奖", 2)
	assertPrize(t, ssq, 5, 1, "三等奖", 3)
	assertPrize(t, ssq, 4, 1, "四等奖", 4)
	assertPrize(t, ssq, 3, 1, "五等奖", 5)
	assertPrize(t, ssq, 0, 1, "六等奖", 6)
	assertPrize(t, ssq, 3, 0, "未中奖", 0)

	dlt, _ := prizeRuleOf("dlt", nil)
	assertPrize(t, dlt, 5, 2, "一等奖", 1)
	assertPrize(t, dlt, 5, 0, "三等奖", 3)
	assertPrize(t, dlt, 4, 2, "三等奖", 3)
	assertPrize(t, dlt, 4, 1, "四等奖", 4)
	assertPrize(t, dlt, 4, 0, "五等奖", 5)
	assertPrize(t, dlt, 3, 2, "五等奖", 5)
	assertPrize(t, dlt, 3, 1, "六等奖", 6)
	assertPrize(t, dlt, 0, 2, "七等奖", 7)
	assertPrize(t, dlt, 1, 0, "未中奖", 0)

	qlc, _ := prizeRuleOf("qlc", nil)
	assertPrize(t, qlc, 7, 0, "一等奖", 1)
	assertPrize(t, qlc, 6, 1, "二等奖", 2)
	assertPrize(t, qlc, 5, 1, "四等奖", 4)
	assertPrize(t, qlc, 4, 0, "七等奖", 7)
	assertPrize(t, qlc, 3, 1, "未中奖", 0)

	fc3d, _ := prizeRuleOf("fc3d", []model.BallSpec{{}, {}, {}})
	assertPrize(t, fc3d, 3, 0, "直选", 1)
	assertPrize(t, fc3d, 2, 0, "未中奖", 0)
}

func assertPrize(t *testing.T, fn prizeFunc, m, e int, want string, rank int) {
	t.Helper()
	got, r := fn(m, e)
	assert.Equal(t, want, got)
	assert.Equal(t, rank, r)
}

func TestVerifyRandomBaselineNearTheory(t *testing.T) {
	balls := []model.BallSpec{{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}}
	draws := verifyDraws(130, "ssq", balls)
	res, err := Verify(draws, balls, StatsRequest{LotteryCode: "ssq", Window: "effective"}, 100)
	require.NoError(t, err)
	// 理论期望命中：6×6/33 + 1×1/16 ≈ 1.153
	assert.InDelta(t, 1.153, res.Summary.ExpectedPerPick, 0.001)
	assert.InDelta(t, 1.153, res.Summary.RandomAvgHit, 0.15)
	assert.Less(t, abs(res.Summary.HitZ), 3.5, "理论均衡与随机基线不应出现稳定大幅差异")
}

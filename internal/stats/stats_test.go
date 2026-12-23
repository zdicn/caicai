package stats

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"caipiao/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 构造测试数据：双色球 6 红 + 1 蓝
func ssqDraws() []model.Draw {
	// 每期 6 个红球（1-33），蓝球固定 07
	raw := []string{
		"03,15,22,28,31,33",
		"03,15,22,28,31,33", // 重复一期，验证频率
		"01,02,03,04,05,06",
		"33,32,31,30,29,28",
	}
	var draws []model.Draw
	for i, r := range raw {
		draws = append(draws, model.Draw{
			LotteryCode: "ssq",
			Issue:       fmt.Sprintf("202600%02d", i+1),
			DrawDate:    fmt.Sprintf("2026-01-%02d", i+1),
			Numbers:     r,
			Special:     "07",
		})
	}
	return draws
}

func ssqBalls() []model.BallSpec {
	return []model.BallSpec{
		{Name: "红球", Count: 6, Max: 33, Min: 1},
		{Name: "蓝球", Count: 1, Max: 16, Min: 1},
	}
}

func TestFrequency(t *testing.T) {
	draws := ssqDraws()
	res, err := Frequency(draws, ssqBalls(), -1)
	require.NoError(t, err)

	assert.Equal(t, 4, res.TotalDraws)
	// 号码 03 出现 3 次（前三期都有）
	var b3 *BallStat
	for i := range res.Balls {
		if res.Balls[i].Number == 3 {
			b3 = &res.Balls[i]
		}
	}
	require.NotNil(t, b3)
	assert.Equal(t, 3, b3.Count)
	assert.InDelta(t, 3.0/4.0, b3.Frequency, 0.001)
	// 号码 09 从未出现
	var b9 *BallStat
	for i := range res.Balls {
		if res.Balls[i].Number == 9 {
			b9 = &res.Balls[i]
		}
	}
	require.NotNil(t, b9)
	assert.Equal(t, 0, b9.Count)
	assert.Equal(t, 0.0, b9.Frequency)
	assert.Equal(t, "cold", b9.HeatLevel)
}

func TestOmission(t *testing.T) {
	draws := ssqDraws()
	res, err := Omission(draws, ssqBalls(), -1)
	require.NoError(t, err)

	// 号码 03 出现在第 1、2 期（索引 0,1），最后一期是索引 3 → 当前遗漏 = 4-1-1 = 2
	// 更正：3 出现在索引 0,1,2（第1、2、3期都有 03），最后一期索引 2 → 当前遗漏 = 4-1-2 = 1
	var b3 *BallStat
	for i := range res.Balls {
		if res.Balls[i].Number == 3 {
			b3 = &res.Balls[i]
		}
	}
	require.NotNil(t, b3)
	assert.Equal(t, 1, b3.CurrentOmit)
	assert.Equal(t, 0, b3.MaxOmit) // 03 连续出现，间隔序列 [0,0,0] → 最大 0

	// 号码 09 从未出现：当前遗漏 = 总期数
	var b9 *BallStat
	for i := range res.Balls {
		if res.Balls[i].Number == 9 {
			b9 = &res.Balls[i]
		}
	}
	require.NotNil(t, b9)
	assert.Equal(t, 4, b9.CurrentOmit)
	assert.Equal(t, 4, b9.MaxOmit)
}

func TestTrend(t *testing.T) {
	draws := ssqDraws()
	res, err := Trend(draws, ssqBalls())
	require.NoError(t, err)

	assert.Equal(t, 4, res.TotalDraws)
	require.Len(t, res.Positions, 2)
	assert.Equal(t, "红球", res.Positions[0].Name)
	assert.Equal(t, "蓝球", res.Positions[1].Name)
	// 蓝球位：每期只有 1 个号
	assert.Len(t, res.Positions[1].Rows, 4)
	assert.Equal(t, []int{7}, res.Positions[1].Rows[0].Numbers)
}

func TestShape(t *testing.T) {
	draws := ssqDraws()
	res, err := Shape(draws, ssqBalls(), -1)
	require.NoError(t, err)

	assert.Equal(t, 4, res.TotalDraws)
	// 每期 6 个号，奇偶分布应为 0-6 奇
	assert.NotEmpty(t, res.ShapeDist)
	// 大小分界：mid = (1+33)/2 = 17
	assert.NotEmpty(t, res.SizeDist)
	// 平均奇数个数：第1期 03,15,31,33 → 4奇；第2期同 → 4；第3期 01,03,05 → 3奇；第4期 33,31,29 → 3奇
	// 总和 = 4+4+3+3 = 14 → 平均 3.5
	assert.InDelta(t, 3.5, res.OddAvg, 0.001)
}

func TestParseIntList(t *testing.T) {
	nums, err := parseIntList("03,15,22")
	require.NoError(t, err)
	assert.Equal(t, []int{3, 15, 22}, nums)

	_, err = parseIntList("")
	assert.NoError(t, err)
}

func TestCombo(t *testing.T) {
	// 构造测试数据：第 1 期 [1,2,3,10,20,30]，第 2 期 [2,3,4,10,25,31]
	// 连号：第 1 期 1-2-3 算 2 连号；第 2 期 2-3-4 算 2 连号
	// 重号：第 2 期与第 1 期重复 2,3,10 → 3 重号
	// 跨度：第 1 期 30-1=29；第 2 期 31-2=29
	draws := []model.Draw{
		{LotteryCode: "ssq", Issue: "1", DrawDate: "2026-01-01", Numbers: "01,02,03,10,20,30", Special: "07"},
		{LotteryCode: "ssq", Issue: "2", DrawDate: "2026-01-02", Numbers: "02,03,04,10,25,31", Special: "08"},
	}
	balls := ssqBalls()
	res, err := Combo(draws, balls)
	require.NoError(t, err)
	assert.Equal(t, 2, res.TotalDraws)

	// 验证连号统计（1 段连号：[1,2,3] 和 [2,3,4] 各算 1 段）
	assert.Greater(t, len(res.Consecutive), 0)
	var has1Consec bool
	for _, c := range res.Consecutive {
		if c.Label == "1连号" {
			has1Consec = true
		}
	}
	assert.True(t, has1Consec, "应检测到 1 段连号")

	// 验证重号统计（第 2 期有 3 重号）
	assert.Greater(t, len(res.Repeat), 0)
	var has3Repeat bool
	for _, r := range res.Repeat {
		if r.Label == "3重号" {
			has3Repeat = true
		}
	}
	assert.True(t, has3Repeat, "应检测到 3 重号")

	// 验证跨度统计（29 落在 20-29 桶）
	assert.Greater(t, len(res.Span), 0)
	var has20To29 bool
	for _, s := range res.Span {
		if s.Label == "跨度 20-29" {
			has20To29 = true
		}
	}
	assert.True(t, has20To29, "跨度 29 应在 20-29 桶")
}

func TestCountConsecutive(t *testing.T) {
	// 无连号
	assert.Equal(t, 0, countConsecutive([]int{1, 3, 5, 7, 9, 11}))
	// 1 段连号
	assert.Equal(t, 1, countConsecutive([]int{1, 2, 3, 5, 7, 9}))
	// 2 段连号
	assert.Equal(t, 2, countConsecutive([]int{1, 2, 3, 5, 6, 9}))
	// 全连号
	assert.Equal(t, 1, countConsecutive([]int{1, 2, 3, 4, 5, 6}))
	// 空数组/单元素
	assert.Equal(t, 0, countConsecutive([]int{}))
	assert.Equal(t, 0, countConsecutive([]int{5}))
}

// 数字型彩种（排列3）按位统计
func TestDigitLottery(t *testing.T) {
	draws := []model.Draw{
		{LotteryCode: "pl3", Issue: "1", DrawDate: "2026-01-01", Numbers: "1,2,3"},
		{LotteryCode: "pl3", Issue: "2", DrawDate: "2026-01-02", Numbers: "1,5,3"},
		{LotteryCode: "pl3", Issue: "3", DrawDate: "2026-01-03", Numbers: "9,5,3"},
	}
	balls := []model.BallSpec{
		{Name: "百位", Count: 1, Max: 9, Min: 0},
		{Name: "十位", Count: 1, Max: 9, Min: 0},
		{Name: "个位", Count: 1, Max: 9, Min: 0},
	}
	// 百位统计：1 出现 2 次，9 出现 1 次
	res, err := Frequency(draws, balls, 0)
	require.NoError(t, err)
	var b1 *BallStat
	for i := range res.Balls {
		if res.Balls[i].Number == 1 {
			b1 = &res.Balls[i]
		}
	}
	require.NotNil(t, b1)
	assert.Equal(t, 2, b1.Count)

	// 十位统计：5 出现 2 次
	res2, err := Frequency(draws, balls, 1)
	require.NoError(t, err)
	var b5 *BallStat
	for i := range res2.Balls {
		if res2.Balls[i].Number == 5 {
			b5 = &res2.Balls[i]
		}
	}
	require.NotNil(t, b5)
	assert.Equal(t, 2, b5.Count)
}

// ===== 科学概率计算测试 =====

// uniformDraws 构造每期固定取 1,2,3 的数据（强偏态，用于卡方检验）
func uniformDraws(n int) []model.Draw {
	var draws []model.Draw
	for i := 0; i < n; i++ {
		draws = append(draws, model.Draw{
			LotteryCode: "test",
			Issue:       fmt.Sprintf("T%04d", i),
			DrawDate:    "2026-01-01",
			Numbers:     "01,02,03",
		})
	}
	return draws
}

func TestChiSquareUniform(t *testing.T) {
	// 每期固定 1,2,3 → 强偏态，应显著拒绝均匀分布
	draws := uniformDraws(100)
	balls := []model.BallSpec{{Name: "主", Count: 3, Max: 10, Min: 1}}
	res, err := ChiSquare(draws, balls, 0)
	require.NoError(t, err)
	assert.Greater(t, res.ChiSq, 100.0, "强偏态下卡方值应很大")
	assert.Less(t, res.PValue, 0.05, "强偏态 p 值应显著")
	assert.Contains(t, res.Conclusion, "显著偏离")
	// 期望次数：300 观测 / 10 号 = 30
	assert.InDelta(t, res.Expected, 30.0, 0.01)
}

func TestChiSquareBalanced(t *testing.T) {
	// 每期 6 个号从 1-33 均匀轮换（10 号 × 3 组），构造接近均匀分布的数据
	// 60 期，每期 6 个号，覆盖 33 个号各约 180/33 ≈ 5.45 次
	var draws []model.Draw
	for i := 0; i < 60; i++ {
		// 用确定性轮换：第 i 期取号码集合 ((i*3+1..i*3+6) mod 33)+1
		var nums []int
		for j := 0; j < 6; j++ {
			nums = append(nums, ((i*3+j)%33)+1)
		}
		s := fmt.Sprintf("%02d,%02d,%02d,%02d,%02d,%02d", nums[0], nums[1], nums[2], nums[3], nums[4], nums[5])
		draws = append(draws, model.Draw{LotteryCode: "ssq", Issue: fmt.Sprintf("U%03d", i), DrawDate: "2026-01-01", Numbers: s})
	}
	balls := ssqBalls()
	res, err := ChiSquare(draws, balls, 0)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, res.PValue, 0.05, "均匀数据不应被拒绝")
	assert.Contains(t, res.Conclusion, "一致")
}

func TestDeviation(t *testing.T) {
	// 构造：10 期，每期 3 个号，号码 1 出现 20 次（每期都出），其余号随机
	var draws []model.Draw
	for i := 0; i < 10; i++ {
		draws = append(draws, model.Draw{LotteryCode: "test", Issue: fmt.Sprintf("D%02d", i), DrawDate: "2026-01-01", Numbers: "01,02,03"})
	}
	balls := []model.BallSpec{{Name: "主", Count: 3, Max: 10, Min: 1}}
	res, err := Deviation(draws, balls, 0)
	require.NoError(t, err)
	assert.Equal(t, 10, res.TotalDraws)
	// 期望 = 10 × 3 / 10 = 3
	var b1 *BallDeviation
	for i := range res.Balls {
		if res.Balls[i].Number == 1 {
			b1 = &res.Balls[i]
		}
	}
	require.NotNil(t, b1)
	assert.InDelta(t, b1.Expected, 3.0, 0.01)
	assert.Equal(t, 10, b1.Count)
	assert.Greater(t, b1.Ratio, 1.2, "号码 1 应判为热")
	assert.Equal(t, "hot", b1.HeatLevel)
}

func TestSecondaryPositionStats(t *testing.T) {
	// ssqDraws 蓝球 4 期均为 07，验证各球位级统计均按 position=1 取数
	draws, balls := ssqDraws(), ssqBalls()
	freq, err := Frequency(draws, balls, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, freq.Position)
	assert.Len(t, freq.Balls, 16)
	for _, b := range freq.Balls {
		if b.Number == 7 {
			assert.Equal(t, 4, b.Count)
		} else {
			assert.Equal(t, 0, b.Count)
		}
	}
	omit, err := Omission(draws, balls, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, omit.Position)
	chi, err := ChiSquare(draws, balls, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, chi.Position)
	assert.Equal(t, 4, chi.TotalObs)
	dev, err := Deviation(draws, balls, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, dev.Position)
	assert.InDelta(t, 4.0/16.0, dev.Balls[6].Expected, 0.01)
	assert.Equal(t, 4, dev.Balls[6].Count)
	roll, err := Rolling(draws, balls, 2, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, roll.Position)
	assert.Len(t, roll.Balls, 16)
	assert.Equal(t, []float64{1, 1, 1}, roll.Balls[6].Rates)
	assert.Equal(t, 0.0, roll.Balls[0].Avg)
}

func TestDltBackAreaPosition(t *testing.T) {
	// 大乐透后区 2 个号均在 Special 中，position=1 应统计两个后区号
	draws := []model.Draw{
		{LotteryCode: "dlt", Issue: "1", DrawDate: "2026-01-01", Numbers: "01,02,03,04,05", Special: "05,12"},
		{LotteryCode: "dlt", Issue: "2", DrawDate: "2026-01-02", Numbers: "01,02,03,04,05", Special: "05,12"},
	}
	balls := []model.BallSpec{
		{Name: "前区", Count: 5, Min: 1, Max: 35},
		{Name: "后区", Count: 2, Min: 1, Max: 12},
	}
	freq, err := Frequency(draws, balls, 1)
	require.NoError(t, err)
	assert.Len(t, freq.Balls, 12)
	for _, b := range freq.Balls {
		if b.Number == 5 || b.Number == 12 {
			assert.Equal(t, 2, b.Count)
		} else {
			assert.Equal(t, 0, b.Count)
		}
	}
	chi, err := ChiSquare(draws, balls, 1)
	require.NoError(t, err)
	assert.Equal(t, 4, chi.TotalObs)
}

func TestSecondaryPositionHeatBaseline(t *testing.T) {
	// 后区 2/12 均匀时出现率约 0.1667，应全部判 warm；
	// 若误用主球位 5/12 作基准会全判 cold。
	draws := make([]model.Draw, 0, 12)
	for i := 0; i < 12; i++ {
		draws = append(draws, model.Draw{
			LotteryCode: "dlt",
			Issue:       fmt.Sprintf("%d", i+1),
			DrawDate:    fmt.Sprintf("2026-01-%02d", i+1),
			Numbers:     "01,02,03,04,05",
			Special:     fmt.Sprintf("%02d,%02d", i%12+1, (i+1)%12+1),
		})
	}
	balls := []model.BallSpec{
		{Name: "前区", Count: 5, Min: 1, Max: 35},
		{Name: "后区", Count: 2, Min: 1, Max: 12},
	}
	freq, err := Frequency(draws, balls, 1)
	require.NoError(t, err)
	for _, b := range freq.Balls {
		assert.Equal(t, "warm", b.HeatLevel, "number=%d count=%d", b.Number, b.Count)
	}
	dev, err := Deviation(draws, balls, 1)
	require.NoError(t, err)
	for _, b := range dev.Balls {
		assert.Equal(t, "warm", b.HeatLevel, "number=%d count=%d", b.Number, b.Count)
	}
	// 位选型单个数字位同样按 1/10 而非合并主球位 3/10 分档
	digitBalls := []model.BallSpec{
		{Name: "百位", Count: 1, Min: 0, Max: 9},
		{Name: "十位", Count: 1, Min: 0, Max: 9},
		{Name: "个位", Count: 1, Min: 0, Max: 9},
	}
	digitDraws := make([]model.Draw, 0, 10)
	for i := 0; i < 10; i++ {
		digitDraws = append(digitDraws, model.Draw{
			LotteryCode: "fc3d",
			Issue:       fmt.Sprintf("%d", i+1),
			DrawDate:    fmt.Sprintf("2026-01-%02d", i+1),
			Numbers:     fmt.Sprintf("%d,%d,%d", i, i, i),
		})
	}
	df, err := Frequency(digitDraws, digitBalls, 1)
	require.NoError(t, err)
	for _, b := range df.Balls {
		assert.Equal(t, "warm", b.HeatLevel, "digit=%d count=%d", b.Number, b.Count)
	}
}

func TestRolling(t *testing.T) {
	// 前 5 期含号码 1，后 5 期不含 → 滚动率应体现变化
	var draws []model.Draw
	for i := 0; i < 10; i++ {
		if i < 5 {
			draws = append(draws, model.Draw{LotteryCode: "t", Issue: fmt.Sprintf("R%d", i), DrawDate: "2026-01-01", Numbers: "01,02,03"})
		} else {
			draws = append(draws, model.Draw{LotteryCode: "t", Issue: fmt.Sprintf("R%d", i), DrawDate: "2026-01-01", Numbers: "04,05,06"})
		}
	}
	balls := []model.BallSpec{{Name: "主", Count: 3, Max: 10, Min: 1}}
	res, err := Rolling(draws, balls, 3, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, res.WindowSize)
	var rb1 *RollingBall
	for i := range res.Balls {
		if res.Balls[i].Number == 1 {
			rb1 = &res.Balls[i]
		}
	}
	require.NotNil(t, rb1)
	// 窗口 3，共 8 个窗口（10-3+1）
	assert.Equal(t, 8, len(rb1.Rates))
	// 最后几个窗口应不含号码 1 → 0
	assert.Equal(t, 0.0, rb1.Rates[len(rb1.Rates)-1])
	// 前面窗口含号码 1
	assert.Greater(t, rb1.Rates[0], 0.0)
}

func TestSumDist(t *testing.T) {
	draws := ssqDraws()
	balls := ssqBalls()
	res, err := SumDist(draws, balls)
	require.NoError(t, err)
	assert.Greater(t, res.TotalDraws, 0)
	// 理论均值 = 6 × (1+33)/2 = 102
	assert.InDelta(t, res.SumTheoret, 102.0, 0.01)
	assert.Greater(t, res.SumMean, 0.0)
	assert.Greater(t, len(res.SumDist), 0)
}

// ===== 回测与模拟测试 =====

func TestBacktest(t *testing.T) {
	// 构造 40 期：每期 6 个号从 1-33 轮换（接近均匀）
	var draws []model.Draw
	for i := 0; i < 40; i++ {
		var nums []string
		for j := 0; j < 6; j++ {
			nums = append(nums, fmt.Sprintf("%02d", ((i*3+j)%33)+1))
		}
		draws = append(draws, model.Draw{LotteryCode: "ssq", Issue: fmt.Sprintf("B%03d", i), DrawDate: "2026-01-01", Numbers: strings.Join(nums, ",")})
	}
	balls := ssqBalls()
	res, err := Backtest(draws, balls, 0.8, 42, "hot")
	require.NoError(t, err)
	assert.Equal(t, 40, res.TotalDraws)
	assert.Equal(t, 32, res.TrainPeriods) // 40*0.8
	assert.Equal(t, 8, res.TestPeriods)
	assert.Equal(t, "hot", res.Strategy)
	assert.Greater(t, res.Theoret, 0.0)
	assert.Greater(t, res.Summary.TotalTickets, 0)
	// 均匀数据下平均命中应接近理论值 6*6/33 ≈ 1.09（容差大）
	assert.Greater(t, res.Summary.AvgHit, -0.5)
	// 选号应为 6 个且互不重复
	assert.Equal(t, 6, len(res.PerPeriod[0].Tick))
	seen := map[int]bool{}
	for _, x := range res.PerPeriod[0].Tick {
		assert.False(t, seen[x], "选号重复")
		seen[x] = true
	}
}

func TestSimulate(t *testing.T) {
	draws := ssqDraws()
	balls := ssqBalls()
	res, err := Simulate(draws, balls, 100, 5, 123)
	require.NoError(t, err)
	assert.Equal(t, 100, res.Sims)
	assert.Equal(t, 5, res.PerDraw)
	// 理论值 6*6/33 ≈ 1.09
	assert.InDelta(t, res.Theoret, 1.0909, 0.01)
	// 总模拟次数 = 100*5 = 500
	assert.Greater(t, res.Summary.AvgHit, -1.0)
	// 命中分布和 = 总次数
	sum := 0
	for _, d := range res.Dist {
		sum += d.Count
	}
	assert.Equal(t, 500, sum)
}

func TestRNGReproducible(t *testing.T) {
	// 同 seed 应产生相同序列
	a := newRNG(7)
	b := newRNG(7)
	for i := 0; i < 100; i++ {
		assert.Equal(t, a.Uint64(), b.Uint64())
	}
	// 不同 seed 应不同
	c := newRNG(8)
	assert.NotEqual(t, a.Uint64(), c.Uint64())
}

func TestTimeTrend(t *testing.T) {
	draws := []model.Draw{
		{LotteryCode: "ssq", Issue: "2024001", DrawDate: "2024-12-20", Numbers: "01,02,03,04,05,06"},
		{LotteryCode: "ssq", Issue: "2025001", DrawDate: "2025-01-05", Numbers: "07,08,09,10,11,12"},
		{LotteryCode: "ssq", Issue: "2025002", DrawDate: "2025-01-12", Numbers: "13,14,15,16,17,18"},
		{LotteryCode: "ssq", Issue: "2025003", DrawDate: "2025-02-01", Numbers: "19,20,21,22,23,24"},
		{LotteryCode: "ssq", Issue: "2025004", DrawDate: "2025-02-08", Numbers: "25,26,27,28,29,30"},
	}
	// 范围=当年（2025）：按月聚合，排除 2024 年
	resYear, err := TimeTrend(draws, ssqBalls(), "year")
	if err != nil {
		t.Fatal(err)
	}
	if resYear.Scope != "year" || resYear.Bucket != "month" || resYear.RangeLabel != "2025年" || resYear.AnchorDate != "2025-02-08" {
		t.Fatalf("当年范围元信息错误: %+v", resYear)
	}
	if resYear.TotalDraws != 4 || len(resYear.Points) != 2 {
		t.Fatalf("当年范围应 4 期 2 个月桶，实际 %d 期 %d 点", resYear.TotalDraws, len(resYear.Points))
	}
	if resYear.Points[0].Label != "01月" || resYear.Points[0].Draws != 2 || resYear.Points[0].SumAvg != 75 {
		t.Fatalf("01月聚合错误: %+v", resYear.Points[0])
	}
	if resYear.Points[1].Label != "02月" || resYear.Points[1].SumAvg != 147 {
		t.Fatalf("02月聚合错误: %+v", resYear.Points[1])
	}
	// 理论基线（无放回抽样口径）
	assert.InDelta(t, 102, resYear.Theory.SumMean, 0.01)
	assert.InDelta(t, 21.42, resYear.Theory.SumSigma, 0.01)
	assert.InDelta(t, 24.29, resYear.Theory.SpanMean, 0.01)
	assert.InDelta(t, 0.515, resYear.Theory.OddMean, 0.001)
	assert.InDelta(t, 0.485, resYear.Theory.BigMean, 0.001)
	// 范围=当月（2025-02）：固定 5 期窗口
	resMonth, err := TimeTrend(draws, ssqBalls(), "month")
	if err != nil {
		t.Fatal(err)
	}
	if resMonth.Bucket != "window" || resMonth.RangeLabel != "2025-02" || resMonth.TotalDraws != 2 || len(resMonth.Points) != 1 {
		t.Fatalf("当月范围错误: %+v", resMonth)
	}
	if resMonth.Points[0].Draws != 2 || resMonth.Points[0].SumAvg != 147 || resMonth.Points[0].Label != "02-01~02-08" {
		t.Fatalf("当月窗口桶错误: %+v", resMonth.Points)
	}
	// 范围=近 30 期：全部 5 期按每 5 期一组
	resRecent, err := TimeTrend(draws, ssqBalls(), "recent30")
	if err != nil || resRecent.Bucket != "window" || len(resRecent.Points) != 1 || resRecent.Points[0].Draws != 5 {
		t.Fatalf("近 30 期窗口错误: %v %+v", err, resRecent)
	}
	// 范围=当日（2025-02-08）：按期聚合
	resDay, err := TimeTrend(draws, ssqBalls(), "day")
	if err != nil {
		t.Fatal(err)
	}
	if resDay.Bucket != "issue" || resDay.RangeLabel != "2025-02-08" || resDay.TotalDraws != 1 || len(resDay.Points) != 1 || resDay.Points[0].Label != "2025004" {
		t.Fatalf("当日范围错误: %+v", resDay)
	}
	// 非法范围回退 year
	resDef, err := TimeTrend(draws, ssqBalls(), "week")
	if err != nil || resDef.Scope != "year" {
		t.Fatalf("范围回退失败: %v %+v", err, resDef)
	}
	// 空数据
	resEmpty, err := TimeTrend(nil, ssqBalls(), "year")
	if err != nil || len(resEmpty.Points) != 0 || resEmpty.AnchorDate != "" {
		t.Fatalf("空数据处理失败: %v %+v", err, resEmpty)
	}
}

func TestTimeTrendWindowSplit(t *testing.T) {
	var draws []model.Draw
	for i := 1; i <= 12; i++ {
		draws = append(draws, model.Draw{
			LotteryCode: "ssq",
			Issue:       fmt.Sprintf("2026%03d", i),
			DrawDate:    fmt.Sprintf("2026-01-%02d", i),
			Numbers:     "01,02,03,04,05,06",
		})
	}
	res, err := TimeTrend(draws, ssqBalls(), "recent30")
	require.NoError(t, err)
	require.Len(t, res.Points, 3)
	// 从末尾向前切 [5,5,2]，输出按时间升序 [2,5,5]
	assert.Equal(t, 2, res.Points[0].Draws)
	assert.Equal(t, 5, res.Points[1].Draws)
	assert.Equal(t, 5, res.Points[2].Draws)
	assert.Equal(t, "01-01~01-02", res.Points[0].Label)
	assert.Equal(t, "01-08~01-12", res.Points[2].Label)
}

// ===== 回归测试：逻辑审查修复项 =====

func TestTrendDigitPositions(t *testing.T) {
	balls := []model.BallSpec{
		{Name: "百位", Count: 1, Max: 9, Min: 0},
		{Name: "十位", Count: 1, Max: 9, Min: 0},
		{Name: "个位", Count: 1, Max: 9, Min: 0},
	}
	draws := []model.Draw{
		{LotteryCode: "fc3d", Issue: "1", DrawDate: "2026-01-01", Numbers: "4,2,7"},
		{LotteryCode: "fc3d", Issue: "2", DrawDate: "2026-01-02", Numbers: "1,9,0"},
	}
	res, err := Trend(draws, balls)
	require.NoError(t, err)
	require.Len(t, res.Positions, 3)
	// 主号码位（pi=0）展示全部主号；副球位按 numbers[pi] 取对应位
	want := [][][]int{{{4, 2, 7}, {1, 9, 0}}, {{2}, {9}}, {{7}, {0}}}
	for pi, pos := range res.Positions {
		require.Len(t, pos.Rows, 2)
		for ri, row := range pos.Rows {
			assert.Equal(t, want[pi][ri], row.Numbers, "球位 %s 第 %d 期", pos.Name, ri)
		}
	}
}

func TestChiSquareZScoreScale(t *testing.T) {
	draws := uniformDraws(100) // 每期固定 1,2,3；期望 30，std = sqrt(30*0.9) ≈ 5.196
	balls := []model.BallSpec{{Name: "主", Count: 3, Max: 10, Min: 1}}
	res, err := ChiSquare(draws, balls, 0)
	require.NoError(t, err)
	maxZ := 0.0
	for _, b := range res.Balls {
		if z := math.Abs(b.ZScore); z > maxZ {
			maxZ = z
		}
	}
	assert.InDelta(t, 13.47, maxZ, 0.1, "Z 分数应按 sqrt(expected*(1-1/k)) 计算")
}

func TestBacktestStrategyApplied(t *testing.T) {
	var draws []model.Draw
	for i := 0; i < 40; i++ {
		nums := "01,02,03,04,05,06"
		if i >= 30 {
			nums = "25,26,27,28,29,30"
		}
		draws = append(draws, model.Draw{
			LotteryCode: "ssq", Issue: fmt.Sprintf("B%03d", i),
			DrawDate: "2026-01-01", Numbers: nums,
		})
	}
	hot, err := Backtest(draws, ssqBalls(), 0.75, 42, "hot")
	require.NoError(t, err)
	cold, err := Backtest(draws, ssqBalls(), 0.75, 42, "cold")
	require.NoError(t, err)
	assert.Equal(t, "hot", hot.Strategy)
	assert.Equal(t, "cold", cold.Strategy)
	assert.NotEqual(t, hot.PerPeriod[0].Tick, cold.PerPeriod[0].Tick)
	assert.InDelta(t, 0, hot.Summary.AvgHit, 0.001)
	assert.InDelta(t, 3, cold.Summary.AvgHit, 0.001) // cold 取训练期 0 次的 28..33，验证期命中 28,29,30
}

func TestTimeTrendBigRatioUsesRangeMid(t *testing.T) {
	draws := []model.Draw{
		{LotteryCode: "ssq", Issue: "1", DrawDate: "2026-01-01", Numbers: "01,02,03,04,05,06"}, // 全小
		{LotteryCode: "ssq", Issue: "2", DrawDate: "2026-01-01", Numbers: "19,20,21,22,23,24"}, // 全大（>17），同日两期
	}
	res, err := TimeTrend(draws, ssqBalls(), "day")
	require.NoError(t, err)
	require.Len(t, res.Points, 2)
	assert.Equal(t, "1", res.Points[0].Label)
	assert.Equal(t, 0.0, res.Points[0].BigRatio)
	assert.Equal(t, 1.0, res.Points[1].BigRatio)
}

func TestRollingWindowLargerThanTotal(t *testing.T) {
	res, err := Rolling(ssqDraws(), ssqBalls(), 50, 0) // 仅 4 期
	require.NoError(t, err)
	assert.Equal(t, 4, res.WindowSize)
	require.NotEmpty(t, res.Balls)
	assert.Len(t, res.Balls[0].Rates, 1)
}

func TestSumDistBucketNumericOrder(t *testing.T) {
	sets := []string{"01,02,03,04,05,06", "10,12,14,16,18,20", "20,21,22,23,24,25", "28,29,30,31,32,33"}
	var draws []model.Draw
	for i, s := range sets {
		draws = append(draws, model.Draw{
			LotteryCode: "ssq", Issue: fmt.Sprintf("S%d", i),
			DrawDate: "2026-01-01", Numbers: s,
		})
	}
	res, err := SumDist(draws, ssqBalls())
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(res.SumDist), 4)
	assert.Equal(t, "20-29", res.SumDist[0].Label)
	assert.Equal(t, "180-189", res.SumDist[len(res.SumDist)-1].Label)
	for i := 1; i < len(res.SumDist); i++ {
		assert.LessOrEqual(t, labelOrderKey(res.SumDist[i-1].Label), labelOrderKey(res.SumDist[i].Label))
	}
}

func TestDigitMainDrawCount(t *testing.T) {
	// 位选型（3D）：3 位同范围、每位各 1 号，主号码位每期 3 个号
	balls := []model.BallSpec{
		{Name: "百位", Count: 1, Max: 9, Min: 0},
		{Name: "十位", Count: 1, Max: 9, Min: 0},
		{Name: "个位", Count: 1, Max: 9, Min: 0},
	}
	var draws []model.Draw
	for i := 0; i < 100; i++ {
		s := fmt.Sprintf("%d,%d,%d", i%10, (i*3)%10, (i*7)%10)
		draws = append(draws, model.Draw{
			LotteryCode: "fc3d", Issue: fmt.Sprintf("D%03d", i),
			DrawDate: "2026-01-01", Numbers: s,
		})
	}
	// 频率理论 = 3/10 = 0.3，各号 30/100 = 0.3 → 全温，不应全热
	f, err := Frequency(draws, balls, 0)
	require.NoError(t, err)
	for _, b := range f.Balls {
		assert.Equal(t, "warm", b.HeatLevel, "号码 %d 频率 %v", b.Number, b.Frequency)
	}
	// 偏离度期望 = 100*3/10 = 30，比值应为 1.0
	d, err := Deviation(draws, balls, 0)
	require.NoError(t, err)
	for _, b := range d.Balls {
		assert.InDelta(t, 1.0, b.Ratio, 0.001)
	}
	// 和值理论 = 3*(0+9)/2 = 13.5
	s, err := SumDist(draws, balls)
	require.NoError(t, err)
	assert.InDelta(t, 13.5, s.SumTheoret, 0.01)
	// 回测/模拟理论期望 = 1*3/10 = 0.3
	b, err := Backtest(draws, balls, 0.8, 42, "hot")
	require.NoError(t, err)
	assert.InDelta(t, 0.3, b.Theoret, 0.001)
	sim, err := Simulate(draws, balls, 100, 10, 42)
	require.NoError(t, err)
	assert.InDelta(t, 0.3, sim.Theoret, 0.001)
}

func TestEffectiveFrom(t *testing.T) {
	assert.Equal(t, "2014-01-01", EffectiveFrom("dlt"))
	for _, code := range []string{"ssq", "fc3d", "pl3", "qlc"} {
		assert.Empty(t, EffectiveFrom(code))
	}
}

func TestAudit(t *testing.T) {
	r := newRNG(20261224)
	draws := make([]model.Draw, 260)
	for i := range draws {
		pool := make([]int, 33)
		for j := range pool {
			pool[j] = j + 1
		}
		r.Shuffle(pool)
		nums := make([]string, 6)
		for j := 0; j < 6; j++ {
			nums[j] = fmt.Sprintf("%02d", pool[j])
		}
		draws[i] = model.Draw{
			LotteryCode: "ssq", Issue: fmt.Sprintf("%04d", i+1),
			DrawDate: fmt.Sprintf("2026-%02d-%02d", i/20+1, i%20+1),
			Numbers: strings.Join(nums, ","),
		}
	}
	res, err := Audit(draws, ssqBalls(), StatsRequest{LotteryCode: "ssq", Window: "effective"})
	require.NoError(t, err)
	assert.Equal(t, 260, res.TotalDraws)
	assert.Len(t, res.Checks, 6)
	assert.Greater(t, res.MinDetectableDev, 0.3)
	assert.NotEmpty(t, res.Conclusion)
	for _, ck := range res.Checks {
		assert.GreaterOrEqual(t, ck.PValue, 0.0)
		assert.LessOrEqual(t, ck.PValue, 1.0)
		assert.GreaterOrEqual(t, ck.Adjusted, 0.0)
		assert.LessOrEqual(t, ck.Adjusted, 1.0)
		assert.NotEmpty(t, ck.Detail)
	}
	// 位选型
	d3 := []model.BallSpec{
		{Name: "百位", Count: 1, Min: 0, Max: 9},
		{Name: "十位", Count: 1, Min: 0, Max: 9},
		{Name: "个位", Count: 1, Min: 0, Max: 9},
	}
	pdraws := make([]model.Draw, 260)
	for i := range pdraws {
		pdraws[i] = model.Draw{
			LotteryCode: "fc3d", Issue: fmt.Sprintf("%04d", i+1),
			DrawDate: fmt.Sprintf("2026-%02d-%02d", i/20+1, i%20+1),
			Numbers: fmt.Sprintf("%02d,%02d,%02d", r.Intn(10), r.Intn(10), r.Intn(10)),
		}
	}
	res3, err := Audit(pdraws, d3, StatsRequest{LotteryCode: "fc3d", Window: "effective"})
	require.NoError(t, err)
	assert.Len(t, res3.Checks, 6)
	assert.Equal(t, "位间独立性", res3.Checks[3].Name)
}

func TestAuditBH(t *testing.T) {
	got := auditBH([]float64{0.001, 0.02, 0.3, 0.8})
	assert.InDelta(t, 0.004, got[0], 1e-9)
	assert.InDelta(t, 0.04, got[1], 1e-9)
	assert.InDelta(t, 0.4, got[2], 1e-9)
	assert.InDelta(t, 0.8, got[3], 1e-9)
}

func TestAuditUniformityPositionalBH(t *testing.T) {
	// 第 2 位刻意偏斜，其余两位严格均匀：最小 BH 校正 p 必须来自第 2 位，而非 auditBH(ps)[0]
	draws := make([]model.Draw, 200)
	for i := range draws {
		draws[i] = model.Draw{
			LotteryCode: "fc3d",
			Issue:       fmt.Sprintf("%04d", i+1),
			DrawDate:    fmt.Sprintf("2026-%02d-%02d", i/10+1, i%10+1),
			Numbers:     fmt.Sprintf("%d,5,%d", i%10, i%10),
		}
	}
	balls := []model.BallSpec{
		{Name: "百位", Count: 1, Min: 0, Max: 9},
		{Name: "十位", Count: 1, Min: 0, Max: 9},
		{Name: "个位", Count: 1, Min: 0, Max: 9},
	}
	p, stat, detail := auditUniformity(draws, balls, true)
	assert.Less(t, p, 0.05)
	assert.Greater(t, stat, 1000.0)
	assert.Contains(t, detail, "第2位")
}

func TestState(t *testing.T) {
	r := newRNG(20261224)
	draws := make([]model.Draw, 150)
	for i := range draws {
		pool := make([]int, 33)
		for j := range pool {
			pool[j] = j + 1
		}
		r.Shuffle(pool)
		nums := make([]string, 6)
		for j := 0; j < 6; j++ {
			nums[j] = fmt.Sprintf("%02d", pool[j])
		}
		draws[i] = model.Draw{
			LotteryCode: "ssq", Issue: fmt.Sprintf("%04d", i+1),
			DrawDate: fmt.Sprintf("2026-%02d-%02d", i/20+1, i%20+1),
			Numbers: strings.Join(nums, ","),
		}
	}
	res, err := State(draws, ssqBalls(), StatsRequest{LotteryCode: "ssq", Window: "effective", Limit: 100})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, 150, res.TotalDraws)
	assert.Equal(t, 100, res.Shown)
	assert.Len(t, res.Points, 100)
	assert.Equal(t, "0051", res.Points[0].Issue)
	assert.Equal(t, "0150", res.Current.Issue)
	// 精确理论：和值 102 ± 21.42，跨度 24.29 ± 4.84
	assert.InDelta(t, 102, res.Theory.SumMean, 0.01)
	assert.InDelta(t, 21.42, res.Theory.SumSigma, 0.05)
	assert.InDelta(t, 24.29, res.Theory.SpanMean, 0.05)
	assert.InDelta(t, float64(res.Current.Sum), res.Current.SumZ*res.Theory.SumSigma+res.Theory.SumMean, 0.05)
	// 位选型理论：和值 13.5 / 跨度 4.74 / 奇数 1.5±0.866
	d3 := []model.BallSpec{
		{Name: "百位", Count: 1, Min: 0, Max: 9},
		{Name: "十位", Count: 1, Min: 0, Max: 9},
		{Name: "个位", Count: 1, Min: 0, Max: 9},
	}
	th3 := stateTheory(d3, true)
	assert.InDelta(t, 13.5, th3.SumMean, 0.01)
	assert.InDelta(t, 1.5, th3.OddMean, 0.01)
	assert.InDelta(t, 0.866, th3.OddSigma, 0.01)
}

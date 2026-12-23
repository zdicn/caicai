package stats

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// ===== 请求/结果结构 =====

// StatsRequest 统计请求
type StatsRequest struct {
	LotteryCode string `form:"lottery_code" json:"lottery_code"`
	From        string `form:"from" json:"from"` // 统计起始日期（可选）
	To          string `form:"to" json:"to"`
	Position    int    `form:"position" json:"position"` // -1 整体 / 0..n 按球位
	Scope  string `form:"scope" json:"scope"`   // 时间聚合范围 year=当年 / month=当月 / day=当日（走势时间分析用）
	Window string `form:"window" json:"window"` // 统计区间 effective / year / recent200 / recent500 / all
	Limit  int    `form:"limit" json:"limit"`   // 逐期状态走线显示期数（默认 100，上限 1000）
}

// EffectiveFrom 经验证的有效统计起点（结构断点之后），规则声明于 internal/lottery。
func EffectiveFrom(code string) string {
	return lottery.EffectiveFrom(code)
}

// StatsResult 统计结果
type StatsResult struct {
	LotteryCode string     `json:"lottery_code"`
	LotteryName string     `json:"lottery_name"`
	TotalDraws  int        `json:"total_draws"`
	Position    int        `json:"position"` // -1 整体
	Balls       []BallStat `json:"balls"`
}

// BallStat 单号统计
type BallStat struct {
	Number      int     `json:"number"`
	Count       int     `json:"count"`        // 出现次数
	Frequency   float64 `json:"frequency"`    // 频率 = count / total * count_per_draw 归一
	CurrentOmit int     `json:"current_omit"` // 当前遗漏
	MaxOmit     int     `json:"max_omit"`     // 历史最大遗漏
	AvgOmit     float64 `json:"avg_omit"`     // 平均遗漏
	HeatLevel   string  `json:"heat_level"`   // hot / warm / cold
}

// TrendResult 走势数据
type TrendResult struct {
	LotteryCode string     `json:"lottery_code"`
	LotteryName string     `json:"lottery_name"`
	TotalDraws  int        `json:"total_draws"`
	Positions   []TrendPos `json:"positions"`
}

// TrendPos 单个球位的走势
type TrendPos struct {
	Position int        `json:"position"` // 球位索引
	Name     string     `json:"name"`
	Numbers  []int      `json:"numbers"` // 该位号码取值范围（如 1-33）
	Rows     []TrendRow `json:"rows"`    // 按期排列
}

// TrendRow 一期的走势行：numbers 为该期该位开出的号码列表
type TrendRow struct {
	Issue   string `json:"issue"`
	Date    string `json:"date"`
	Numbers []int  `json:"numbers"`
}

// ===== 解析工具 =====

func parseIntList(s string) ([]int, error) {
	if s == "" {
		return nil, nil
	}
	parts := splitAny(s)
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, fmt.Errorf("非法号码 %q", p)
		}
		out = append(out, n)
	}
	return out, nil
}

func splitAny(s string) []string {
	// 逗号分隔（numbers 字段已归一化，这里防御性处理）
	var out []string
	cur := ""
	for _, c := range s {
		if c == ',' || c == ' ' || c == ';' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			continue
		}
		cur += string(c)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sorted := append([]float64(nil), xs...)
	sort.Float64s(sorted)
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// positionNumbers 提取指定球位开出的号码。
// position=0 为主号码（Numbers 全部）；position>0 时按 Special 中的球位偏移和个数取
// （双色球蓝球 1 个 / 大乐透后区 2 个 / 七乐彩特别号 1 个），
// 无特别号时按 Numbers 下标取单个（3D/排列3 各位）。
func positionNumbers(d model.Draw, position int, balls []model.BallSpec) []int {
	nums, err := parseIntList(d.Numbers)
	if err != nil {
		return nil
	}
	if position <= 0 {
		return nums
	}
	if spNums, err := parseIntList(strings.TrimSpace(d.Special)); err == nil && len(spNums) > 0 {
		offset, count := 0, 1
		if position < len(balls) {
			count = balls[position].Count
			for i := 1; i < position && i < len(balls); i++ {
				offset += balls[i].Count
			}
		} else {
			offset = position - 1
		}
		if offset < len(spNums) {
			end := offset + count
			if end > len(spNums) {
				end = len(spNums)
			}
			return spNums[offset:end]
		}
	}
	if position < len(nums) {
		return []int{nums[position]}
	}
	return nil
}

// occurrencesByNumber 收集每个号码出现的期序号（0-based）
func occurrencesByNumber(draws []model.Draw, position int, balls []model.BallSpec) map[int][]int {
	occ := make(map[int][]int)
	for i, d := range draws {
		for _, n := range positionNumbers(d, position, balls) {
			occ[n] = append(occ[n], i)
		}
	}
	return occ
}

// omitStats 由出现位置序列推导当前遗漏、历史最大遗漏与平均遗漏
func omitStats(occ []int, total int) (current, maxOmit int, avg float64) {
	if len(occ) == 0 {
		return total, total, float64(total)
	}
	current = total - 1 - occ[len(occ)-1]
	gaps := make([]int, 0, len(occ)+1)
	prev := -1
	maxOmit = 0
	for _, p := range occ {
		g := p - prev - 1
		gaps = append(gaps, g)
		if g > maxOmit {
			maxOmit = g
		}
		prev = p
	}
	gaps = append(gaps, total-1-prev) // 尾部未出间隔只计入平均遗漏
	sum := 0
	for _, g := range gaps {
		sum += g
	}
	avg = float64(sum) / float64(len(gaps))
	return current, maxOmit, avg
}

// ===== 核心：频率统计 =====

// Frequency 计算指定彩种的号码频率（含遗漏字段，供总览与推荐共用）
func Frequency(draws []model.Draw, balls []model.BallSpec, position int) (*StatsResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	// 确定统计的球位与号码范围
	if position < 0 || position >= len(balls) {
		position = 0
	}
	spec := balls[position]
	occ := occurrencesByNumber(draws, position, balls)
	total := len(draws)
	ballStats := make([]BallStat, 0, spec.Max-spec.Min+1)
	for n := spec.Min; n <= spec.Max; n++ {
		positions := occ[n]
		c := len(positions)
		f := 0.0
		if total > 0 {
			f = float64(c) / float64(total)
		}
		cur, mx, avg := omitStats(positions, total)
		ballStats = append(ballStats, BallStat{
			Number: n, Count: c, Frequency: f,
			CurrentOmit: cur, MaxOmit: mx, AvgOmit: avg,
		})
	}
	// 冷热分档：热 = 频率 > 理论频率×1.2，冷 = 频率 < 理论频率×0.8
	// （小样本下中位数分档会失真，改用当前球位的理论频率为基准；
	//  position=0 选号型取全部主球号、位选型合并多位，副球位按本球位 spec.Count）
	perDraw := spec.Count
	if position == 0 {
		perDraw = mainDrawCount(balls)
	}
	theoretical := 0.0
	if total > 0 {
		theoretical = float64(perDraw) / float64(spec.Max-spec.Min+1)
	}
	for i := range ballStats {
		f := ballStats[i].Frequency
		switch {
		case theoretical > 0 && f > theoretical*1.2:
			ballStats[i].HeatLevel = "hot"
		case theoretical > 0 && f < theoretical*0.8:
			ballStats[i].HeatLevel = "cold"
		default:
			ballStats[i].HeatLevel = "warm"
		}
	}
	return &StatsResult{TotalDraws: total, Position: position, Balls: ballStats}, nil
}

// ===== 核心：遗漏统计 =====

// Omission 计算遗漏值（当前/最大/平均）
func Omission(draws []model.Draw, balls []model.BallSpec, position int) (*StatsResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	if position < 0 || position >= len(balls) {
		position = 0
	}
	spec := balls[position]

	positions := occurrencesByNumber(draws, position, balls)
	total := len(draws)
	res := &StatsResult{TotalDraws: total, Position: position}
	for n := spec.Min; n <= spec.Max; n++ {
		occ := positions[n]
		bs := BallStat{Number: n}
		bs.CurrentOmit, bs.MaxOmit, bs.AvgOmit = omitStats(occ, total)
		if len(occ) == 0 {
			bs.HeatLevel = "cold"
			res.Balls = append(res.Balls, bs)
			continue
		}
		bs.Count = len(occ)
		if total > 0 {
			bs.Frequency = float64(len(occ)) / float64(total)
		}
		bs.HeatLevel = "warm"
		res.Balls = append(res.Balls, bs)
	}
	return res, nil
}

// ===== 核心：走势 =====

// Trend 生成走势数据：每个球位一行，每期该位开出的号码
func Trend(draws []model.Draw, balls []model.BallSpec) (*TrendResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	res := &TrendResult{TotalDraws: len(draws)}
	for pi, spec := range balls {
		pos := TrendPos{
			Position: pi,
			Name:     spec.Name,
			Numbers:  makeRange(spec.Min, spec.Max),
		}
		for _, d := range draws {
			row := TrendRow{Issue: d.Issue, Date: d.DrawDate, Numbers: positionNumbers(d, pi, balls)}
			pos.Rows = append(pos.Rows, row)
		}
		res.Positions = append(res.Positions, pos)
	}
	return res, nil
}

func makeRange(min, max int) []int {
	out := make([]int, 0, max-min+1)
	for i := min; i <= max; i++ {
		out = append(out, i)
	}
	return out
}

// mainDrawCount 返回主号码位（position=0）每期实际开出的号码个数。
// 选号型（双色球/大乐透/七乐彩）：balls[0].Count（6/5/7）。
// 位选型（福彩3D/排列3）：多个球位同范围、每位各出 1 号，主号码位合并为 d.Numbers，
// 实际每期开出 len(balls) 个号（3 个），不能用 balls[0].Count=1 计算理论值。
func mainDrawCount(balls []model.BallSpec) int {
	if len(balls) == 0 {
		return 0
	}
	spec := balls[0]
	if len(balls) > 1 && spec.Count == 1 {
		digit := true
		for _, b := range balls[1:] {
			if b.Count != 1 || b.Min != spec.Min || b.Max != spec.Max {
				digit = false
				break
			}
		}
		if digit {
			return len(balls)
		}
	}
	return spec.Count
}

// ===== 核心：奇偶/大小形态（每期统计） =====

// ShapeResult 形态统计
type ShapeResult struct {
	LotteryCode string      `json:"lottery_code"`
	TotalDraws  int         `json:"total_draws"`
	ShapeDist   []ShapeDist `json:"shape_dist"` // 按奇偶比分组
	SizeDist    []ShapeDist `json:"size_dist"`  // 按大小比分组
	OddAvg      float64     `json:"odd_avg"`    // 平均奇数个数
	BigAvg      float64     `json:"big_avg"`    // 平均大号个数
}

type ShapeDist struct {
	Label string  `json:"label"` // 如 "3奇3偶"
	Count int     `json:"count"`
	Ratio float64 `json:"ratio"`
}

// Shape 计算奇偶/大小分布（默认大小分界 = 号码范围中点）
func Shape(draws []model.Draw, balls []model.BallSpec, position int) (*ShapeResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	if position < 0 || position >= len(balls) {
		position = 0
	}
	spec := balls[position]
	mid := (spec.Min + spec.Max) / 2
	oddMap := map[string]int{}
	sizeMap := map[string]int{}
	oddSum, bigSum, cnt := 0, 0, 0
	for _, d := range draws {
		target := positionNumbers(d, position, balls)
		if len(target) == 0 {
			continue
		}
		odd, big := 0, 0
		for _, n := range target {
			if n%2 == 1 {
				odd++
			}
			if n > mid {
				big++
			}
		}
		oddSum += odd
		bigSum += big
		cnt++
		oddMap[fmt.Sprintf("%d奇%d偶", odd, len(target)-odd)]++
		sizeMap[fmt.Sprintf("%d大%d小", big, len(target)-big)]++
	}
	res := &ShapeResult{TotalDraws: cnt}
	if cnt > 0 {
		res.OddAvg = float64(oddSum) / float64(cnt)
		res.BigAvg = float64(bigSum) / float64(cnt)
	}
	for label, c := range oddMap {
		res.ShapeDist = append(res.ShapeDist, ShapeDist{Label: label, Count: c, Ratio: ratio(c, cnt)})
	}
	for label, c := range sizeMap {
		res.SizeDist = append(res.SizeDist, ShapeDist{Label: label, Count: c, Ratio: ratio(c, cnt)})
	}
	sort.Slice(res.ShapeDist, func(i, j int) bool { return res.ShapeDist[i].Label < res.ShapeDist[j].Label })
	sort.Slice(res.SizeDist, func(i, j int) bool { return res.SizeDist[i].Label < res.SizeDist[j].Label })
	return res, nil
}

func ratio(c, total int) float64 {
	if total == 0 {
		return 0
	}
	return math.Round(float64(c)/float64(total)*10000) / 10000
}

// ===== 组合分析（连号/重号/跨度）=====

// ComboResult 组合分析结果
type ComboResult struct {
	LotteryCode string      `json:"lottery_code"`
	TotalDraws  int         `json:"total_draws"`
	Consecutive []ComboItem `json:"consecutive"` // 连号统计
	Repeat      []ComboItem `json:"repeat"`      // 重号统计（与上期重复）
	Span        []ComboItem `json:"span"`        // 跨度分布
}

// ComboItem 组合统计项
type ComboItem struct {
	Label string  `json:"label"` // 如 "2连号"、"跨度 10-20"
	Count int     `json:"count"`
	Ratio float64 `json:"ratio"`
}

// Combo 计算连号/重号/跨度分布
//
// - 连号：号码排序后相邻差 1 的组数（如 03,04,05 算 2 连号）
// - 重号：与上一期重复的号码个数
// - 跨度：最大号码 - 最小号码
func Combo(draws []model.Draw, balls []model.BallSpec) (*ComboResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	consecMap := map[string]int{}
	repeatMap := map[string]int{}
	spanMap := map[string]int{}
	cnt := 0
	prevNums := map[int]bool{}
	// 跨度分桶：按 10 为间隔分桶（如 0-9, 10-19, ...）
	spanBucket := 10

	for _, d := range draws {
		nums, err := parseIntList(d.Numbers)
		if err != nil {
			continue
		}
		cnt++
		sort.Ints(nums)

		// 连号统计
		consecCount := countConsecutive(nums)
		consecMap[fmt.Sprintf("%d连号", consecCount)]++

		// 重号统计（与上期重复）
		if len(prevNums) > 0 {
			repeatCount := 0
			for _, n := range nums {
				if prevNums[n] {
					repeatCount++
				}
			}
			repeatMap[fmt.Sprintf("%d重号", repeatCount)]++
		}

		// 跨度统计
		if len(nums) >= 2 {
			span := nums[len(nums)-1] - nums[0]
			bucket := (span / spanBucket) * spanBucket
			spanMap[fmt.Sprintf("跨度 %d-%d", bucket, bucket+spanBucket-1)]++
		}

		// 更新上期号码集
		prevNums = make(map[int]bool)
		for _, n := range nums {
			prevNums[n] = true
		}
	}

	res := &ComboResult{TotalDraws: cnt}
	if cnt > 0 {
		for label, c := range consecMap {
			res.Consecutive = append(res.Consecutive, ComboItem{Label: label, Count: c, Ratio: ratio(c, cnt)})
		}
		for label, c := range repeatMap {
			res.Repeat = append(res.Repeat, ComboItem{Label: label, Count: c, Ratio: ratio(c, cnt)})
		}
		for label, c := range spanMap {
			res.Span = append(res.Span, ComboItem{Label: label, Count: c, Ratio: ratio(c, cnt)})
		}
	}
	sortComboItems(res.Consecutive)
	sortComboItems(res.Repeat)
	sortComboItems(res.Span)
	return res, nil
}

// labelOrderKey 从分桶标签中提取首个整数用于数值排序（如 "跨度 10-19" → 10，"100-109" → 100）
func labelOrderKey(label string) int {
	n := 0
	started := false
	for _, c := range label {
		if c >= '0' && c <= '9' {
			started = true
			n = n*10 + int(c-'0')
		} else if started {
			break
		}
	}
	if !started {
		return math.MaxInt
	}
	return n
}

func sortComboItems(items []ComboItem) {
	sort.Slice(items, func(i, j int) bool {
		a, b := labelOrderKey(items[i].Label), labelOrderKey(items[j].Label)
		if a != b {
			return a < b
		}
		return items[i].Label < items[j].Label
	})
}

// countConsecutive 计算连号组数（排序后相邻差 1 的连续段数）
// 例：[1,2,3,5,7,8] → 2 段（[1,2,3] 和 [7,8]）
func countConsecutive(nums []int) int {
	if len(nums) < 2 {
		return 0
	}
	count := 0
	inRow := false
	for i := 1; i < len(nums); i++ {
		if nums[i]-nums[i-1] == 1 {
			if !inRow {
				count++
				inRow = true
			}
		} else {
			inRow = false
		}
	}
	return count
}

// ===== 科学概率计算 =====

// ChiSquareResult 卡方拟合优度检验结果
type ChiSquareResult struct {
	LotteryCode string        `json:"lottery_code"`
	Position    int           `json:"position"`
	TotalDraws  int           `json:"total_draws"`
	TotalObs    int           `json:"total_obs"`  // 观测总次数
	Expected    float64       `json:"expected"`   // 每号期望观测次数
	ChiSq       float64       `json:"chi_sq"`     // 卡方统计量
	DF          int           `json:"df"`         // 自由度
	PValue      float64       `json:"p_value"`    // p 值（越大越接近均匀分布）
	Conclusion  string        `json:"conclusion"` // 结论描述
	Balls       []ChiSqDetail `json:"balls"`      // 每号观测明细
}

// ChiSqDetail 单号观测明细
type ChiSqDetail struct {
	Number    int     `json:"number"`
	Count     int     `json:"count"`
	Expected  float64 `json:"expected"`  // 期望次数
	Deviation float64 `json:"deviation"` // 观测 - 期望
	ZScore    float64 `json:"z_score"`   // 标准化偏差（偏离标准差数）
}

// ChiSquare 卡方拟合优度检验：号码出现次数 vs 均匀分布
//
// H0：号码服从均匀分布（每号出现概率相等）
// χ² = Σ (观测-期望)²/期望，df = k-1
// p < 0.05 → 拒绝 H0（显著偏离均匀）；p >= 0.05 → 不能拒绝（与均匀一致）
//
// 注意：样本量不足时（期望 < 5）检验力有限，结论仅供参考。
func ChiSquare(draws []model.Draw, balls []model.BallSpec, position int) (*ChiSquareResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	if position < 0 || position >= len(balls) {
		position = 0
	}
	spec := balls[position]
	counts, total := countPosition(draws, balls, position)
	totalObs := 0
	for _, c := range counts {
		totalObs += c
	}
	k := spec.Max - spec.Min + 1
	if totalObs == 0 || k == 0 {
		return nil, fmt.Errorf("无有效观测数据")
	}
	expected := float64(totalObs) / float64(k)
	chiSq := 0.0
	details := make([]ChiSqDetail, 0, k)
	// 单号计数的标准差（多项分布）：Var = n·p·(1-p)，p=1/k，expected=n/k
	// 故 std = sqrt(expected · (1 - 1/k))；Z = (观测 - 期望) / std
	std := math.Sqrt(expected * (1 - 1/float64(k)))
	for n := spec.Min; n <= spec.Max; n++ {
		c := counts[n]
		dev := float64(c) - expected
		chiSq += dev * dev / expected
		z := 0.0
		if std > 0 {
			z = dev / std
		}
		details = append(details, ChiSqDetail{Number: n, Count: c, Expected: round(expected, 2), Deviation: round(dev, 2), ZScore: round(z, 3)})
	}
	df := k - 1
	pv := chiSquarePValue(chiSq, df)
	conclusion := conclusionForP(pv)
	return &ChiSquareResult{
		Position: position, TotalDraws: total, TotalObs: totalObs,
		Expected: round(expected, 2), ChiSq: round(chiSq, 3), DF: df, PValue: round(pv, 4),
		Conclusion: conclusion, Balls: details,
	}, nil
}

// countPosition 统计某球位各号码出现次数。返回 (counts, totalDraws)
func countPosition(draws []model.Draw, balls []model.BallSpec, position int) (map[int]int, int) {
	counts := make(map[int]int)
	for _, d := range draws {
		for _, n := range positionNumbers(d, position, balls) {
			counts[n]++
		}
	}
	return counts, len(draws)
}

// DeviationResult 号码偏离度结果（观测 vs 期望）
type DeviationResult struct {
	LotteryCode string          `json:"lottery_code"`
	Position    int             `json:"position"`
	TotalDraws  int             `json:"total_draws"`
	Balls       []BallDeviation `json:"balls"`
}

// BallDeviation 单号偏离度
type BallDeviation struct {
	Number    int     `json:"number"`
	Count     int     `json:"count"`
	Expected  float64 `json:"expected"`   // 期望出现次数
	Ratio     float64 `json:"ratio"`      // 观测/期望比（>1 偏热，<1 偏冷）
	Deviation float64 `json:"deviation"`  // 观测-期望
	HeatLevel string  `json:"heat_level"` // hot/warm/cold
}

// validPosition 将越界球位回退到主球位（position=0）
func validPosition(balls []model.BallSpec, position int) int {
	if position < 0 || position >= len(balls) {
		return 0
	}
	return position
}

// Deviation 计算指定球位各号码观测次数与期望次数的偏离
//
// 期望 = 总期数 × 每号每期期望个数 = total × count / range
func Deviation(draws []model.Draw, balls []model.BallSpec, position int) (*DeviationResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	position = validPosition(balls, position)
	spec := balls[position]
	counts, total := countPosition(draws, balls, position)
	k := spec.Max - spec.Min + 1
	if total == 0 || k == 0 {
		return nil, fmt.Errorf("无有效数据")
	}
	perDraw := spec.Count
	if position == 0 {
		perDraw = mainDrawCount(balls)
	}
	expected := float64(total) * float64(perDraw) / float64(k)
	res := &DeviationResult{Position: position, TotalDraws: total}
	for n := spec.Min; n <= spec.Max; n++ {
		c := counts[n]
		r := float64(c) / expected
		level := "warm"
		switch {
		case r > 1.2:
			level = "hot"
		case r < 0.8:
			level = "cold"
		}
		res.Balls = append(res.Balls, BallDeviation{
			Number: n, Count: c, Expected: round(expected, 2),
			Ratio: round(r, 3), Deviation: round(float64(c)-expected, 2),
			HeatLevel: level,
		})
	}
	return res, nil
}

// RollingResult 滚动窗口出现率
type RollingResult struct {
	LotteryCode string        `json:"lottery_code"`
	Position    int           `json:"position"`
	TotalDraws  int           `json:"total_draws"`
	WindowSize  int           `json:"window_size"`
	Balls       []RollingBall `json:"balls"`
}

// RollingBall 单号滚动出现率序列
type RollingBall struct {
	Number int       `json:"number"`
	Rates  []float64 `json:"rates"` // 各窗口出现率（0-1）
	Avg    float64   `json:"avg"`   // 全期平均出现率
}

// Rolling 计算指定球位每个号码的滚动窗口出现率（窗口 = 最近 N 期，步长 1 期）
//
// 出现率 = 窗口内该号码出现期数 / 窗口大小
// 用于捕捉近期偏态：持续上升 = 走热，持续下降 = 转冷
func Rolling(draws []model.Draw, balls []model.BallSpec, window, position int) (*RollingResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	position = validPosition(balls, position)
	spec := balls[position]
	total := len(draws)
	if total == 0 {
		return nil, fmt.Errorf("无数据")
	}
	if window <= 0 {
		window = 10
	}
	if window > total {
		window = total // 防止 make 负容量 panic；仅输出 1 个全期窗口
	}
	res := &RollingResult{Position: position, TotalDraws: total, WindowSize: window}
	// 预构建每期该球位的号码集合
	sets := make([]map[int]bool, total)
	for i, d := range draws {
		nums := positionNumbers(d, position, balls)
		s := make(map[int]bool, len(nums))
		for _, n := range nums {
			s[n] = true
		}
		sets[i] = s
	}
	for n := spec.Min; n <= spec.Max; n++ {
		rates := make([]float64, 0, total-window+1)
		sum := 0
		for i := 0; i+window <= total; i++ {
			cnt := 0
			for j := i; j < i+window; j++ {
				if sets[j][n] {
					cnt++
				}
			}
			rate := float64(cnt) / float64(window)
			rates = append(rates, round(rate, 4))
			sum += cnt
		}
		avg := 0.0
		if len(rates) > 0 {
			avg = float64(sum) / float64(total-window+1) / float64(window)
		}
		res.Balls = append(res.Balls, RollingBall{Number: n, Rates: rates, Avg: round(avg, 4)})
	}
	return res, nil
}

// SumDistResult 和值/跨度分布（与理论对比）
type SumDistResult struct {
	LotteryCode string      `json:"lottery_code"`
	TotalDraws  int         `json:"total_draws"`
	SumDist     []ComboItem `json:"sum_dist"`    // 和值分布（分桶）
	SpanDist    []ComboItem `json:"span_dist"`   // 跨度分布（分桶）
	SumMean     float64     `json:"sum_mean"`    // 实际和值均值
	SumTheoret  float64     `json:"sum_theoret"` // 理论和值均值
	SpanMean    float64     `json:"span_mean"`   // 实际跨度均值
	SpanStd     float64     `json:"span_std"`    // 实际跨度标准差
}

// SumDist 计算和值/跨度分布，并与理论均值对比
//
// 理论均值（均匀分布）：单号均值 = (min+max)/2；k 个主号码和的均值 = k × 单号均值
func SumDist(draws []model.Draw, balls []model.BallSpec) (*SumDistResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	spec := balls[0]
	sumMap := map[int]int{}  // 和值桶 -> 期数
	spanMap := map[int]int{} // 跨度桶 -> 期数
	sumCnt, spanCnt := 0, 0
	sumSum, spanSum := 0.0, 0.0
	spanSq := 0.0
	sumBucket := 10
	spanBucket := 10
	for _, d := range draws {
		nums, err := parseIntList(d.Numbers)
		if err != nil || len(nums) == 0 {
			continue
		}
		sort.Ints(nums)
		sum := 0
		for _, n := range nums {
			sum += n
		}
		span := nums[len(nums)-1] - nums[0]
		sb := (sum / sumBucket) * sumBucket
		sp := (span / spanBucket) * spanBucket
		sumMap[sb]++
		spanMap[sp]++
		sumCnt++
		spanCnt++
		sumSum += float64(sum)
		spanSum += float64(span)
		spanSq += float64(span * span)
	}
	if sumCnt == 0 {
		return nil, fmt.Errorf("无有效数据")
	}
	res := &SumDistResult{
		TotalDraws: sumCnt,
		SumMean:    round(sumSum/float64(sumCnt), 2),
		SumTheoret: round(float64(mainDrawCount(balls))*float64(spec.Min+spec.Max)/2.0, 2),
		SpanMean:   round(spanSum/float64(spanCnt), 2),
	}
	if spanCnt > 1 {
		mean := res.SpanMean
		variance := spanSq/float64(spanCnt) - mean*mean
		if variance > 0 {
			res.SpanStd = round(math.Sqrt(variance), 2)
		}
	}
	for sb, c := range sumMap {
		res.SumDist = append(res.SumDist, ComboItem{Label: fmt.Sprintf("%d-%d", sb, sb+sumBucket-1), Count: c, Ratio: ratio(c, sumCnt)})
	}
	for sb, c := range spanMap {
		res.SpanDist = append(res.SpanDist, ComboItem{Label: fmt.Sprintf("%d-%d", sb, sb+spanBucket-1), Count: c, Ratio: ratio(c, spanCnt)})
	}
	sortComboItems(res.SumDist)
	sortComboItems(res.SpanDist)
	return res, nil
}

// round 四舍五入到 n 位小数
func round(f float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(f*p) / p
}

// ===== 卡方检验数学辅助（正则化不完全 Gamma 函数）=====

// chiSquarePValue 计算卡方分布的 p 值（上尾概率）
//
// p = P(X² >= x) = 1 - P(a, x/2)，a = df/2
// P(a, x) 为正则化下不完全 Gamma 函数
func chiSquarePValue(x float64, df int) float64 {
	if x <= 0 || df <= 0 {
		return 1
	}
	a := float64(df) / 2
	return 1 - gammainc(a, x/2)
}

// gammainc 正则化下不完全 Gamma 函数 P(a, x)
//
// x < a+1：级数展开（Numerical Recipes）
// x >= a+1：连分式（Lentz 算法）
func gammainc(a, x float64) float64 {
	if x < 0 {
		return 0
	}
	if x == 0 {
		return 0
	}
	if x < a+1 {
		return gammaincSeries(a, x)
	}
	return 1 - gammaincContFrac(a, x)
}

func gammaincSeries(a, x float64) float64 {
	const (
		maxIter = 200
		epslon  = 3e-7
		fpmTiny = 1e-30
	)
	gln := logGamma(a)
	ap := a
	sum := 1.0 / a
	del := sum
	for it := 0; it < maxIter; it++ {
		ap++
		sum *= x / ap
		del += sum
		if math.Abs(sum) < math.Abs(del)*epslon {
			break
		}
	}
	return del * math.Exp(-x+a*math.Log(x)-gln)
}

func gammaincContFrac(a, x float64) float64 {
	const (
		maxIter = 200
		epslon  = 3e-7
		fpmTiny = 1e-30
	)
	gln := logGamma(a)
	b := x + 1 - a
	c := 1 / fpmTiny
	d := 1 / b
	h := d
	for i := 1; i <= maxIter; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < fpmTiny {
			d = fpmTiny
		}
		c = b + an/c
		if math.Abs(c) < fpmTiny {
			c = fpmTiny
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < epslon {
			break
		}
	}
	return math.Exp(-x+a*math.Log(x)-gln) * h
}

// logGamma ln(Γ(x))，Lanczos 近似（g=7, n=9）
func logGamma(x float64) float64 {
	const (
		g = 7
	)
	coef := [9]float64{
		0.99999999999980993,
		676.5203681218851,
		-1259.1392167224028,
		771.32342877765313,
		-176.61502916214059,
		12.507343278686905,
		-0.13857109526572012,
		9.9843695780195716e-6,
		1.5056327351493116e-7,
	}
	if x < 0.5 {
		// 反射公式
		return math.Log(math.Pi/math.Sin(math.Pi*x)) - logGamma(1-x)
	}
	x -= 1
	a := coef[0]
	t := x + g + 0.5
	for i := 1; i < 9; i++ {
		a += coef[i] / (x + float64(i))
	}
	return 0.5*math.Log(2*math.Pi) + (x+0.5)*math.Log(t) - t + math.Log(a)
}

// conclusionForP 根据 p 值给出检验结论（中文，供前端展示）
func conclusionForP(p float64) string {
	switch {
	case p < 0.01:
		return "显著偏离均匀分布（p<0.01，拒绝原假设：号码出现概率不等）"
	case p < 0.05:
		return "显著偏离均匀分布（p<0.05，拒绝原假设：号码出现概率不等）"
	default:
		return "与均匀分布一致（p≥0.05，不能拒绝原假设：号码可视为等概率）"
	}
}

// ===== 回测与蒙特卡洛模拟 =====

// BacktestResult 选号策略回测结果
type BacktestResult struct {
	LotteryCode  string          `json:"lottery_code"`
	TotalDraws   int             `json:"total_draws"`
	TrainPeriods int             `json:"train_periods"`
	TestPeriods  int             `json:"test_periods"`
	Strategy     string          `json:"strategy"`
	Theoret      float64         `json:"theoret"`
	Summary      BacktestSummary `json:"summary"`
	Dist         []ComboItem     `json:"dist"` // 命中个数分布（0..k）
	PerPeriod    []BacktestRow   `json:"per_period"`
}

// BacktestSummary 回测汇总
type BacktestSummary struct {
	TotalTickets int     `json:"total_tickets"`
	AvgHit       float64 `json:"avg_hit"`    // 平均每期命中号码数
	MaxHit       int     `json:"max_hit"`    // 单期最高命中
	FullCount    int     `json:"full_count"` // 全中次数
}

// BacktestRow 单期回测明细
type BacktestRow struct {
	Issue string `json:"issue"`
	Date  string `json:"date"`
	Hit   int    `json:"hit"`
	Tick  []int  `json:"tick"` // 选中的号码
}

// SimulateResult 蒙特卡洛模拟结果
type SimulateResult struct {
	LotteryCode string          `json:"lottery_code"`
	Sims        int             `json:"sims"`
	PerDraw     int             `json:"per_draw"`
	MaxNumber   int             `json:"max_number"`
	Theoret     float64         `json:"theoret"`
	Summary     SimulateSummary `json:"summary"`
	Dist        []ComboItem     `json:"dist"` // 命中个数分布
}

// SimulateSummary 模拟汇总
type SimulateSummary struct {
	AvgHit float64 `json:"avg_hit"`
	MinHit float64 `json:"min_hit"`
	MaxHit float64 `json:"max_hit"`
}

// Backtest 历史回测：用前 (1-trainRatio) 期训练选号策略，在后 trainRatio 期验证
//
// 策略：
//   - hot：训练期出现次数最多的 k 个号
//   - cold：训练期出现次数最少的 k 个号
//   - balance：区间均衡（按号码范围分 k 段，每段取该段最高频，不足则补齐）
//   - random：训练期内随机出现过的 k 个号
//
// 理论期望（均匀抽取下）：k × m / N，N=号码总数，k=选号数，m=主号码位每期开出数
func Backtest(draws []model.Draw, balls []model.BallSpec, trainRatio float64, seed int64, strategy string) (*BacktestResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	if len(draws) < 10 {
		return nil, fmt.Errorf("回测至少需要 10 期数据（当前 %d）", len(draws))
	}
	if trainRatio <= 0 || trainRatio >= 1 {
		trainRatio = 0.8
	}
	spec := balls[0]
	k, m := spec.Count, mainDrawCount(balls)
	n := spec.Max - spec.Min + 1
	if n <= 0 || k <= 0 {
		return nil, fmt.Errorf("彩种配置异常")
	}
	trainEnd := int(float64(len(draws)) * trainRatio)
	if trainEnd < 5 {
		trainEnd = 5
	}
	if trainEnd >= len(draws) {
		trainEnd = len(draws) - 1
	}
	train := draws[:trainEnd]
	test := draws[trainEnd:]

	rng := newRNG(seed)
	if strategy != "hot" && strategy != "cold" && strategy != "balance" && strategy != "random" {
		strategy = "hot"
	}
	pick := pickStrategy(train, spec, rng, strategy)

	res := &BacktestResult{
		TotalDraws: len(draws), TrainPeriods: trainEnd, TestPeriods: len(test),
		Strategy: strategy, Theoret: round(float64(k)*float64(m)/float64(n), 3),
	}
	hitDist := map[int]int{}
	var hitSum, fullCnt, maxHit int
	for _, d := range test {
		actual, err := parseIntList(d.Numbers)
		if err != nil || len(actual) == 0 {
			continue
		}
		set := make(map[int]bool, len(actual))
		for _, x := range actual {
			set[x] = true
		}
		hit := 0
		for _, x := range pick {
			if set[x] {
				hit++
			}
		}
		res.PerPeriod = append(res.PerPeriod, BacktestRow{Issue: d.Issue, Date: d.DrawDate, Hit: hit, Tick: append([]int(nil), pick...)})
		hitDist[hit]++
		hitSum += hit
		if hit > maxHit {
			maxHit = hit
		}
		if hit == k {
			fullCnt++
		}
	}
	avgHit := 0.0
	if len(res.PerPeriod) > 0 {
		avgHit = round(float64(hitSum)/float64(len(res.PerPeriod)), 3)
	}
	res.Summary = BacktestSummary{
		TotalTickets: len(res.PerPeriod), AvgHit: avgHit,
		MaxHit: maxHit, FullCount: fullCnt,
	}
	for h := 0; h <= k; h++ {
		if c, ok := hitDist[h]; ok {
			res.Dist = append(res.Dist, ComboItem{Label: fmt.Sprintf("%d个命中", h), Count: c, Ratio: ratio(c, len(res.PerPeriod))})
		}
	}
	return res, nil
}

// pickStrategy 按策略选号（k 个号码）
func pickStrategy(train []model.Draw, spec model.BallSpec, rng *rngImpl, strategy string) []int {
	k := spec.Count
	counts, _ := countPosition(train, nil, 0)
	type numCount struct {
		num int
		cnt int
	}
	// 候选池：范围内所有号码
	cands := make([]numCount, 0, spec.Max-spec.Min+1)
	for x := spec.Min; x <= spec.Max; x++ {
		cands = append(cands, numCount{num: x, cnt: counts[x]})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].cnt != cands[j].cnt {
			return cands[i].cnt > cands[j].cnt
		}
		return cands[i].num < cands[j].num
	})
	pick := make([]int, 0, k)
	switch strategy {
	case "hot":
		for i := 0; i < k && i < len(cands); i++ {
			pick = append(pick, cands[i].num)
		}
	case "cold":
		// 从低频开始（反转排序结果）
		for i := len(cands) - 1; i >= 0 && len(pick) < k; i-- {
			pick = append(pick, cands[i].num)
		}
	case "random":
		pool := make([]int, 0, len(cands))
		for _, c := range cands {
			pool = append(pool, c.num)
		}
		rng.Shuffle(pool)
		for i := 0; i < k && i < len(pool); i++ {
			pick = append(pick, pool[i])
		}
	default: // balance：区间均衡
		segments := k
		if segments <= 0 {
			segments = 1
		}
		segSize := (spec.Max - spec.Min + 1 + segments - 1) / segments
		used := make(map[int]bool)
		for s := 0; s < segments && len(pick) < k; s++ {
			lo := spec.Min + s*segSize
			hi := lo + segSize - 1
			if hi > spec.Max {
				hi = spec.Max
			}
			if lo > spec.Max {
				break
			}
			var seg []numCount
			for _, c := range cands {
				if c.num >= lo && c.num <= hi && !used[c.num] {
					seg = append(seg, c)
				}
			}
			if len(seg) == 0 {
				continue
			}
			pick = append(pick, seg[0].num)
			used[seg[0].num] = true
		}
		// 不足补齐（全局最高频剩余）
		for i := 0; i < len(cands) && len(pick) < k; i++ {
			if !used[cands[i].num] {
				pick = append(pick, cands[i].num)
				used[cands[i].num] = true
			}
		}
	}
	sort.Ints(pick)
	return pick
}

// Simulate 蒙特卡洛模拟：均匀随机抽取验证基线
//
// 每次模拟 = 1 注 k 个号，模拟 perDraw 期，每期从 [min,max] 均匀无放回抽 m 个号，
// 统计每期命中数（选号 ∩ 开奖）。N 次模拟后输出命中分布与均值。
func Simulate(draws []model.Draw, balls []model.BallSpec, sims int, perDraw int, seed int64) (*SimulateResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("无球位定义")
	}
	if sims <= 0 {
		sims = 10000
	}
	if perDraw <= 0 {
		perDraw = 30
	}
	if perDraw > 1000 {
		perDraw = 1000
	}
	spec := balls[0]
	k, m := spec.Count, mainDrawCount(balls)
	n := spec.Max - spec.Min + 1
	if n <= 0 || k <= 0 || m <= 0 {
		return nil, fmt.Errorf("彩种配置异常")
	}
	rng := newRNG(seed)
	// 每次模拟固定选号（均匀随机 k 个号）
	tickets := make([][]int, sims)
	for i := 0; i < sims; i++ {
		all := make([]int, n)
		for j := range all {
			all[j] = spec.Min + j
		}
		rng.Shuffle(all)
		tickets[i] = append([]int(nil), all[:k]...)
	}
	hitDist := map[int]int{}
	hitSum := 0.0
	minHit, maxHit := float64(k), 0.0
	totalHits := 0
	for _, tick := range tickets {
		set := make(map[int]bool, k)
		for _, x := range tick {
			set[x] = true
		}
		for d := 0; d < perDraw; d++ {
			// 每期均匀抽 m 个号
			all := make([]int, n)
			for j := range all {
				all[j] = spec.Min + j
			}
			rng.Shuffle(all)
			hit := 0
			for _, x := range all[:m] {
				if set[x] {
					hit++
				}
			}
			hitDist[hit]++
			hitSum += float64(hit)
			totalHits++
			if float64(hit) < minHit {
				minHit = float64(hit)
			}
			if float64(hit) > maxHit {
				maxHit = float64(hit)
			}
		}
	}
	res := &SimulateResult{
		Sims: sims, PerDraw: perDraw, MaxNumber: spec.Max,
		Theoret: round(float64(k)*float64(m)/float64(n), 3),
		Summary: SimulateSummary{AvgHit: round(hitSum/float64(totalHits), 3), MinHit: minHit, MaxHit: maxHit},
	}
	for h := 0; h <= k; h++ {
		if c, ok := hitDist[h]; ok {
			res.Dist = append(res.Dist, ComboItem{Label: fmt.Sprintf("%d个命中", h), Count: c, Ratio: ratio(c, totalHits)})
		}
	}
	return res, nil
}

// ===== 确定性随机源（可复现）=====

type rngImpl struct {
	state uint64
}

func newRNG(seed int64) *rngImpl {
	if seed == 0 {
		seed = int64(time.Now().UnixNano())
	}
	return &rngImpl{state: uint64(seed)*2862933555777941757 + 3037000493}
}

func (r *rngImpl) Uint64() uint64 {
	// xorshift64*
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *rngImpl) Intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.Uint64() % uint64(n))
}

func (r *rngImpl) Shuffle(s []int) {
	for i := len(s) - 1; i > 0; i-- {
		j := r.Intn(i + 1)
		s[i], s[j] = s[j], s[i]
	}
}

// ===== 时间维度聚合分析（按范围与固定样本窗口，趋势图用，不逐期展开） =====

// TimeTheory 由球位配置解析推导的理论基线（无放回抽样口径）
type TimeTheory struct {
	SumMean  float64 `json:"sum_mean"`  // 和值理论均值
	SumSigma float64 `json:"sum_sigma"` // 和值理论标准差
	SpanMean float64 `json:"span_mean"` // 跨度理论均值
	OddMean  float64 `json:"odd_mean"`  // 奇数理论占比
	BigMean  float64 `json:"big_mean"`  // 大号理论占比
}

// TimeTrendResult 时间聚合走势结果
type TimeTrendResult struct {
	LotteryCode string      `json:"lottery_code"`
	LotteryName string      `json:"lottery_name"`
	Scope       string      `json:"scope"`        // year / month / day / recent30 / recent100
	RangeLabel  string      `json:"range_label"`  // "2026年" / "2026-12" / "近 30 期" / "2026-12-23"
	AnchorDate  string      `json:"anchor_date"`  // 最新开奖日期（范围锚点）
	Bucket      string      `json:"bucket"`       // month / window / issue
	BucketLabel string      `json:"bucket_label"` // "月" / "每5期" / "每10期" / "期"
	TotalDraws  int         `json:"total_draws"`  // 范围内开奖期数
	Theory      TimeTheory  `json:"theory"`       // 理论基线
	Points      []TimePoint `json:"points"`       // 按时间升序
}

// TimePoint 单个时间点的聚合统计
type TimePoint struct {
	Label    string  `json:"label"`     // "01月" / "12-01~12-05" / 期号
	Draws    int     `json:"draws"`     // 该桶实际有效样本数
	SumAvg   float64 `json:"sum_avg"`   // 平均和值（主号码和）
	SpanAvg  float64 `json:"span_avg"`  // 平均跨度（最大-最小）
	OddRatio float64 `json:"odd_ratio"` // 平均奇数占比
	BigRatio float64 `json:"big_ratio"` // 平均大号占比
}

// TimeTrend 按范围筛选并聚合开奖数据为走势点。
// scope: year=当年按月、month=当月每5期、recent30=近30期每5期、recent100=近100期每10期、day=当日按期。
// 以该彩种最新开奖日期为锚点（非系统时间，避免未开奖日空图）；按期数分桶保证每点样本量可比。
func TimeTrend(draws []model.Draw, balls []model.BallSpec, scope string) (*TimeTrendResult, error) {
	switch scope {
	case "year", "month", "day", "recent30", "recent100":
	default:
		scope = "year"
	}
	sorted := append([]model.Draw(nil), draws...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].DrawDate != sorted[j].DrawDate {
			return sorted[i].DrawDate < sorted[j].DrawDate
		}
		return sorted[i].Issue < sorted[j].Issue
	})
	res := &TimeTrendResult{Scope: scope, Theory: timeTheory(balls)}
	if len(sorted) == 0 {
		return res, nil
	}
	anchor := sorted[len(sorted)-1].DrawDate
	if len(anchor) > 10 {
		anchor = anchor[:10]
	}
	res.AnchorDate = anchor

	var sel []model.Draw
	var bucket, bucketLabel, rangeLabel string
	window := 0
	switch scope {
	case "year":
		prefix := anchor[:4]
		rangeLabel, bucket, bucketLabel = prefix+"年", "month", "月"
		for _, d := range sorted {
			if len(d.DrawDate) >= 4 && d.DrawDate[:4] == prefix {
				sel = append(sel, d)
			}
		}
	case "month":
		prefix := anchor[:7]
		rangeLabel, bucket, bucketLabel, window = prefix, "window", "每5期", 5
		for _, d := range sorted {
			if len(d.DrawDate) >= 7 && d.DrawDate[:7] == prefix {
				sel = append(sel, d)
			}
		}
	case "day":
		prefix := anchor[:10]
		rangeLabel, bucket, bucketLabel = prefix, "issue", "期"
		for _, d := range sorted {
			if len(d.DrawDate) >= 10 && d.DrawDate[:10] == prefix {
				sel = append(sel, d)
			}
		}
	case "recent30":
		rangeLabel, bucket, bucketLabel, window = "近 30 期", "window", "每5期", 5
		sel = tailDraws(sorted, 30)
	case "recent100":
		rangeLabel, bucket, bucketLabel, window = "近 100 期", "window", "每10期", 10
		sel = tailDraws(sorted, 100)
	}
	res.RangeLabel, res.Bucket, res.BucketLabel, res.TotalDraws = rangeLabel, bucket, bucketLabel, len(sel)
	res.Points = aggregateDrawGroups(sel, balls, bucket, window)
	return res, nil
}

func tailDraws(draws []model.Draw, n int) []model.Draw {
	if len(draws) <= n {
		return draws
	}
	return draws[len(draws)-n:]
}

type drawGroup struct {
	label string
	rows  []model.Draw
}

// aggregateDrawGroups 按桶分组并计算形态均值
func aggregateDrawGroups(sel []model.Draw, balls []model.BallSpec, bucket string, window int) []TimePoint {
	mid := 0
	if len(balls) > 0 {
		mid = (balls[0].Min + balls[0].Max) / 2
	}
	var groups []drawGroup
	switch bucket {
	case "month":
		idx := map[string]int{}
		for _, d := range sel {
			if len(d.DrawDate) < 7 {
				continue
			}
			label := d.DrawDate[5:7] + "月"
			i, ok := idx[label]
			if !ok {
				i = len(groups)
				idx[label] = i
				groups = append(groups, drawGroup{label: label})
			}
			groups[i].rows = append(groups[i].rows, d)
		}
	case "issue":
		for _, d := range sel {
			groups = append(groups, drawGroup{label: d.Issue, rows: []model.Draw{d}})
		}
	case "window":
		if window <= 0 {
			window = 5
		}
		// 从末尾向前按固定期数切分，保证每点样本量一致（最早一组可能不足窗口）
		for end := len(sel); end > 0; end -= window {
			start := end - window
			if start < 0 {
				start = 0
			}
			chunk := sel[start:end]
			groups = append(groups, drawGroup{label: dateRangeLabel(chunk), rows: chunk})
		}
		for i, j := 0, len(groups)-1; i < j; i, j = i+1, j-1 {
			groups[i], groups[j] = groups[j], groups[i]
		}
	}
	points := make([]TimePoint, 0, len(groups))
	for _, g := range groups {
		p := TimePoint{Label: g.label}
		var sumSum, sumSpan, sumOdd, sumBig float64
		for _, d := range g.rows {
			nums, err := parseIntList(d.Numbers)
			if err != nil || len(nums) == 0 {
				continue
			}
			p.Draws++
			sum, span, odd, big := shapeStats(nums, mid)
			sumSum += float64(sum)
			sumSpan += float64(span)
			sumOdd += odd
			sumBig += big
		}
		if p.Draws > 0 {
			p.SumAvg = round(sumSum/float64(p.Draws), 1)
			p.SpanAvg = round(sumSpan/float64(p.Draws), 1)
			p.OddRatio = round(sumOdd/float64(p.Draws), 3)
			p.BigRatio = round(sumBig/float64(p.Draws), 3)
		}
		points = append(points, p)
	}
	return points
}

// dateRangeLabel 一组开奖的日期区间标签
func dateRangeLabel(rows []model.Draw) string {
	if len(rows) == 0 {
		return ""
	}
	first, last := rows[0].DrawDate, rows[len(rows)-1].DrawDate
	if len(first) < 10 || len(last) < 10 {
		return first
	}
	if first[:10] == last[:10] {
		return first[5:10]
	}
	return first[5:10] + "~" + last[5:10]
}

// timeTheory 由球位配置推导理论基线（无放回抽样：Var(sum)=k(N-k)(N+1)/12，E[span]=(k-1)(N+1)/(k+1)）
func timeTheory(balls []model.BallSpec) TimeTheory {
	if len(balls) == 0 {
		return TimeTheory{}
	}
	spec := balls[0]
	k := mainDrawCount(balls)
	if k <= 0 {
		k = spec.Count
	}
	n := spec.Max - spec.Min + 1
	if n <= 0 || k <= 0 {
		return TimeTheory{}
	}
	mid := (spec.Min + spec.Max) / 2
	oddCnt, bigCnt := 0, 0
	for v := spec.Min; v <= spec.Max; v++ {
		if v%2 == 1 {
			oddCnt++
		}
		if v > mid {
			bigCnt++
		}
	}
	return TimeTheory{
		SumMean:  round(float64(k*(spec.Min+spec.Max))/2, 2),
		SumSigma: round(math.Sqrt(float64(k*(n-k)*(n+1))/12), 2),
		SpanMean: round(float64((k-1)*(n+1))/float64(k+1), 2),
		OddMean:  round(float64(oddCnt)/float64(n), 3),
		BigMean:  round(float64(bigCnt)/float64(n), 3),
	}
}

// shapeStats 单期形态统计：和值、跨度、奇数占比、大号占比（大号=超过号码范围中点 mid）
func shapeStats(nums []int, mid int) (sum, span int, oddRatio, bigRatio float64) {
	if len(nums) == 0 {
		return 0, 0, 0, 0
	}
	minN, maxN := nums[0], nums[0]
	for _, n := range nums {
		sum += n
		if n < minN {
			minN = n
		}
		if n > maxN {
			maxN = n
		}
	}
	span = maxN - minN
	odd, big := 0, 0
	for _, n := range nums {
		if n%2 == 1 {
			odd++
		}
		if n > mid {
			big++
		}
	}
	return sum, span, float64(odd) / float64(len(nums)), float64(big) / float64(len(nums))
}

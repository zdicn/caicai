package stats

import (
	"math"

	"caipiao/internal/model"
)

// StateResult 真实逐期走线与当前状态（统计过程控制图，非预测）
type StateResult struct {
	LotteryCode string       `json:"lottery_code"`
	Window      string       `json:"window"`
	Limit       int          `json:"limit"`
	TotalDraws  int          `json:"total_draws"` // 窗口内总期数
	Shown       int          `json:"shown"`       // 本次返回点数
	From        string       `json:"from"`
	To          string       `json:"to"`
	Theory      StateTheory  `json:"theory"`
	Points      []StatePoint `json:"points"` // 按开奖时间升序
	Current     StatePoint   `json:"current"`
	Summary     StateSummary `json:"summary"`
}

// StateTheory 四个形态指标的精确理论均值与标准差
type StateTheory struct {
	SumMean   float64 `json:"sum_mean"`
	SumSigma  float64 `json:"sum_sigma"`
	SpanMean  float64 `json:"span_mean"`
	SpanSigma float64 `json:"span_sigma"`
	OddMean   float64 `json:"odd_mean"`
	OddSigma  float64 `json:"odd_sigma"`
	BigMean   float64 `json:"big_mean"`
	BigSigma  float64 `json:"big_sigma"`
}

// StatePoint 单期真实形态读数及相对理论的 Z 分数
type StatePoint struct {
	Issue string  `json:"issue"`
	Date  string  `json:"date"`
	Sum   int     `json:"sum"`
	Span  int     `json:"span"`
	Odd   int     `json:"odd"`
	Big   int     `json:"big"`
	SumZ  float64 `json:"sum_z"`
	SpanZ float64 `json:"span_z"`
	OddZ  float64 `json:"odd_z"`
	BigZ  float64 `json:"big_z"`
}

// StateSummary 近 N 期状态摘要
type StateSummary struct {
	SumAvg   float64 `json:"sum_avg"`
	SpanAvg  float64 `json:"span_avg"`
	OddAvg   float64 `json:"odd_avg"`
	BigAvg   float64 `json:"big_avg"`
	SumZ     float64 `json:"sum_z"`   // 窗口均值相对理论的 Z（已除 sqrt(n)）
	SpanZ    float64 `json:"span_z"`
	OddZ     float64 `json:"odd_z"`
	BigZ     float64 `json:"big_z"`
	Beyond1  int     `json:"beyond_1"`  // 至少一项 |z|>1 的期数
	Beyond2  int     `json:"beyond_2"`  // 至少一项 |z|>2 的期数
	Streak   int     `json:"streak"`    // 最新一期向前连续至少一项 |z|>1 的期数
	StreakZ  float64 `json:"streak_z"`  // 连续偏离方向上最新期的最大 |z|
}

// stateTheory 由球位配置推导精确理论基线。
// 和值/跨度复用 auditShapeTheory（选号型无放回精确分布、位选型 1000 种等可能枚举）；
// 奇数/大号个数：位选型多项/二项分布，选号型超几何分布（含有限总体修正）。
func stateTheory(balls []model.BallSpec, pos bool) StateTheory {
	if len(balls) == 0 {
		return StateTheory{}
	}
	sumMean, sumVar, spanMean, spanVar := auditShapeTheory(balls, pos)
	spec := balls[0]
	N := spec.Max - spec.Min + 1
	k := 3
	if !pos {
		k = spec.Count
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
	oddP, bigP := float64(oddCnt)/float64(N), float64(bigCnt)/float64(N)
	corr := 1.0
	if !pos && N > 1 {
		corr = float64(N-k) / float64(N-1)
	}
	oddMean, bigMean := float64(k)*oddP, float64(k)*bigP
	return StateTheory{
		SumMean:   round(sumMean, 3),
		SumSigma:  round(math.Sqrt(sumVar), 3),
		SpanMean:  round(spanMean, 3),
		SpanSigma: round(math.Sqrt(spanVar), 3),
		OddMean:   round(oddMean, 3),
		OddSigma:  round(math.Sqrt(float64(k)*oddP*(1-oddP)*corr), 3),
		BigMean:   round(bigMean, 3),
		BigSigma:  round(math.Sqrt(float64(k)*bigP*(1-bigP)*corr), 3),
	}
}

// State 对窗口内最近 limit 期生成真实形态走线与当前状态。
// draws 必须已按开奖时间升序且完成统计区间过滤（由 StatsService.load 保证）。
func State(draws []model.Draw, balls []model.BallSpec, req StatsRequest) (*StateResult, error) {
	if len(draws) == 0 || len(balls) == 0 {
		return nil, nil
	}
	limit := req.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	start := 0
	if len(draws) > limit {
		start = len(draws) - limit
	}
	seg := draws[start:]
	pos := auditIsPositional(balls)
	th := stateTheory(balls, pos)
	mid := (balls[0].Min + balls[0].Max) / 2
	res := &StateResult{
		LotteryCode: req.LotteryCode,
		Window:      req.Window,
		Limit:       limit,
		TotalDraws:  len(draws),
		Shown:       len(seg),
		From:        seg[0].DrawDate,
		To:          seg[len(seg)-1].DrawDate,
		Theory:      th,
		Points:      make([]StatePoint, 0, len(seg)),
	}
	z := func(v, mean, sigma float64) float64 {
		if sigma <= 0 {
			return 0
		}
		return round((v-mean)/sigma, 3)
	}
	for _, d := range seg {
		nums, err := parseIntList(d.Numbers)
		if err != nil || len(nums) == 0 {
			continue
		}
		sum, span, oddRatio, bigRatio := shapeStats(nums, mid)
		k := len(nums)
		p := StatePoint{
			Issue: d.Issue,
			Date:  d.DrawDate,
			Sum:   sum,
			Span:  span,
			Odd:   int(math.Round(oddRatio * float64(k))),
			Big:   int(math.Round(bigRatio * float64(k))),
		}
		p.SumZ = z(float64(p.Sum), th.SumMean, th.SumSigma)
		p.SpanZ = z(float64(p.Span), th.SpanMean, th.SpanSigma)
		p.OddZ = z(float64(p.Odd), th.OddMean, th.OddSigma)
		p.BigZ = z(float64(p.Big), th.BigMean, th.BigSigma)
		res.Points = append(res.Points, p)
	}
	if len(res.Points) == 0 {
		return nil, nil
	}
	n := len(res.Points)
	res.Current = res.Points[n-1]
	s := &res.Summary
	for _, p := range res.Points {
		s.SumAvg += float64(p.Sum)
		s.SpanAvg += float64(p.Span)
		s.OddAvg += float64(p.Odd)
		s.BigAvg += float64(p.Big)
		if abs(p.SumZ) > 1 || abs(p.SpanZ) > 1 || abs(p.OddZ) > 1 || abs(p.BigZ) > 1 {
			s.Beyond1++
		}
		if abs(p.SumZ) > 2 || abs(p.SpanZ) > 2 || abs(p.OddZ) > 2 || abs(p.BigZ) > 2 {
			s.Beyond2++
		}
	}
	s.SumAvg = round(s.SumAvg/float64(n), 2)
	s.SpanAvg = round(s.SpanAvg/float64(n), 2)
	s.OddAvg = round(s.OddAvg/float64(n), 2)
	s.BigAvg = round(s.BigAvg/float64(n), 2)
	root := math.Sqrt(float64(n))
	s.SumZ = z(s.SumAvg, th.SumMean, th.SumSigma/root)
	s.SpanZ = z(s.SpanAvg, th.SpanMean, th.SpanSigma/root)
	s.OddZ = z(s.OddAvg, th.OddMean, th.OddSigma/root)
	s.BigZ = z(s.BigAvg, th.BigMean, th.BigSigma/root)
	// 当前连续偏离：从最新一期向前，统计至少一项 |z|>1 的连续期数
	for i := n - 1; i >= 0; i-- {
		p := res.Points[i]
		m := max4(abs(p.SumZ), abs(p.SpanZ), abs(p.OddZ), abs(p.BigZ))
		if m <= 1 {
			break
		}
		s.Streak++
		if s.Streak == 1 {
			s.StreakZ = round(m, 3)
		}
	}
	return res, nil
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func max4(a, b, c, d float64) float64 {
	m := a
	for _, v := range []float64{b, c, d} {
		if v > m {
			m = v
		}
	}
	return m
}

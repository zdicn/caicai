package stats

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"caipiao/internal/model"
	"caipiao/internal/strategy"
)

// ParamLabRow 单个参数取值的精确理论对照结果。
// 注：单注中奖概率与每元期望奖金由官方规则固定，任何参数都无法改变；
// 参数只影响「多注之间的结构覆盖」，因此以精确期级中奖概率与每元覆盖效率度量。
type ParamLabRow struct {
	Label             string  `json:"label"`
	Param             string  `json:"param"`
	Value             string  `json:"value"`
	PickCount         int     `json:"pick_count"`
	Cost              int64   `json:"cost"`
	ExactRoundWinProb float64 `json:"exact_round_win_prob"`
	IndependentProb   float64 `json:"independent_prob"`
	StructureGain     float64 `json:"structure_gain"`
	DeltaPP           float64 `json:"delta_pp"`            // 相对默认配置的期级概率差（百分点）
	CoveragePerYuan   float64 `json:"coverage_per_yuan"`   // 每元期级覆盖概率（越花钱必然越低，仅作结构效率参考）
	ExpectedTickets   float64 `json:"expected_tickets"`    // 每期期望中奖注数（线性期望，与结构无关）
	ApproximateCount  int     `json:"approximate_count"`   // 使用蒙特卡洛近似的样本数
}

// ParamLabResult 策略参数敏感性实验的完整结果。
type ParamLabResult struct {
	LotteryCode    string            `json:"lottery_code"`
	LotteryName    string            `json:"lottery_name"`
	Cutoffs        []string          `json:"cutoffs"`
	Baseline       ParamLabRow       `json:"baseline"`
	PureRandom     ParamLabRow       `json:"pure_random"`
	ExpectedROI    float64           `json:"expected_roi"` // 官方理论回报率（含浮动奖参考值），所有参数恒定
	FixedROI       float64           `json:"fixed_roi"`
	Rows           []ParamLabRow     `json:"rows"`
	ParamSpanPP    map[string]float64 `json:"param_span_pp"` // 各参数扫参极差（百分点），区分结构杠杆与噪声
	MostSensitive  []string          `json:"most_sensitive"` // 极差 ≥0.1pp 的真实结构杠杆
	Conclusion     string            `json:"conclusion"`
	Note           string            `json:"note"`
}

type paramSweep struct {
	param  string
	label  string
	values []string
	apply  func(cfg *strategy.Config, v string)
}

// 仅扫描对组合结构有明确语义的参数；纯计算性能旋钮（候选池/尝试次数）不列入。
var paramSweeps = []paramSweep{
	{param: "strategy", label: "权重来源", values: []string{"theory", "hot", "cold", "omit", "random"},
		apply: func(c *strategy.Config, v string) { c.Strategy = v }},
	{param: "pick_count", label: "单式注数", values: []string{"2", "3", "5", "8", "10", "15"},
		apply: func(c *strategy.Config, v string) { c.PickCount = atoiSafe(v) }},
	{param: "distinct_extra", label: "副球位去重", values: []string{"false", "true"},
		apply: func(c *strategy.Config, v string) { c.DistinctExtra = v == "true" }},
	{param: "diverse_weight_main", label: "主球位分散权重", values: []string{"0", "1", "3", "6", "10"},
		apply: func(c *strategy.Config, v string) { c.DiverseWeightMain = atofSafe(v) }},
	{param: "diverse_weight_extra", label: "副球位分散权重", values: []string{"0", "1", "3", "6", "10"},
		apply: func(c *strategy.Config, v string) { c.DiverseWeightExtra = atofSafe(v) }},
	{param: "sum_sigma", label: "和值 σ 倍数", values: []string{"0.3", "0.6", "1", "2", "3"},
		apply: func(c *strategy.Config, v string) { c.SumSigma = atofSafe(v) }},
	{param: "span_quantile_lo", label: "跨度分位下界", values: []string{"0.01", "0.10", "0.25", "0.40"},
		apply: func(c *strategy.Config, v string) { c.SpanQuantileLo = atofSafe(v) }},
	{param: "hyper_sigma", label: "奇偶/大小 σ 倍数", values: []string{"0.3", "0.6", "1", "2", "3"},
		apply: func(c *strategy.Config, v string) { c.HyperSigma = atofSafe(v) }},
	{param: "weight_floor", label: "加权保底", values: []string{"0.01", "0.15", "0.5", "1"},
		apply: func(c *strategy.Config, v string) { c.WeightFloor = atofSafe(v) }},
}

func atoiSafe(s string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return v
}

func atofSafe(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

// ParamLab 在多个真实历史截止期上，对策略参数逐项扫参并计算精确理论期级覆盖。
// cutoffs 为真实开奖期号列表，每组参数在每个 cutoff 上用与生产同源的确定性算法生成组号，
// 再求精确理论概率并取平均，消除单期种子运气。
func ParamLab(code, name string, balls []model.BallSpec, cutoffs []string, base strategy.Config) (*ParamLabResult, error) {
	if len(balls) == 0 || len(cutoffs) == 0 {
		return nil, fmt.Errorf("球位规格或截止期为空")
	}
	base = base.Normalize()
	pay, err := PayoutOdds(code, name, balls)
	if err != nil {
		return nil, err
	}
	eval := func(cfg strategy.Config) ParamLabRow {
		cfg = cfg.Normalize()
		sumExact, sumIndep, sumGain := 0.0, 0.0, 0.0
		approx := 0
		for _, cutoff := range cutoffs {
			picks := GeneratePicksForCutoff(code, balls, cutoff, cfg)
			th, err := ExactTheoryOf(code, "", balls, picks, nil)
			if err != nil {
				continue
			}
			sumExact += th.ExactRoundWinProb
			sumIndep += th.IndependentRoundWinProb
			sumGain += th.StructureGain
			if th.Approximate {
				approx++
			}
		}
		n := float64(len(cutoffs))
		meanExact, meanIndep := sumExact/n, sumIndep/n
		cnt := cfg.PickCount
		pTicket := 0.0
		if cnt > 0 && meanIndep < 1 {
			pTicket = 1 - math.Pow(1-meanIndep, 1/float64(cnt))
		}
		cost := int64(cnt) * int64(TicketPrice)
		return ParamLabRow{
			PickCount:         cnt,
			Cost:              cost,
			ExactRoundWinProb: round6(meanExact),
			IndependentProb:   round6(meanIndep),
			StructureGain:     round6(sumGain / n),
			CoveragePerYuan:   round6(meanExact / float64(cost)),
			ExpectedTickets:   round6(float64(cnt) * pTicket),
			ApproximateCount:  approx,
		}
	}

	baseRow := eval(base)
	baseRow.Label, baseRow.Param, baseRow.Value = "当前配置", "base", "current"
	baseRow.DeltaPP = 0

	pureCfg := base
	pureCfg.Strategy = string(strategy.Random)
	pureCfg.DistinctExtra = false
	pureRow := eval(pureCfg)
	pureRow.Label, pureRow.Param, pureRow.Value = "纯随机基线", "base", "pure_random"
	pureRow.DeltaPP = (pureRow.ExactRoundWinProb - baseRow.ExactRoundWinProb) * 100

	rows := []ParamLabRow{}
	for _, sw := range paramSweeps {
		for _, v := range sw.values {
			cfg := base
			sw.apply(&cfg, v)
			r := eval(cfg)
			r.Label, r.Param, r.Value = sw.label, sw.param, v
			r.DeltaPP = (r.ExactRoundWinProb - baseRow.ExactRoundWinProb) * 100
			rows = append(rows, r)
		}
	}

	// 按最大影响幅度排序，列出最敏感的 5 个参数（控制注数不变时的结构杠杆）
	type spread struct {
		param string
		label string
		span  float64
		lo    float64
		hi    float64
	}
	byParam := map[string]*spread{}
	for _, r := range rows {
		if r.Param == "pick_count" {
			continue // 注数本身线性放大成本，不算结构敏感性
		}
		s := byParam[r.Param]
		if s == nil {
			s = &spread{param: r.Param, label: r.Label, lo: math.Inf(1), hi: math.Inf(-1)}
			byParam[r.Param] = s
		}
		if r.ExactRoundWinProb < s.lo {
			s.lo = r.ExactRoundWinProb
		}
		if r.ExactRoundWinProb > s.hi {
			s.hi = r.ExactRoundWinProb
		}
	}
	spreads := make([]spread, 0, len(byParam))
	spanMap := map[string]float64{}
	for param, s := range byParam {
		span := round6((s.hi - s.lo) * 100)
		spanMap[param] = span
		spreads = append(spreads, spread{param: param, label: s.label, span: span})
	}
	sort.Slice(spreads, func(i, j int) bool { return spreads[i].span > spreads[j].span })
	most := make([]string, 0, 5)
	for _, s := range spreads {
		if s.span < 0.1 || len(most) >= 5 {
			break
		}
		most = append(most, s.label)
	}
	conclusion := "可证结构杠杆：无（所有参数扫参极差 < 0.1pp）"
	if len(most) > 0 {
		conclusion = "可证结构杠杆：" + strings.Join(most, "、") +
			"；其余形态/加权参数扫参极差 < 0.1pp，只改变随机抽样路径，不改变中奖概率与回报率。"
	}

	return &ParamLabResult{
		LotteryCode:   code,
		LotteryName:   name,
		Cutoffs:       cutoffs,
		Baseline:      baseRow,
		PureRandom:    pureRow,
		ExpectedROI:   pay.ReferenceROI,
		FixedROI:      pay.FixedROI,
		Rows:          rows,
		ParamSpanPP:   spanMap,
		MostSensitive: most,
		Conclusion:    conclusion,
		Note: "所有参数只改变注间结构覆盖，不改变单注中奖概率与每元期望奖金（期望线性性）：" +
			"精确期级概率 = 均匀开奖下「本期至少中一注」的概率，独立对照 = 假设注间独立时的 1-(1-p)^n，两者之差即结构增益。" +
			"注数增加会提高期级覆盖但成本同步线性增加，每元覆盖效率不升反降；真正有结构价值的旋钮是副球位跨注去重。" +
			"结果基于精确组合理论而非历史拟合，不存在过拟合，也不能预测下一期。",
	}, nil
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

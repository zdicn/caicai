package stats

import (
	"fmt"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// TicketPrice 每注单式投注金额（元），来源为领域包固定规则
const TicketPrice = lottery.TicketPrice

// PrizeLevel 官方奖级与单注奖金。
// 固定奖金额为规则明确值；浮动奖 Amount 为显式标注的参考假设值，不是承诺奖金。
type PrizeLevel struct {
	Rank         int     `json:"rank"`
	Name         string  `json:"name"`
	Condition    string  `json:"condition"`
	Amount       float64 `json:"amount"`      // 固定奖精确值 / 浮动奖参考假设值（元）
	Floating     bool    `json:"floating"`    // 是否浮动奖
	Prob         float64 `json:"prob"`        // 单注命中该奖级的概率
	Contribution float64 `json:"contribution"` // 每 2 元投入的期望奖金贡献 = Prob × Amount / 2
}

// PayoutResult 单注成本、回报率与官方奖级奖金明细
type PayoutResult struct {
	LotteryCode             string       `json:"lottery_code"`
	LotteryName             string       `json:"lottery_name"`
	PricePerTicket          float64      `json:"price_per_ticket"`
	OfficialReturnRate      float64      `json:"official_return_rate"`       // 官方奖金计提比例（含调节基金）
	CurrentPrizeRate        float64      `json:"current_prize_rate"`         // 官方当期奖金比例
	FixedROI                float64      `json:"fixed_roi"`                  // 仅固定奖回报率（精确、无假设）
	ReferenceROI            float64      `json:"reference_roi"`              // 含浮动奖参考值的理论回报率
	ExpectedPayoutPerTicket float64      `json:"expected_payout_per_ticket"` // 每注期望奖金（元）
	AnyPrizeProb            float64      `json:"any_prize_prob"`             // 单注中奖概率
	FloatingAssumptions     string       `json:"floating_assumptions"`
	Note                    string       `json:"note"`
	Levels                  []PrizeLevel `json:"levels"`
}

// payoutTableOf 从领域包 prizeRuleTable 派生统计层奖级结构（避免外部依赖领域包类型）
func payoutTableOf(code string) (prizeTable, bool) {
	levels, official, current, assumptions, ok := lottery.PayoutTable(code)
	if !ok {
		return prizeTable{}, false
	}
	out := make([]PrizeLevel, len(levels))
	for i, lv := range levels {
		out[i] = PrizeLevel{
			Rank: lv.Rank, Name: lv.Name, Condition: lv.Condition,
			Amount: lv.Amount, Floating: lv.Floating,
		}
	}
	return prizeTable{
		Levels: out, OfficialReturnRate: official,
		CurrentPrizeRate: current, FloatingAssumptions: assumptions,
	}, true
}

type prizeTable struct {
	Levels              []PrizeLevel
	OfficialReturnRate  float64
	CurrentPrizeRate    float64
	FloatingAssumptions string
}

// singleRankProbs 精确枚举单注命中各奖级的概率。
// 选号型按各球位超几何分布联合枚举；七乐彩特别号与主号同池不放回，沿用边际独立近似
// 以保持与 exactAnyPrizeProb 同口径；位选型按各独立位命中数的二项分布枚举。
func singleRankProbs(code string, balls []model.BallSpec, positional bool, rule prizeFunc) map[int]float64 {
	out := map[int]float64{}
	if len(balls) == 0 {
		return out
	}
	if positional {
		n := len(balls)
		p := 1.0 / float64(balls[0].Max-balls[0].Min+1)
		for h := 0; h <= n; h++ {
			_, rank := rule(h, 0)
			if rank == 0 {
				continue
			}
			prob := float64(combInt(n, h)) * mathPow(p, float64(h)) * mathPow(1-p, float64(n-h))
			out[rank] += prob
		}
		return out
	}
	dims := make([]compoundDim, len(balls))
	for i, b := range balls {
		dims[i] = compoundDim{n: b.Max - b.Min + 1, k: b.Count, m: b.Count}
	}
	var dfs func(dim int, jointP float64, hits []int)
	dfs = func(dim int, jointP float64, hits []int) {
		if dim == len(dims) {
			var mh, eh int
			if positional {
				for _, h := range hits {
					mh += h
				}
			} else {
				mh = hits[0]
				for i := 1; i < len(hits); i++ {
					eh += hits[i]
				}
			}
			_, rank := rule(mh, eh)
			if rank > 0 {
				out[rank] += jointP
			}
			return
		}
		d := dims[dim]
		lo, hi := maxInt(0, d.k-(d.n-d.m)), minInt(d.k, d.m)
		for x := lo; x <= hi; x++ {
			p := float64(combInt(d.m, x)*combInt(d.n-d.m, d.k-x)) / float64(combInt(d.n, d.k))
			if p <= 0 {
				continue
			}
			hits[dim] = x
			dfs(dim+1, jointP*p, hits)
		}
	}
	dfs(0, 1.0, make([]int, len(dims)))
	return out
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func mathPow(base, exp float64) float64 {
	if exp == 0 {
		return 1
	}
	r := 1.0
	for i := 0; i < int(exp); i++ {
		r *= base
	}
	return r
}

// PayoutOdds 计算单注成本、各奖级概率与回报率（ROI = 期望奖金 ÷ 成本）。
// FixedROI 全部由官方固定奖精确得出；ReferenceROI 额外计入浮动奖参考假设。
func PayoutOdds(code, name string, balls []model.BallSpec) (*PayoutResult, error) {
	if len(balls) == 0 {
		return nil, errNoBalls
	}
	table, ok := payoutTableOf(code)
	if !ok {
		return nil, fmt.Errorf("彩种 %s 无奖金表", code)
	}
	positional := auditIsPositional(balls)
	rule, _ := prizeRuleOf(code, balls)
	probByRank := singleRankProbs(code, balls, positional, rule)

	res := &PayoutResult{
		LotteryCode:             code,
		LotteryName:             name,
		PricePerTicket:          TicketPrice,
		OfficialReturnRate:      table.OfficialReturnRate,
		CurrentPrizeRate:        table.CurrentPrizeRate,
		FloatingAssumptions:     table.FloatingAssumptions,
		Levels:                  make([]PrizeLevel, 0, len(table.Levels)),
	}
	for _, lv := range table.Levels {
		p := probByRank[lv.Rank]
		lv.Prob = round(p, 9)
		lv.Contribution = round(p*lv.Amount/TicketPrice, 6)
		if !lv.Floating {
			res.FixedROI += lv.Contribution
		}
		res.ReferenceROI += lv.Contribution
		res.ExpectedPayoutPerTicket += p * lv.Amount
		res.AnyPrizeProb += p
		res.Levels = append(res.Levels, lv)
	}
	res.FixedROI = round(res.FixedROI, 6)
	res.ReferenceROI = round(res.ReferenceROI, 6)
	res.ExpectedPayoutPerTicket = round(res.ExpectedPayoutPerTicket, 4)
	res.AnyPrizeProb = round(res.AnyPrizeProb, 8)
	res.Note = "回报率（ROI）＝期望奖金 ÷ 投入成本；每注 2 元，故各方案的每元期望奖金与每元回报率恒定，" +
		"与单式/复式/分散选号无关（期望线性性）。复式只按注数等比放大成本、期望奖金与中奖方差，不会提高回报率。" +
		"固定奖回报率为精确值；含浮动奖回报率依赖上方标注的参考单注奖金，实际浮动奖由当期奖池与中奖注数决定，且中奖超 1 万元需缴纳个人偶然所得税。"

	return res, nil
}

// payoutOfRank 返回指定奖级的单注奖金及是否浮动奖（委托领域包）
func payoutOfRank(code string, rank int) (float64, bool) {
	return lottery.PayoutOfRank(code, rank)
}

// breakevenText 给出「本期中 1 注即回本」的最低奖级门槛（委托领域包）
func breakevenText(code string, cost int64) string {
	return lottery.BreakevenText(code, cost)
}

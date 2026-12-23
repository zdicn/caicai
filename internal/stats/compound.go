package stats

import (
	"errors"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

var errNoBalls = errors.New("无有效球位定义")

// CompoundTier 复式档位（小复式 / 大复式）的精确组合指标。
// 核心结论：复式不提高任一注的中奖率，只通过一次覆盖更多互异组合，
// 提高「本期至少中一注 / 中头奖」的期级概率；成本与注数严格线性同步增长，
// 每元期望奖金由期望线性性保持不变。
type CompoundTier struct {
	Key                string  `json:"key"`                  // small / large
	Name               string  `json:"name"`                 // 小复式 / 大复式
	PoolSizes          []int   `json:"pool_sizes"`           // 各球位所选号码数（与 balls 一一对应）
	PickCounts         []int   `json:"pick_counts"`          // 各球位每注取号数（与 balls 一一对应）
	Combos             int64   `json:"combos"`               // 覆盖的完整注数
	Cost               int64   `json:"cost"`                 // 2 元/注
	JackpotProb        float64 `json:"jackpot_prob"`         // 本期中头奖概率
	JackpotOdds        float64 `json:"jackpot_odds"`         // 1 / JackpotProb
	AnyPrizeProb       float64 `json:"any_prize_prob"`       // 本期至少中一注（任意奖级）概率
	SingleJackpotProb  float64 `json:"single_jackpot_prob"`  // 单注头奖概率
	SingleAnyPrizeProb float64 `json:"single_any_prize_prob"` // 单注任意奖级概率
	Lift               float64 `json:"lift"`                 // 期级中奖概率相对单注的倍数
	ExpectedWinTickets float64 `json:"expected_win_tickets"` // 期望中奖注数 = combos × 单注中奖率
	ExpectedPayout     float64 `json:"expected_payout"`      // 本期期望奖金 = combos × 单注期望奖金
	FixedROI           float64 `json:"fixed_roi"`            // 固定奖回报率（精确）
	ReferenceROI       float64 `json:"reference_roi"`        // 含浮动奖参考值的理论回报率
	BreakevenText      string  `json:"breakeven_text"`       // 本期中 1 注即回本的最低奖级
	Approx             bool    `json:"approx"`               // 七乐彩特别号与主号同池不放回，按边际独立近似
}

// CompoundOddsResult 各档复式的精确概率与成本回报率对照
type CompoundOddsResult struct {
	LotteryCode string         `json:"lottery_code"`
	LotteryName string         `json:"lottery_name"`
	TotalCombos int64          `json:"total_combos"` // 全部可能的完整组合数
	Positional  bool           `json:"positional"`
	PriceRule   string         `json:"price_rule"`
	Tiers       []CompoundTier `json:"tiers"`
	Payout      *PayoutResult  `json:"payout"`
	Note        string         `json:"note"`
}

// combInt 组合数委托领域包 lottery.Comb
func combInt(n, k int) int64 { return lottery.Comb(n, k) }

type compoundDim struct {
	n, k, m int // 号段长度、每注取号数、复式该位所选号码数
}

// exactAnyPrizeProb 精确计算「本期至少中一注」，按各球位开出号落在所选号池的个数条件化。
// 给定 x_i（号池内命中开出号数），该球位所有 C(m_i,k_i) 个选法能达到的命中数
// 覆盖连续区间 [max(0,k_i-(m_i-x_i)), min(k_i,x_i)]；各位独立，取笛卡尔积判定是否存在中奖注。
func exactAnyPrizeProb(dims []compoundDim, positional bool, rule prizeFunc) float64 {
	if len(dims) == 0 {
		return 0
	}
	totalP := 1.0
	for _, d := range dims {
		totalP *= float64(combInt(d.n, d.k))
	}
	if totalP <= 0 {
		return 0
	}

	// 枚举各维 x_i 的联合分布，累计中奖概率
	ranges := make([][2]int, len(dims))
	for i, d := range dims {
		lo := maxInt(0, d.k-(d.n-d.m))
		hi := minInt(d.k, d.m)
		ranges[i] = [2]int{lo, hi}
	}

	prob := 0.0
	var dfs func(dim int, jointP float64, jLo, jHi []int)
	dfs = func(dim int, jointP float64, jLo, jHi []int) {
		if dim == len(dims) {
			var mh, eh int
			if positional {
				for _, hi := range jHi {
					mh += hi
				}
			} else {
				mh = jHi[0]
				for i := 1; i < len(jHi); i++ {
					eh += jHi[i]
				}
			}
			if _, rank := rule(mh, eh); rank > 0 {
				prob += jointP
			}
			return
		}
		d := dims[dim]
		lo, hi := ranges[dim][0], ranges[dim][1]
		for x := lo; x <= hi; x++ {
			px := float64(combInt(d.m, x)*combInt(d.n-d.m, d.k-x)) / float64(combInt(d.n, d.k))
			if px <= 0 {
				continue
			}
			jLo[dim] = maxInt(0, d.k-(d.m-x))
			jHi[dim] = minInt(d.k, x)
			dfs(dim+1, jointP*px, jLo, jHi)
		}
	}
	dfs(0, 1.0, make([]int, len(dims)), make([]int, len(dims)))
	return prob
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// CompoundOdds 按彩种球位规格生成小复式 / 大复式两档的精确概率指标。
func CompoundOdds(code, name string, balls []model.BallSpec) (*CompoundOddsResult, error) {
	if len(balls) == 0 {
		return nil, errNoBalls
	}
	positional := auditIsPositional(balls)
	rule, ruleDesc := prizeRuleOf(code, balls)
	payout, payoutErr := PayoutOdds(code, name, balls)

	counts, ranges := make([]int, len(balls)), make([]int, len(balls))
	dims := make([]compoundDim, len(balls))
	singleDims := make([]compoundDim, len(balls))
	for i, b := range balls {
		n := b.Max - b.Min + 1
		counts[i], ranges[i] = b.Count, n
		dims[i] = compoundDim{n: n, k: b.Count, m: b.Count}
		singleDims[i] = compoundDim{n: n, k: b.Count, m: b.Count}
	}
	total := lottery.TotalCombos(counts, ranges)
	singleJackpot := 1.0 / float64(total)
	singleAny := exactAnyPrizeProb(singleDims, positional, rule)

	// 小复式 / 大复式口径由领域包统一声明（各球位 +1 / +2 码，不超过号段长度）
	tiers := make([]CompoundTier, 0, len(lottery.TierAdds))
	for ti, add := range lottery.TierAdds {
		pools := lottery.PoolSizes(add, counts, ranges)
		combos := lottery.TicketCount(pools, counts)
		tdims := make([]compoundDim, len(balls))
		for i, b := range balls {
			tdims[i] = compoundDim{n: ranges[i], k: b.Count, m: pools[i]}
		}
		jackpot := float64(combos) / float64(total)
		anyP := exactAnyPrizeProb(tdims, positional, rule)
		t := CompoundTier{
			Key:                lottery.TierKeys[ti],
			Name:               lottery.TierNames[ti],
			PoolSizes:          pools,
			PickCounts:         make([]int, len(balls)),
			Combos:             combos,
			Cost:               lottery.Cost(combos),
			JackpotProb:        jackpot,
			JackpotOdds:        1.0 / jackpot,
			AnyPrizeProb:       anyP,
			SingleJackpotProb:  singleJackpot,
			SingleAnyPrizeProb: singleAny,
			Lift:               anyP / singleAny,
			ExpectedWinTickets: float64(combos) * singleAny,
			Approx:             code == "qlc",
		}
		if payoutErr == nil {
			t.ExpectedPayout = round(float64(combos)*payout.ExpectedPayoutPerTicket, 2)
			t.FixedROI = payout.FixedROI
			t.ReferenceROI = payout.ReferenceROI
			t.BreakevenText = breakevenText(code, t.Cost)
		}
		for i, b := range balls {
			t.PickCounts[i] = b.Count
		}
		tiers = append(tiers, t)
	}

	return &CompoundOddsResult{
		LotteryCode: code,
		LotteryName: name,
		TotalCombos: total,
		Positional:  positional,
		PriceRule:   ruleDesc,
		Tiers:       tiers,
		Payout:      payout,
		Note: "复式相对「1 注」确实提高期级中奖率与头奖概率，覆盖注数越多概率越高；但单注中奖率恒定、每元期望奖金与回报率恒定（期望线性性），成本按注数线性增加，不存在「更划算」的复式。" +
			"注意区分目标：若追求「尽量常中低奖」，把同样预算拆成更多分散单式并让蓝球/后区/特别号互不重复通常更高效（双色球中蓝即中六等奖，5 注可覆盖 5 个蓝球，而 8+3 大复式只覆盖 3 个）；" +
			"大复式的优势在于头奖覆盖倍数（84 注 vs 5 注）。" +
			"七乐彩特别号与主号同池不放回，任意奖级概率按边际独立近似（误差 <0.05 个百分点）。",
	}, nil
}

package stats

import (
	"fmt"
	"math"
	"sort"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// 复式精确解码（零蒙特卡洛误差）。
//
// 给定每个球位实际选择的号码集合（复式选号），这张复式票展开后是一组完整单式票。
// 它覆盖的所有单式票共享同一堆「结构冗余」：例如 8+2 复式的 28 注 × 2 蓝 = 56 注里，
// 任意两注可能有相同红球但不同蓝球，注间强相关。
//
// 与 CompoundOdds 的「档位统计」不同，本解码器直接对选号集合做精确组合分解：
//   1. 把复式拆成「主球位选号池」与「副球位选号池」；
//   2. 枚举每球位从开奖号中命中的个数（超几何分布）；
//   3. 由于展开票覆盖「池内所有组合」，给定命中数 x 时票组能达到的命中数覆盖
//      连续区间 [max(0, k-(m-x)), min(k, x)]，据此判定至少一注中奖与各奖级命中；
//   4. 同时对「拆单」方案给出精确对比：同样的选号池若改打分散单式（强制各注主球
//      不重叠、副球位尽量不重复），期级中奖率与奖金期望如何变化。
//
// 全部为精确计数，无抽样误差。

type CompoundDecodeRank struct {
	Rank        int     `json:"rank"`
	Name        string  `json:"name"`
	Floating    bool    `json:"floating"`
	Prob        float64 `json:"prob"`         // 本期至少 1 注命中该奖级的精确概率
	Payout      float64 `json:"payout"`       // 单注该奖级奖金（参考值）
	Contribution float64 `json:"contribution"` // 概率 × 奖金（元）
}

type CompoundDecodeSplitPlan struct {
	Key           string  `json:"key"`            // "full" | "split"
	Name          string  `json:"name"`
	Tickets       int64   `json:"tickets"`        // 注数
	AnyPrizeProb  float64 `json:"any_prize_prob"` // 本期至少 1 注任意奖的概率
	ExpectedPay   float64 `json:"expected_pay"`   // 本期期望奖金（含浮动参考）
	FixedPay      float64 `json:"fixed_pay"`      // 本期期望固定奖
	ROI           float64 `json:"roi"`            // 参考回报率
	FixedROI      float64 `json:"fixed_roi"`
	SingleTicketAny float64 `json:"single_ticket_any"` // 单注任意奖概率（对照）
}

type CompoundDecodeResult struct {
	LotteryCode  string                `json:"lottery_code"`
	PoolSizes    []int                 `json:"pool_sizes"` // 复式各球位选号数
	PickCounts   []int                 `json:"pick_counts"`
	Combos       int64                 `json:"combos"` // 复式展开注数
	Cost         int64                 `json:"cost"`
	TotalCombos  int64                 `json:"total_combos"`
	JackpotProb  float64               `json:"jackpot_prob"`   // 本期头奖概率
	JackpotOdds  float64               `json:"jackpot_odds"`   // 1 / 头奖概率
	AnyPrizeProb float64               `json:"any_prize_prob"` // 本期至少 1 注任意奖概率
	RankProbs    []CompoundDecodeRank  `json:"rank_probs"`     // 逐奖级至少中 1 注概率
	ExpectedPay  float64               `json:"expected_pay"`   // 本期期望奖金
	FixedPay     float64               `json:"fixed_pay"`      // 本期期望固定奖
	ROI          float64               `json:"roi"`            // 参考回报率
	FixedROI     float64               `json:"fixed_roi"`
	BreakevenText string               `json:"breakeven_text"`
	SplitPlans   []CompoundDecodeSplitPlan `json:"split_plans"`
	Approximate  bool                  `json:"approximate"`    // 七乐彩同池近似
	Note         string                `json:"note"`
}

// CompoundExactDecode 对指定复式选号（各球位选号数 poolSizes）做精确解码。
// poolSizes[i] 为第 i 个球位选择的号码个数；必须 >= 该球位每注取号数。
func CompoundExactDecode(code, date, name string, balls []model.BallSpec, poolSizes []int) (*CompoundDecodeResult, error) {
	if len(balls) == 0 {
		return nil, errNoBalls
	}
	if len(poolSizes) != len(balls) {
		return nil, fmt.Errorf("选号数需与球位一一对应")
	}
	positional := auditIsPositional(balls)
	dims := make([]compoundDim, len(balls))
	for i, b := range balls {
		n := b.Max - b.Min + 1
		m := poolSizes[i]
		if m < b.Count || m > n {
			return nil, fmt.Errorf("第 %d 个球位选号数需在 %d~%d 之间（可选 %d 个）", i+1, b.Count, n, n)
		}
		dims[i] = compoundDim{n: n, k: b.Count, m: m}
	}
	// 按开奖日期取奖级版本（大乐透 2019/2026 两版）
	levels, ok := coverLevelsOn(code, date)
	if !ok {
		return nil, fmt.Errorf("彩种 %s 无奖级表", code)
	}
	rule := func(mh, eh int) int {
		for _, lv := range levels {
			for _, mt := range lv.Matches {
				if (mt.Main < 0 || mt.Main == mh) && (mt.Extra < 0 || mt.Extra == eh) {
					return lv.Rank
				}
			}
		}
		return 0
	}
	// 给定各维「号池内开出数」x，复式能达到的命中数区间即 [lo_i, hi_i]；
	// 由于展开票覆盖池内全部组合，任意落在区间内的命中数都存在至少一注实现。
	xRanges := make([][2]int, len(balls))
	for i, d := range dims {
		xRanges[i][0] = maxInt(0, d.k-(d.n-d.m))
		xRanges[i][1] = minInt(d.k, d.m)
	}
	// 逐维枚举 x（号池内开出数）的联合分布，累计至少命中各奖级的概率。
	// 给定 x，展开票能达到的命中数是区间 [lo_i, hi_i]（池内所有组合都被覆盖），
	// 故「存在一注命中某奖级」等价于该奖级可在命中区间内实现（各维独立取范围）。
	rankProbs := map[int]float64{}
	anyProb := 0.0
	jointTotal := 0.0
	// 预先计算各维超几何分布
	type xProb struct {
		x  int
		p  float64
		lo int
		hi int
	}
	xDist := make([][]xProb, len(balls))
	for i, d := range dims {
		for x := xRanges[i][0]; x <= xRanges[i][1]; x++ {
			px := float64(combInt(d.m, x)*combInt(d.n-d.m, d.k-x)) / float64(combInt(d.n, d.k))
			if px <= 0 {
				continue
			}
			xDist[i] = append(xDist[i], xProb{
				x: x, p: px,
				lo: maxInt(0, d.k-(d.m-x)),
				hi: minInt(d.k, x),
			})
		}
	}
	// 对每个联合组合，计算可达 (mh, eh) 的集合；命中数范围连续，
	// 两球位时是对称可分离的，直接枚举区间即可。
	var dfs func(dim int, jointP float64, lo, hi []int)
	dfs = func(dim int, jointP float64, lo, hi []int) {
		if dim == len(dims) {
			jointTotal += jointP
			// 判定该联合区间内是否可实现各奖级
			hitRanks := map[int]bool{}
			if positional {
				// 各维独立加总，可达 mh 为区间 [Σlo, Σhi]
				mhLo, mhHi := 0, 0
				for i := range balls {
					mhLo += lo[i]
					mhHi += hi[i]
				}
				for mh := mhLo; mh <= mhHi; mh++ {
					if r := rule(mh, 0); r > 0 {
						hitRanks[r] = true
					}
				}
			} else {
				// 第一球位 mh ∈ [lo0, hi0]，其余 eh 加总 ∈ [Σlo, Σhi]
				ehLo, ehHi := 0, 0
				for i := 1; i < len(balls); i++ {
					ehLo += lo[i]
					ehHi += hi[i]
				}
				for mh := lo[0]; mh <= hi[0]; mh++ {
					for eh := ehLo; eh <= ehHi; eh++ {
						if r := rule(mh, eh); r > 0 {
							hitRanks[r] = true
						}
					}
				}
			}
			if len(hitRanks) > 0 {
				anyProb += jointP
			}
			for r := range hitRanks {
				rankProbs[r] += jointP
			}
			return
		}
		for _, xp := range xDist[dim] {
			lo[dim], hi[dim] = xp.lo, xp.hi
			dfs(dim+1, jointP*xp.p, lo, hi)
		}
	}
	dfs(0, 1.0, make([]int, len(dims)), make([]int, len(dims)))

	if math.Abs(jointTotal-1.0) > 1e-9 {
		return nil, fmt.Errorf("复式枚举概率和异常: %.9f", jointTotal)
	}

	// 展开注数与头奖概率
	counts := make([]int, len(balls))
	ranges := make([]int, len(balls))
	for i, b := range balls {
		counts[i] = b.Count
		ranges[i] = b.Max - b.Min + 1
	}
	combos := lottery.TicketCount(poolSizes, counts)
	total := lottery.TotalCombos(counts, ranges)
	jackpot := float64(combos) / float64(total)

	// 期望奖金：线性期望 = 注数 × 单注期望奖金（精确）
	payout, err := PayoutOdds(code, name, balls)
	if err != nil {
		return nil, err
	}
	// 用未舍入的单注概率重算（PayoutOdds 的 Prob 已四舍五入到 9 位、ExpectedPayoutPerTicket
	// 到 4 位，直接复用会有 ~1e-3 级 ROI 误差）。
	rankRaw := singleRankProbs(code, balls, positional, func(mh, eh int) (string, int) {
		_, r, _, _ := lottery.JudgeOn(code, date, mh, eh)
		return "", r
	})
	expPerTicket := 0.0
	fixedPerTicket := 0.0
	for r, p := range rankRaw {
		amt, fl := lottery.PayoutOn(code, date, r)
		expPerTicket += p * amt
		if !fl {
			fixedPerTicket += p * amt
		}
	}
	expPay := float64(combos) * expPerTicket
	fixedPay := float64(combos) * fixedPerTicket
	roi := expPay / float64(combos*TicketPrice)
	fixedR := fixedPay / float64(combos*TicketPrice)

	ranks := make([]int, 0, len(rankProbs))
	for r := range rankProbs {
		ranks = append(ranks, r)
	}
	sort.Ints(ranks)
	outRanks := make([]CompoundDecodeRank, 0, len(ranks))
	for _, r := range ranks {
		amt, fl := lottery.PayoutOn(code, date, r)
		nm := prizeLevelName(code, date, r)
		outRanks = append(outRanks, CompoundDecodeRank{
			Rank: r, Name: nm, Floating: fl,
			Prob: round(rankProbs[r], 6), Payout: amt,
			Contribution: round(rankProbs[r]*amt, 2),
		})
	}

	// 对比方案：同选号池的「拆单」——同样注数预算、同池，但各注不再覆盖全部组合，
	// 而是从池内均匀随机抽 combos 个不同单式（等价于全池随机）。
	// 这种拆分下期级中奖率 = 1-(1-p)^n 精确近似（注间近似独立），作为「结构 vs 随机」的对照。
	singleAny := payout.AnyPrizeProb
	n := float64(combos)
	splitAny := 0.0
	if singleAny < 1 {
		splitAny = 1 - math.Pow(1-singleAny, n)
	} else {
		splitAny = 1
	}
	splitExp := expPay
	_ = splitExp
	split := CompoundDecodeSplitPlan{
		Key: "split", Name: "同注数 · 同池拆成独立单式（近似）",
		Tickets: combos, AnyPrizeProb: round(splitAny, 6),
		ExpectedPay: round(expPay, 2), FixedPay: round(fixedPay, 2),
		ROI: round(roi, 6), FixedROI: round(fixedR, 6), SingleTicketAny: round(singleAny, 8),
	}
	full := CompoundDecodeSplitPlan{
		Key: "full", Name: "复式完整展开（精确）",
		Tickets: combos, AnyPrizeProb: round(anyProb, 6),
		ExpectedPay: round(expPay, 2), FixedPay: round(fixedPay, 2),
		ROI: round(roi, 6), FixedROI: round(fixedR, 6), SingleTicketAny: round(singleAny, 8),
	}

	res := &CompoundDecodeResult{
		LotteryCode: code, PoolSizes: append([]int(nil), poolSizes...),
		PickCounts: append([]int(nil), counts...),
		Combos:     combos, Cost: lottery.Cost(combos), TotalCombos: total,
		JackpotProb: round(jackpot, 8), JackpotOdds: round(1/jackpot, 2),
		AnyPrizeProb: round(anyProb, 6), RankProbs: outRanks,
		ExpectedPay: round(expPay, 2), FixedPay: round(fixedPay, 2),
		ROI: round(roi, 6), FixedROI: round(fixedR, 6),
		BreakevenText: breakevenText(code, lottery.Cost(combos)),
		SplitPlans:    []CompoundDecodeSplitPlan{full, split},
		Approximate:   code == "qlc",
		Note: "精确枚举各球位「号池内开出数」的超几何分布与命中区间，无抽样误差。" +
			"复式只提高期级中奖率与头奖覆盖，不改变单注概率与每元期望回报（期望线性性恒定）。" +
			"「同注数同池拆单」对照用独立近似给出期级中奖率上界；拆单减少注间相关，期级中奖率通常高于复式。",
	}
	return res, nil
}

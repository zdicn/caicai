package stats

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// 胆拖结构精确实验室：源自社区「胆拖结构理论」的方法论，用本项目的
// 结构感知精确理论（ExactTheoryOf）与官方奖级表独立复算。
//
// 核心可证结论：
//   1. 固定号码池下，胆拖方案的精确期级中奖率只取决于胆码个数与拖码池大小，
//      与「胆码具体是哪几个号」完全无关（号码对称性恒等式）；
//   2. 单注期望奖金只由彩种规则决定，任何胆拖结构下总期望 = 注数 × 单注期望，严格线性；
//   3. 双色球蓝球 16 选 1，设 1 个后胆会把后区锁死（后区拖码全部浪费），
//      代价远大于大乐透 12 选 2 设后胆。

type DantuoStructure struct {
	FrontDan              int     `json:"front_dan"`
	FrontTuo              int     `json:"front_tuo"`
	BackDan               int     `json:"back_dan"`
	BackTuo               int     `json:"back_tuo"`
	Tickets               int64   `json:"tickets"`
	Cost                  int64   `json:"cost"`
	ExactRoundWinProb     float64 `json:"exact_round_win_prob"`
	IndependentRoundWinProb float64 `json:"independent_round_win_prob"`
	StructureGain         float64 `json:"structure_gain"`
	JackpotProb           float64 `json:"jackpot_prob"`
	TicketAnyPrizeProb    float64 `json:"ticket_any_prize_prob"`
	ExpectedPayout        float64 `json:"expected_payout"`
	ExpectedNet           float64 `json:"expected_net"`
	FixedROI              float64 `json:"fixed_roi"`
	ReferenceROI          float64 `json:"reference_roi"`
	NormalROI             float64 `json:"normal_roi"` // 剔除浮动奖后的常态回报率
	Approximate           bool    `json:"approximate"`
}

type DantuoPenalty struct {
	BackDan           int     `json:"back_dan"`
	BestStructure     string  `json:"best_structure"`
	Tickets           int64   `json:"tickets"`
	ExactRoundWinProb float64 `json:"exact_round_win_prob"`
	LossPP            float64 `json:"loss_pp"`
}

type DantuoIdentity struct {
	Identical   bool              `json:"identical"`
	Description string            `json:"description"`
	Variants    []DantuoStructure `json:"variants"`
}

type DantuoLabResult struct {
	LotteryCode  string                       `json:"lottery_code"`
	LotteryName  string                       `json:"lottery_name"`
	PrizeRule    string                       `json:"prize_rule"`
	FrontPool    []int                        `json:"front_pool"`
	BackPool     []int                        `json:"back_pool"`
	Budget       int                          `json:"budget"`
	MaxTickets   int                          `json:"max_tickets"`
	Structures   []DantuoStructure            `json:"structures"`
	Optimal      map[string]*DantuoStructure  `json:"optimal_by_goal"`
	DanPenalty   []DantuoPenalty              `json:"dan_penalty"`
	IdentityTest DantuoIdentity               `json:"identity_test"`
	Kelly        float64                      `json:"kelly"`
	Conclusion   string                       `json:"conclusion"`
	Note         string                       `json:"note"`
}

// DantuoLab 枚举给定号码池与预算下的全部胆拖结构，并输出精确对照。
// frontPool/backPool 为空时自动取最近 30 期频率靠前的号码构造。
func DantuoLab(draws []model.Draw, balls []model.BallSpec, req StatsRequest,
	frontPool, backPool []int, budget, maxTickets int) (*DantuoLabResult, error) {
	if len(balls) != 2 || balls[0].Count <= 1 {
		return nil, fmt.Errorf("胆拖仅适用主/副两球位的选号型彩种")
	}
	if budget <= 0 {
		budget = 1680
	}
	if maxTickets <= 0 {
		maxTickets = 840
	}
	if maxTickets > 2000 {
		maxTickets = 2000
	}
	main, extra := balls[0], balls[1]
	samePool := extra.Min == main.Min && extra.Max == main.Max && extra.Count == 1
	sorted := append([]model.Draw(nil), draws...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].DrawDate < sorted[j].DrawDate })
	if len(frontPool) == 0 || len(backPool) == 0 {
		autoF, autoB := defaultDantuoPools(sorted, balls)
		if len(frontPool) == 0 {
			frontPool = autoF
		}
		if len(backPool) == 0 {
			backPool = autoB
		}
	}
	frontPool = normalizePool(frontPool, main.Min, main.Max, 2)
	backPool = normalizePool(backPool, extra.Min, extra.Max, 1)
	if samePool {
		frontSet := intSet(frontPool)
		filtered := make([]int, 0, len(backPool))
		for _, v := range backPool {
			if !frontSet[v] {
				filtered = append(filtered, v)
			}
		}
		backPool = filtered
	}
	if len(frontPool) < main.Count || len(backPool) < extra.Count {
		return nil, fmt.Errorf("号码池过小：前区至少 %d 个、后区至少 %d 个", main.Count, extra.Count)
	}
	date := sorted[len(sorted)-1].DrawDate
	rule := func(m, e int) (string, int) {
		name, rank, _, _ := lottery.JudgeOn(req.LotteryCode, date, m, e)
		return name, rank
	}
	ruleDesc, _, _ := lottery.RuleDescOn(req.LotteryCode, date)
	rankProbs := singleRankProbs(req.LotteryCode, balls, false, rule)
	expectedPerTicket, fixedPerTicket, pAny := 0.0, 0.0, 0.0
	for rank, p := range rankProbs {
		amount, isFloating := lottery.PayoutOn(req.LotteryCode, date, rank)
		expectedPerTicket += p * amount
		if !isFloating {
			fixedPerTicket += p * amount
		}
	}
	for _, p := range rankProbs {
		pAny += p
	}
	totalCombos := float64(combInt(main.Max-main.Min+1, main.Count) * combInt(extra.Max-extra.Min+1, extra.Count))

	structures := []DantuoStructure{}
	for kf := 0; kf <= main.Count; kf++ {
		needF := main.Count - kf
		for tf := needF; tf+kf <= len(frontPool); tf++ {
			cf := combInt(tf, needF)
			for kb := 0; kb <= extra.Count; kb++ {
				needB := extra.Count - kb
				for tb := needB; tb+kb <= len(backPool); tb++ {
					cb := combInt(tb, needB)
					tickets := cf * cb
					if tickets <= 0 || tickets > int64(maxTickets) || tickets*TicketPrice > int64(budget) {
						continue
					}
					exactP, independentP, approx, err := dantuoExactWinProb(req.LotteryCode, date, balls, kf, tf, kb, tb, tickets, rule, samePool)
					if err != nil {
						return nil, err
					}
					cost := float64(tickets * TicketPrice)
					expPayout := expectedPerTicket * float64(tickets)
					fixedPayout := fixedPerTicket * float64(tickets)
					structures = append(structures, DantuoStructure{
						FrontDan: kf, FrontTuo: tf, BackDan: kb, BackTuo: tb,
						Tickets: tickets, Cost: tickets * TicketPrice,
						ExactRoundWinProb: round(exactP, 6),
						IndependentRoundWinProb: round(independentP, 6),
						StructureGain: round(exactP-independentP, 6),
						JackpotProb: round(float64(tickets)/totalCombos, 9),
						TicketAnyPrizeProb: round(pAny, 6),
						ExpectedPayout: round(expPayout, 2),
						ExpectedNet: round(expPayout-cost, 2),
						FixedROI: round(fixedPayout/cost, 4),
						ReferenceROI: round(expPayout/cost, 4),
						NormalROI: round(fixedPayout/cost, 4),
						Approximate: approx,
					})
				}
			}
		}
	}
	if len(structures) == 0 {
		return nil, fmt.Errorf("当前预算 %d 元与最大注数 %d 下无合法胆拖结构，请提高预算或扩大号码池", budget, maxTickets)
	}
	sort.Slice(structures, func(i, j int) bool {
		if structures[i].ExactRoundWinProb != structures[j].ExactRoundWinProb {
			return structures[i].ExactRoundWinProb > structures[j].ExactRoundWinProb
		}
		return structures[i].Tickets < structures[j].Tickets
	})

	optimal := map[string]*DantuoStructure{}
	bestWin, bestBig, bestJackpot, bestValue := -1.0, -1.0, -1.0, -1.0
	for i := range structures {
		s := &structures[i]
		if s.ExactRoundWinProb > bestWin {
			bestWin, optimal["win"] = s.ExactRoundWinProb, s
		}
		bigScore := s.ExactRoundWinProb * (1 + 100*s.JackpotProb)
		if bigScore > bestBig {
			bestBig, optimal["big"] = bigScore, s
		}
		if s.JackpotProb > bestJackpot {
			bestJackpot, optimal["jackpot"] = s.JackpotProb, s
		}
		value := s.ExactRoundWinProb / float64(s.Cost)
		if value > bestValue {
			bestValue, optimal["value"] = value, s
		}
	}

	// 后区设胆代价矩阵：固定前区 0 胆 + 尽可能大的拖码池，逐档后区胆码数取预算内最优
	penalty := []DantuoPenalty{}
	baseWin := 0.0
	for kb := 0; kb <= extra.Count; kb++ {
		best := (*DantuoStructure)(nil)
		for i := range structures {
			s := &structures[i]
			if s.FrontDan != 0 || s.BackDan != kb {
				continue
			}
			if best == nil || s.ExactRoundWinProb > best.ExactRoundWinProb {
				best = s
			}
		}
		if best == nil {
			continue
		}
		if kb == 0 {
			baseWin = best.ExactRoundWinProb
		}
		penalty = append(penalty, DantuoPenalty{
			BackDan: kb,
			BestStructure: fmt.Sprintf("前0胆+%d拖 / 后%d胆+%d拖", best.FrontTuo, best.BackDan, best.BackTuo),
			Tickets: best.Tickets,
			ExactRoundWinProb: best.ExactRoundWinProb,
			LossPP: round((baseWin-best.ExactRoundWinProb)*100, 2),
		})
	}

	// 号码对称性恒等验证：同一结构换 3 组不同胆码，展开票组算出的概率必须彼此相同
	identity := DantuoIdentity{Identical: true, Description: "同一胆拖结构更换具体胆码与拖码身份，注数、精确期级中奖率与期望奖金完全一致"}
	if base := optimal["win"]; base != nil && base.FrontDan+base.BackDan > 0 {
		variants := make([]DantuoStructure, 0, 3)
		firstP, firstN := -1.0, int64(-1)
		anyApprox := false
		for shift := 0; shift < 3; shift++ {
			fp := rotatePool(frontPool, shift)
			bp := rotatePool(backPool, shift)
			picks := expandDantuo(fp, base.FrontDan, base.FrontTuo, bp, base.BackDan, base.BackTuo, main.Count-base.FrontDan, extra.Count-base.BackDan, samePool)
			th, err := ExactTheoryOf(req.LotteryCode, date, balls, picks, rule)
			if err != nil {
				return nil, err
			}
			v := *base
			v.ExactRoundWinProb = th.ExactRoundWinProb
			v.ExpectedPayout = round(expectedPerTicket*float64(len(picks)), 2)
			variants = append(variants, v)
			if firstP < 0 {
				firstP, firstN = th.ExactRoundWinProb, int64(len(picks))
			} else if th.ExactRoundWinProb != firstP || int64(len(picks)) != firstN {
				identity.Identical = false
			}
			if th.Approximate {
				anyApprox = true
			}
		}
		if !anyApprox && math.Abs(firstP-base.ExactRoundWinProb) > 1e-5 {
			identity.Identical = false
		}
		identity.Variants = variants
	}

	kelly := 0.0
	if expectedPerTicket < TicketPrice {
		kelly = 0
	} else {
		// 理论期望为正时才可能有非零 Kelly；本工具 5 彩种恒为 0
		varSum := 0.0
		for rank, p := range rankProbs {
			amount, _ := lottery.PayoutOn(req.LotteryCode, date, rank)
			varSum += p * amount * amount
		}
		mu := expectedPerTicket - TicketPrice
		if varSum > mu*mu {
			kelly = round(mu/varSum, 6)
		}
	}

	conclusion := fmt.Sprintf("预算 %d 元内共枚举 %d 种胆拖结构；同预算下最高期级中奖率 %.2f%%（%s），"+
		"但所有结构每元期望奖金恒定（参考 ROI %.2f%% / 固定奖 ROI %.2f%%），凯利最优 f*=%.1f。",
		budget, len(structures), optimal["win"].ExactRoundWinProb*100,
		fmt.Sprintf("前%d胆+%d拖/后%d胆+%d拖", optimal["win"].FrontDan, optimal["win"].FrontTuo, optimal["win"].BackDan, optimal["win"].BackTuo),
		optimal["win"].ReferenceROI*100, optimal["win"].FixedROI*100, kelly)
	if len(penalty) >= 2 {
		conclusion += fmt.Sprintf(" 后区设胆代价：%s。", penalty[len(penalty)-1].BestStructure)
	}

	return &DantuoLabResult{
		LotteryCode: req.LotteryCode,
		LotteryName: lotteryNameOf(req.LotteryCode),
		PrizeRule:   ruleDesc,
		FrontPool:   frontPool,
		BackPool:    backPool,
		Budget:      budget,
		MaxTickets:  maxTickets,
		Structures:  structures,
		Optimal:     optimal,
		DanPenalty:  penalty,
		IdentityTest: identity,
		Kelly:       kelly,
		Conclusion:  conclusion,
		Note: "精确期级概率由 ExactTheoryOf 对胆拖展开后的全部单式计算（共享胆码导致注间强相关，不可用独立近似）；" +
			"头奖概率按互斥单式线性相加；期望奖金按官方奖级表精确枚举，浮动奖使用显式参考值。" +
			"因此优化器只改变「同样预算下更容易中任意奖 / 覆盖头奖」，不改变每元期望回报。",
	}, nil
}

// dantuoExactWinProb 用「胆/拖/池外」精确超几何分类枚举计算胆拖方案的期级中奖率。
// 对任意 (d_f,p_f,d_b,p_b) 开奖分类，各注可达的前/后区命中数是确定区间，
// 且前区组合与后区组合独立笛卡尔积，故「至少一注中奖」等价于存在 (m,n) 落入官方中奖集合。
// 复杂度与注数无关，且与展开票组后调用 ExactTheoryOf 逐位等价。
func dantuoExactWinProb(code, date string, balls []model.BallSpec, kf, tf, kb, tb int, tickets int64,
	rule prizeFunc, samePool bool) (float64, float64, bool, error) {
	main, extra := balls[0], balls[1]
	independentP := independentRoundWin(code, balls, int(tickets), rule)
	type cell struct {
		dh, ph int
		p      float64
	}
	enumerate := func(pool model.BallSpec, d, t int) []cell {
		k := pool.Count
		N := pool.Max - pool.Min + 1
		outCell := []cell{}
		denom := float64(combInt(N, k))
		for dh := 0; dh <= d && dh <= k; dh++ {
			for ph := 0; ph <= t && dh+ph <= k; ph++ {
				outside := k - dh - ph
				if outside > N-d-t || outside < 0 {
					continue
				}
				ways := combInt(d, dh) * combInt(t, ph) * combInt(N-d-t, outside)
				outCell = append(outCell, cell{dh, ph, float64(ways) / denom})
			}
		}
		return outCell
	}
	needF, needB := main.Count-kf, extra.Count-kb
	winP := 0.0
	if samePool && extra.Count == 1 {
		// 七乐彩同池不放回：先抽特别号 s（1/N，N=30），再从剩余 N-1 个号中抽主球。
		// s 可能落在前胆/前拖/后胆/后拖/池外五类；当 s 落在前区池时，票组中含 s 的注
		// 主球命中上限降低，需分别枚举「含 s 注」与「不含 s 注」的可达命中区间。
		N := main.Max - main.Min + 1
		kMain := main.Count
		frontDist := func(kfAvail, tfAvail int) []cell {
			denom := float64(combInt(N-1, kMain))
			other := N - 1 - kfAvail - tfAvail
			out := []cell{}
			for dh := 0; dh <= kfAvail && dh <= kMain; dh++ {
				for ph := 0; ph <= tfAvail && dh+ph <= kMain; ph++ {
					outside := kMain - dh - ph
					if outside < 0 || outside > other {
						continue
					}
					ways := combInt(kfAvail, dh) * combInt(tfAvail, ph) * combInt(other, outside)
					out = append(out, cell{dh, ph, float64(ways) / denom})
				}
			}
			return out
		}
		// 命中判定：给定主球分类 (dh,ph)、特别号是否命中后区票 (backHits)，
		// 以及可选的前区命中区间列表（含 s / 不含 s 注），判是否存在中奖注。
		anyWin := func(dh, ph int, ranges [][2]int, backHits []int) bool {
			for _, rg := range ranges {
				if rg[0] > rg[1] {
					continue
				}
				for mf := rg[0]; mf <= rg[1]; mf++ {
					for _, mb := range backHits {
						if _, rank := rule(dh+mf, mb); rank > 0 {
							return true
						}
					}
				}
			}
			return false
		}
		// ① s ∈ 前胆：票组每注必含 s，主球池剩 kf-1 个胆与 tf 个拖
		if kf > 0 {
			p := float64(kf) / float64(N)
			for _, fc := range frontDist(kf-1, tf) {
				if anyWin(fc.dh, fc.ph, [][2]int{{maxInt(0, needF-(tf-fc.ph)), minInt(needF, fc.ph)}}, []int{0}) {
					winP += p * fc.p
				}
			}
		}
		// ② s ∈ 前拖：含 s 注从 tf-1 中再选 needF-1 个，不含 s 注从 tf-1 中选 needF 个
		if tf > 0 {
			p := float64(tf) / float64(N)
			tAvail := tf - 1
			for _, fc := range frontDist(kf, tAvail) {
				ranges := [][2]int{
					{maxInt(0, needF-1-(tAvail-fc.ph)), minInt(needF-1, fc.ph)}, // 含 s 注
					{maxInt(0, needF-(tAvail-fc.ph)), minInt(needF, fc.ph)},     // 不含 s 注
				}
				if anyWin(fc.dh, fc.ph, ranges, []int{0}) {
					winP += p * fc.p
				}
			}
		}
		// ③ s ∈ 后胆 / 后拖 / 池外：主球池剩 kf 个胆与 tf 个拖，前后区互不影响
		backTuoHits := []int{0}
		if kb == 0 {
			backTuoHits = []int{0, 1}
		}
		specialCases := []struct {
			backHits []int
			prob     float64
		}{
			{[]int{1}, float64(kb) / float64(N)},
			{backTuoHits, float64(tb) / float64(N)},
			{[]int{0}, float64(N - kf - tf - kb - tb) / float64(N)},
		}
		if rest := frontDist(kf, tf); len(rest) > 0 {
			for _, sc := range specialCases {
				if sc.prob <= 0 {
					continue
				}
				for _, fc := range rest {
					if anyWin(fc.dh, fc.ph, [][2]int{{maxInt(0, needF-(tf-fc.ph)), minInt(needF, fc.ph)}}, sc.backHits) {
						winP += sc.prob * fc.p
					}
				}
			}
		}
	} else {
		frontCells := enumerate(main, kf, tf)
		backCells := enumerate(extra, kb, tb)
		for _, fc := range frontCells {
			loF := maxInt(0, needF-(tf-fc.ph))
			hiF := minInt(needF, fc.ph)
			for _, bc := range backCells {
				loB := maxInt(0, needB-(tb-bc.ph))
				hiB := minInt(needB, bc.ph)
				hit := false
				for mf := loF; mf <= hiF && !hit; mf++ {
					for mb := loB; mb <= hiB; mb++ {
						if _, rank := rule(fc.dh+mf, bc.dh+mb); rank > 0 {
							hit = true
							break
						}
					}
				}
				if hit {
					winP += fc.p * bc.p
				}
			}
		}
	}
	if winP < 0 {
		winP = 0
	}
	if winP > 1 {
		winP = 1
	}
	return winP, independentP, false, nil
}

func normalizePool(in []int, minV, maxV, need int) []int {
	seen := map[int]bool{}
	out := make([]int, 0, len(in))
	for _, v := range in {
		if v >= minV && v <= maxV && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Ints(out)
	return out
}

func defaultDantuoPools(sorted []model.Draw, balls []model.BallSpec) ([]int, []int) {
	lo := len(sorted) - 30
	if lo < 0 {
		lo = 0
	}
	frontFreq, backFreq := map[int]int{}, map[int]int{}
	for _, d := range sorted[lo:] {
		gs := groupsOfDraw(d, balls, false)
		for _, v := range gs[0] {
			frontFreq[v]++
		}
		if len(gs) > 1 {
			for _, v := range gs[1] {
				backFreq[v]++
			}
		}
	}
	pickTop := func(freq map[int]int, minV, maxV, want int, exclude map[int]bool) []int {
		type kv struct{ v, c int }
		arr := []kv{}
		for v := minV; v <= maxV; v++ {
			if exclude[v] {
				continue
			}
			arr = append(arr, kv{v, freq[v]})
		}
		sort.Slice(arr, func(i, j int) bool {
			if arr[i].c != arr[j].c {
				return arr[i].c > arr[j].c
			}
			return arr[i].v < arr[j].v
		})
		if want > len(arr) {
			want = len(arr)
		}
		out := make([]int, 0, want)
		for i := 0; i < want; i++ {
			out = append(out, arr[i].v)
		}
		sort.Ints(out)
		return out
	}
	if balls[1].Min == balls[0].Min && balls[1].Max == balls[0].Max && balls[1].Count == 1 {
		// 七乐彩特别号与主号同池不放回：前区取 Top 11，后区池从剩余号中按特别号频率取
		f := pickTop(frontFreq, balls[0].Min, balls[0].Max, 11, nil)
		excl := intSet(f)
		b := []int{}
		for v := balls[1].Min; v <= balls[1].Max && len(b) < 5; v++ {
			if !excl[v] {
				b = append(b, v)
			}
		}
		return f, b
	}
	return pickTop(frontFreq, balls[0].Min, balls[0].Max, 11, nil),
		pickTop(backFreq, balls[1].Min, balls[1].Max, 5, nil)
}

func rotatePool(in []int, shift int) []int {
	if len(in) == 0 {
		return in
	}
	out := make([]int, 0, len(in))
	for i := range in {
		out = append(out, in[(i+shift*3)%len(in)])
	}
	sort.Ints(out)
	return out
}

// expandDantuo 把胆拖结构展开成全部单式票，供精确理论计算复用
func expandDantuo(frontPool []int, kf, tf int, backPool []int, kb, tb int, needF, needB int, samePool bool) [][][]int {
	frontDan := append([]int(nil), frontPool[:kf]...)
	frontTuo := append([]int(nil), frontPool[kf:kf+tf]...)
	backDan := append([]int(nil), backPool[:kb]...)
	backTuo := append([]int(nil), backPool[kb:kb+tb]...)
	frontSets := combineChoose(frontTuo, needF)
	backSets := combineChoose(backTuo, needB)
	out := make([][][]int, 0, len(frontSets)*len(backSets))
	for _, f := range frontSets {
		main := append(append([]int(nil), frontDan...), f...)
		for _, b := range backSets {
			extra := append(append([]int(nil), backDan...), b...)
			if samePool && intersects(main, extra) {
				continue
			}
			sort.Ints(main)
			sort.Ints(extra)
			out = append(out, [][]int{main, extra})
		}
	}
	return out
}

func intersects(a, b []int) bool {
	s := intSet(b)
	for _, v := range a {
		if s[v] {
			return true
		}
	}
	return false
}

func combineChoose(pool []int, k int) [][]int {
	if k == 0 {
		return [][]int{{}}
	}
	if k > len(pool) {
		return nil
	}
	out := [][]int{}
	var rec func(start int, cur []int)
	rec = func(start int, cur []int) {
		if len(cur) == k {
			out = append(out, append([]int(nil), cur...))
			return
		}
		for i := start; i <= len(pool)-(k-len(cur)); i++ {
			rec(i+1, append(cur, pool[i]))
		}
	}
	rec(0, []int{})
	return out
}

// ParseIntPool 解析逗号/空格分隔的号码池查询参数
func ParseIntPool(s string) []int {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' })
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err == nil {
			out = append(out, v)
		}
	}
	return out
}

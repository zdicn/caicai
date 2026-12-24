package stats

import (
	"fmt"
	"math"
	"sort"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// 缩水覆盖票组的精确奖级分布与 ROI（零蒙特卡洛误差）。
//
// 选号型「中 k 保 keep」票组的所有候选票都落在候选池 pool（长度 m）内。
// 给定开奖主球结果 D（k 个号码）：
//   m_i = |D ∩ ticket_i|，e 为副球位命中数（对每注独立）。
// 任一注的奖级只由 (m_i, e) 决定，故：
//   P(至少一注中任意奖 | D) = 1 - (1 - p_any(m_i)) 的独立乘积（副球位独立时精确）
//   E[中奖注数 | D] = Σ p_any(m_i)
//   E[奖金 | D]     = Σ E[payout(m_i, e)]（线性，与注间相关性无关，精确）
//
// 前提：开奖主号全落候选池（概率 C(m,k)/C(N,k)，与票组无关）。
// 浮奖参考值不模拟分奖稀释，已在 Note 标注。

type CoverRankProb struct {
	Rank             int     `json:"rank"`
	Name             string  `json:"name"`
	Floating         bool    `json:"floating"`
	ProbGivenPremise float64 `json:"prob_given_premise"` // 前提成立时至少 1 注命中该奖级的精确概率
	Payout           float64 `json:"payout"`             // 固定奖精确值 / 浮动奖参考假设值
}

type CoverExactResult struct {
	LotteryCode       string          `json:"lottery_code"`
	PoolSize          int             `json:"pool_size"`
	K                 int             `json:"k"`
	Keep              int             `json:"keep"`
	Tickets           int             `json:"tickets"`
	Guaranteed        bool            `json:"guaranteed"`            // 票组是否覆盖全部 C(m,keep) 目标子集
	MinTicketsLower   int             `json:"min_tickets_lower"`     // 理论下界 ceil(C(m,keep)/C(k,keep))
	Coverage          float64         `json:"coverage"`              // 目标子集覆盖率
	DrawSubsets       int             `json:"draw_subsets"`          // C(m,k)
	ExactRoundWinProb float64         `json:"exact_round_win_prob"`  // 前提成立时精确期级中奖率
	ExactRankProbs    []CoverRankProb `json:"exact_rank_probs"`
	ExactExpectedTickets float64      `json:"exact_expected_tickets"` // 前提成立时每期期望中奖注数
	ExpectedWinPayout    float64      `json:"expected_win_payout"`    // 前提成立时每期期望奖金（元）
	ExactROI             float64      `json:"exact_roi"`              // 参考回报率（含浮动参考值）
	ExactFixedROI        float64      `json:"exact_fixed_roi"`        // 仅固定奖回报率
	IndependentROI       float64      `json:"independent_roi"`        // 官方单注参考回报率（无条件对照）
	WeightedROI          float64      `json:"weighted_roi"`           // 全体路径（前提内+外）整体 ROI，与结构无关
	ROIGapPP             float64      `json:"roi_gap_pp"`             // WeightedROI − 官方参考 ROI（百分点，应≈0）
	PremiseProb          float64      `json:"premise_prob"`           // 开奖主号全落池概率
	Note                 string       `json:"note"`
}

// coverRankTable 取彩种当前奖级表（rank 升序）。
func coverRankTable(code string) []PrizeLevel {
	table, ok := payoutTableOf(code)
	if !ok {
		return nil
	}
	out := append([]PrizeLevel(nil), table.Levels...)
	sort.Slice(out, func(i, j int) bool { return out[i].Rank < out[j].Rank })
	return out
}

// poolCombinations 枚举 pool 内所有 k 元子集。
func poolCombinations(pool []int, k int) [][]int {
	var out [][]int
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
	rec(0, make([]int, 0, k))
	return out
}

// extraHitDist 副球位命中数分布 P(e)，e=0..kExtra（主/副球独立）。
func extraHitDist(balls []model.BallSpec) []float64 {
	if len(balls) < 2 {
		return []float64{1}
	}
	extra := balls[1]
	n := extra.Max - extra.Min + 1
	k := extra.Count
	if n <= 0 || k <= 0 || k > n {
		return []float64{1}
	}
	dist := make([]float64, k+1)
	den := comboFloat(n, k)
	for e := 0; e <= k; e++ {
		if n-k < 0 {
			continue
		}
		dist[e] = comboFloat(k, e) * comboFloat(n-k, k-e) / den
	}
	return dist
}

// rankOfMatch 按奖级表的命中条件返回 (主球命中 mh, 副球命中 eh) 命中的最高奖级。
// 与 JudgeOn 不同，此处 mh 是「实际命中数」（0..k），不是开奖号数；
// 命中条件对 (mh, eh) 单调，故可用排除法判定：
//
//	将「补集」当作一注假的开奖结果——即实际命中 mh=k 等价于「开奖号数 = k - mh」。
//	JudgeOn(code,date,k-mh,e) 判定的是「假开奖里一注命中数」的对称语义，并不适用；
//	这里直接用领域包公开的奖级表 Matches 判定，因此不依赖领域包内部结构。
func rankOfMatch(code, date string, mh, eh int) int {
	levels, ok := coverLevelsOn(code, date)
	if !ok {
		return 0
	}
	for _, lv := range levels {
		for _, mt := range lv.Matches {
			if (mt.Main < 0 || mt.Main == mh) && (mt.Extra < 0 || mt.Extra == eh) {
				return lv.Rank
			}
		}
	}
	return 0
}

// coverLevelsOn 按开奖日期选择奖级表并返回副本（含命中条件）。
// 大乐透 2019-02-20~2026-01-30 与 2026-01-31 起奖级不同，均走领域包的版本化规则。
func coverLevelsOn(code, date string) ([]lottery.PrizeLevel, bool) {
	if lv, ok := lottery.LevelsOn(code, date); ok {
		return lv, true
	}
	lv, _, _, _, ok := lottery.PayoutTable(code)
	return lv, ok
}

// CoverExact 计算缩水票组在「前提成立」条件下的精确奖级分布与 ROI。
// pool 为候选主球号（长度 m），picks 为票组（每注 k 个不同号码，均来自 pool）。
func CoverExact(code, date string, balls []model.BallSpec, pool []int, picks [][]int, keep int) (*CoverExactResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("球位定义为空")
	}
	spec := balls[0]
	if auditIsPositional(balls) {
		return nil, fmt.Errorf("缩水覆盖仅适用于选号型彩种")
	}
	k := spec.Count
	m := len(pool)
	if m < k || k < 1 {
		return nil, fmt.Errorf("候选池过小")
	}
	if len(picks) == 0 {
		return nil, fmt.Errorf("票组为空")
	}
	levels, ok := coverLevelsOn(code, date)
	if !ok || len(levels) == 0 {
		return nil, fmt.Errorf("彩种 %s 无奖级表", code)
	}
	drawSubs := poolCombinations(pool, k)
	if len(drawSubs) == 0 {
		return nil, fmt.Errorf("候选池无有效子集")
	}
	drawProb := 1.0 / float64(len(drawSubs))
	extraDist := extraHitDist(balls)

	// 给定主球命中 mh，各奖级命中概率、任意奖命中概率、期望奖金
	rankOf := func(mh, eh int) int {
		for _, lv := range levels {
			for _, mt := range lv.Matches {
				if (mt.Main < 0 || mt.Main == mh) && (mt.Extra < 0 || mt.Extra == eh) {
					return lv.Rank
				}
			}
		}
		return 0
	}
	// 给定主球命中 mh，各奖级命中概率、任意奖命中概率、期望奖金
	type mhStats struct {
		rankP     map[int]float64
		anyP      float64
		expPayout float64
		expFixed  float64
	}
	cache := map[int]mhStats{}
	statsOf := func(mh int) mhStats {
		if s, ok := cache[mh]; ok {
			return s
		}
		s := mhStats{rankP: map[int]float64{}}
		for e, pe := range extraDist {
			if pe == 0 {
				continue
			}
			r := rankOf(mh, e)
			if r <= 0 {
				continue
			}
			amt, fl := lottery.PayoutOn(code, date, r)
			s.rankP[r] += pe
			s.anyP += pe
			s.expPayout += pe * amt
			if !fl {
				s.expFixed += pe * amt
			}
		}
		cache[mh] = s
		return s
	}

	// 预构造集合
	drawSets := make([]map[int]bool, len(drawSubs))
	for i, d := range drawSubs {
		drawSets[i] = intSet(d)
	}
	ticketSets := make([]map[int]bool, len(picks))
	for i, p := range picks {
		ticketSets[i] = intSet(p)
	}

	rankSet := map[int]bool{}
	for mh := 0; mh <= k; mh++ {
		for r := range statsOf(mh).rankP {
			rankSet[r] = true
		}
	}
	winProbSum, expPaySum, expFixedSum, expTickets := 0.0, 0.0, 0.0, 0.0
	rankWinSum := make(map[int]float64)
	for r := range rankSet {
		rankWinSum[r] = 0
	}

	for di := range drawSubs {
		ds := drawSets[di]
		hits := make([]int, len(ticketSets))
		loseAny := 1.0
		for ti, ts := range ticketSets {
			h := 0
			for v := range ts {
				if ds[v] {
					h++
				}
			}
			hits[ti] = h
			s := statsOf(h)
			loseAny *= 1 - s.anyP
			expPaySum += s.expPayout * drawProb
			expFixedSum += s.expFixed * drawProb
			expTickets += s.anyP * drawProb
		}
		winProbSum += (1 - loseAny) * drawProb
		// 各奖级至少 1 注命中
		for r := range rankSet {
			loseR := 1.0
			for _, h := range hits {
				loseR *= 1 - statsOf(h).rankP[r]
			}
			rankWinSum[r] += (1 - loseR) * drawProb
		}
	}

	res := &CoverExactResult{
		LotteryCode: code, PoolSize: m, K: k, Keep: keep, Tickets: len(picks),
		DrawSubsets:      len(drawSubs),
		ExactRoundWinProb: round(winProbSum, 6),
		ExactExpectedTickets: round(expTickets, 6),
		ExpectedWinPayout: round(expPaySum, 4),
		ExactROI:          round(expPaySum/float64(len(picks)*TicketPrice), 6),
		ExactFixedROI:     round(expFixedSum/float64(len(picks)*TicketPrice), 6),
	}
	_ = 0
	// 覆盖率 / 保底
	covered := map[string]bool{}
	for _, p := range picks {
		var sub func(start int, cur []int)
		sub = func(start int, cur []int) {
			if len(cur) == keep {
				covered[fmt.Sprint(cur)] = true
				return
			}
			for i := start; i <= len(p)-(keep-len(cur)); i++ {
				sub(i+1, append(cur, p[i]))
			}
		}
		sub(0, make([]int, 0, keep))
	}
	totalTargets := comboFloat(m, keep)
	res.Coverage = round(float64(len(covered))/math.Max(1, totalTargets), 4)
	res.Guaranteed = len(covered) >= int(totalTargets)
	res.MinTicketsLower = int(math.Ceil(comboFloat(m, keep) / math.Max(1, comboFloat(k, keep))))
	N := spec.Max - spec.Min + 1
	res.PremiseProb = round(comboFloat(m, k)/math.Max(1, comboFloat(N, k)), 6)
	// 整体 ROI（全路径）：由期望线性性对单注精确算得，与票组结构无关。
	// 前提外路径并非全是 0 奖（副球位仍可能中六等奖等），故条件 ROI 不能简单乘 P_premise；
	// 直接用未条件化的单注期望奖金 × 注数 / 总成本。
	if pr, err := PayoutOdds(code, "", balls); err == nil {
		res.IndependentROI = pr.ReferenceROI
		uncond := pr.ExpectedPayoutPerTicket * float64(len(picks))
		res.WeightedROI = round(uncond/float64(len(picks)*TicketPrice), 6)
		res.ROIGapPP = round((res.WeightedROI-pr.ReferenceROI)*100, 3)
	}
	ranks := make([]int, 0, len(rankSet))
	for r := range rankSet {
		ranks = append(ranks, r)
	}
	sort.Ints(ranks)
	for _, r := range ranks {
		amt, fl := lottery.PayoutOn(code, date, r)
		name := ""
		for _, lv := range levels {
			if lv.Rank == r {
				name = lv.Name
				break
			}
		}
		res.ExactRankProbs = append(res.ExactRankProbs, CoverRankProb{
			Rank: r, Name: name, Floating: fl, Payout: amt,
			ProbGivenPremise: round(rankWinSum[r], 6),
		})
	}
	res.Note = "前提为开奖主球全落候选池；浮动奖用官方参考值，未模拟分奖稀释。条件 ROI 仅描述前提内的奖金密度；" +
		"全体路径整体 ROI 与单注参考回报率恒等（期望线性性）：缩水票组改变的是期级中奖率与奖金分布形状，不改变每元期望。"
	return res, nil
}

// CoverExactFromDraws 按 CoverLabRequest 口径构造一期代表性票组并做精确覆盖分析。
// 取最近一期开奖日为奖级版本锚点，候选池按 pool_mode 由历史数据生成（严格前向）。
func CoverExactFromDraws(code string, draws []model.Draw, balls []model.BallSpec, req CoverLabRequest) (*CoverExactResult, error) {
	mDefault, k, keepDef, err := coverParams(code, balls)
	if err != nil {
		return nil, err
	}
	if req.PoolSize <= 0 {
		req.PoolSize = mDefault
	}
	if req.TicketBudget <= 0 {
		req.TicketBudget = 14
	}
	if req.KeepMain <= 0 {
		req.KeepMain = keepDef
	}
	if req.PoolMode == "" {
		req.PoolMode = "balanced"
	}
	if req.PoolMode != "random" && req.PoolMode != "balanced" && req.PoolMode != "hot" {
		return nil, fmt.Errorf("pool_mode 需为 random / balanced / hot")
	}
	if len(draws) == 0 {
		return nil, fmt.Errorf("开奖记录不足")
	}
	sorted := append([]model.Draw(nil), draws...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].DrawDate != sorted[j].DrawDate {
			return sorted[i].DrawDate < sorted[j].DrawDate
		}
		return sorted[i].Issue < sorted[j].Issue
	})
	anchor := sorted[len(sorted)-1]
	date := anchor.DrawDate
	spec := balls[0]
	N := spec.Max - spec.Min + 1
	if req.PoolSize < k || req.PoolSize > N || req.PoolSize > 16 {
		return nil, fmt.Errorf("pool_size 需在 %d~%d 之间", k, minInt(N, 16))
	}
	if req.KeepMain < 1 || req.KeepMain > k {
		return nil, fmt.Errorf("keep_main 需在 1~%d 之间", k)
	}
	if req.TicketBudget > 500 {
		return nil, fmt.Errorf("ticket_budget 不能超过 500")
	}
	history := sorted[:len(sorted)-1]
	seedIssue := anchor.Issue
	if len(history) > 0 {
		seedIssue = history[len(history)-1].Issue
	}
	rng := newVerifyRNG(verifySeed(code, "cover-exact", req.PoolMode, seedIssue))
	var pool []int
	switch req.PoolMode {
	case "hot":
		pool = hotPool(history, spec, req.PoolSize)
	case "balanced":
		pool = balancedPool(rng, spec, req.PoolSize)
	default:
		pool = compoundPool(rng, spec, req.PoolSize)
	}
	plan, err := BuildCoverPlan(pool, k, req.KeepMain, req.TicketBudget)
	if err != nil {
		return nil, err
	}
	return CoverExact(code, date, balls, pool, plan.Picks, req.KeepMain)
}

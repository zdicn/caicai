package stats

import (
	"fmt"
	"sort"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// CoverLabRequest 缩水覆盖对照实验参数
type CoverLabRequest struct {
	LotteryCode  string
	Rounds       int
	FromDate     string
	PoolSize     int    // 候选主球码数 m
	TicketBudget int    // 每期每方案注数预算
	KeepMain     int    // 保底命中主球数 t（中 k 保 t）
	PoolMode     string // random / balanced / hot
}

// CoverSchemeSummary 单方案在实验区间内的汇总
type CoverSchemeSummary struct {
	Key                  string          `json:"key"`
	Name                 string          `json:"name"`
	WonRounds            int             `json:"won_rounds"`
	WonPicks             int             `json:"won_picks"`
	TotalPicks           int             `json:"total_picks"`
	RoundWinRate         float64         `json:"round_win_rate"`
	HitRate              float64         `json:"hit_rate"`
	Wilson95             [2]float64      `json:"wilson_95"`
	TotalCost            int64           `json:"total_cost"`
	TotalPayout          float64         `json:"total_payout"`
	ActualROI            float64         `json:"actual_roi"`
	VsRandomMcNemarP     float64         `json:"vs_random_mcnemar_p"`
	VsPoolRandomMcNemarP float64         `json:"vs_pool_random_mcnemar_p"` // 仅缩水方案：隔离覆盖结构效应
	VsRandomBootstrapCI  [2]float64      `json:"vs_random_bootstrap_ci"`
	PremiseHits          int             `json:"premise_hits"`         // 开奖主号全部落入候选池的期数
	GuaranteedHits       int             `json:"guaranteed_hits"`      // 前提下至少一注命中 >=keep 的期数
	ExactRoundWinProb    float64         `json:"exact_round_win_prob"` // 本方案票组结构的精确理论期级中奖概率均值
	ExactExpectedWins    float64         `json:"exact_expected_wins"`  // 精确理论期望中奖期数
	ExactTheoryP         float64         `json:"exact_theory_p"`       // 相对精确理论零假设的泊松二项双侧 p
	ExactApproximate     bool            `json:"exact_approximate"`    // 是否含固定种子蒙特卡洛近似轮次
	Inference            InferenceResult `json:"inference"`
}

// CoverGuaranteeStat 缩水覆盖的数学保底核验
type CoverGuaranteeStat struct {
	PoolSize           int     `json:"pool_size"`
	DrawCount          int     `json:"draw_count"`
	KeepMain           int     `json:"keep_main"`
	TotalCandidates    int     `json:"total_candidates"`    // C(m,k)
	TotalTargets       int     `json:"total_targets"`       // C(m,t)
	MinTicketsLower    int     `json:"min_tickets_lower"`   // 全覆盖理论下界
	GreedyTickets      int     `json:"greedy_tickets"`      // 本预算下贪心实际票数
	Coverage           float64 `json:"coverage"`            // 目标子集覆盖率
	Guaranteed         bool    `json:"guaranteed"`          // 覆盖率是否 100%
	PremiseTheoryProb  float64 `json:"premise_theory_prob"` // 随机开奖主号全落候选池概率 C(m,k)/C(N,k)
	PremiseExpected    float64 `json:"premise_expected"`    // 实验期数 × 前提概率
	PremiseObserved    int     `json:"premise_observed"`    // 实测前提成立期数
	GuaranteedObserved int     `json:"guaranteed_observed"` // 前提成立且保底兑现期数
	SingleKeepProb     float64 `json:"single_keep_prob"`    // 单注随机票命中>=t 精确概率
}

// CoverLabResult 缩水覆盖对照实验结果
type CoverLabResult struct {
	LotteryCode   string               `json:"lottery_code"`
	LotteryName   string               `json:"lottery_name"`
	From          string               `json:"from"`
	To            string               `json:"to"`
	Rounds        int                  `json:"rounds"`
	TicketBudget  int                  `json:"ticket_budget"`
	PoolMode      string               `json:"pool_mode"`
	PrizeVersions map[string]int       `json:"prize_versions"`
	PrizeRule     string               `json:"prize_rule"`
	Guarantee     CoverGuaranteeStat   `json:"guarantee"`
	Schemes       []CoverSchemeSummary `json:"schemes"`
	Conclusion    string               `json:"conclusion"`
}

// CoverLab 前向留样执行「旋转矩阵缩水 vs 同池随机 vs 全池随机」同预算三方案对照。
// 三方案共用同一副球位序列，差异完全来自主球位的候选池与覆盖结构；严格不含未来信息。
func CoverLab(draws []model.Draw, balls []model.BallSpec, req CoverLabRequest) (*CoverLabResult, error) {
	code := req.LotteryCode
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
	switch req.PoolMode {
	case "random", "balanced", "hot":
	default:
		return nil, fmt.Errorf("pool_mode 需为 random / balanced / hot")
	}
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
	if len(draws) < 3 {
		return nil, fmt.Errorf("开奖记录不足")
	}

	sorted := append([]model.Draw(nil), draws...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].DrawDate != sorted[j].DrawDate {
			return sorted[i].DrawDate < sorted[j].DrawDate
		}
		return sorted[i].Issue < sorted[j].Issue
	})
	start := 0
	if req.FromDate != "" {
		start = sort.Search(len(sorted), func(i int) bool { return sorted[i].DrawDate >= req.FromDate })
		if start >= len(sorted)-1 {
			return nil, fmt.Errorf("起始日期 %s 之后无足够开奖记录", req.FromDate)
		}
	}
	if req.Rounds <= 0 {
		req.Rounds = 100
	}
	end := start + req.Rounds
	if end > len(sorted) {
		end = len(sorted)
	}
	rounds := end - start
	if rounds < 1 {
		return nil, fmt.Errorf("留样期数不足")
	}

	keyNames := [3]string{"shrink", "pool_random", "full_random"}
	names := [3]string{
		fmt.Sprintf("缩水覆盖（中%d保%d）", k, req.KeepMain),
		"同候选池随机",
		"全号段随机基线",
	}
	wins := [3][]bool{}
	diffs := [3][]float64{}
	wonRounds := [3]int{}
	wonPicks := [3]int{}
	payouts := [3]float64{}
	premiseHits, guaranteedHits := 0, 0
	prizeVersions := map[string]int{}
	positional := false
	ruleDesc, _, _ := lottery.RuleDescOn(code, sorted[end-1].DrawDate)
	exactPs := [3][]float64{}
	exactApprox := [3]bool{}

	var lastPlan *CoverPlan
	for i := start; i < end; i++ {
		history := sorted[:i]
		drawDate := sorted[i].DrawDate
		_, ver, _ := lottery.RuleDescOn(code, drawDate)
		prizeVersions[ver]++
		actual := groupsOfDraw(sorted[i], balls, positional)
		seedIssue := sorted[i].Issue
		if len(history) > 0 {
			seedIssue = history[len(history)-1].Issue
		}
		poolRNG := newVerifyRNG(verifySeed(code, "pool", req.PoolMode, seedIssue))
		var pool []int
		switch req.PoolMode {
		case "hot":
			pool = hotPool(history, spec, req.PoolSize)
		case "balanced":
			pool = balancedPool(poolRNG, spec, req.PoolSize)
		default:
			pool = compoundPool(poolRNG, spec, req.PoolSize)
		}
		plan, err := BuildCoverPlan(pool, k, req.KeepMain, req.TicketBudget)
		if err != nil {
			return nil, err
		}
		lastPlan = plan
		extras := distinctExtraCands(newVerifyRNG(verifySeed(code, "cover-extra", seedIssue)), balls, req.TicketBudget)

		// 同池随机与全池随机的主球位票
		poolRandom := make([][]int, 0, req.TicketBudget)
		fullRandom := make([][]int, 0, req.TicketBudget)
		pickRNG := newVerifyRNG(verifySeed(code, "cover-compare", seedIssue))
		for t := 0; t < req.TicketBudget; t++ {
			poolRandom = append(poolRandom, sampleFromPool(pickRNG, pool, k))
			fullRandom = append(fullRandom, sampleWithoutReplacement(pickRNG, spec.Min, spec.Max, k))
		}
		sets := [3][][]int{plan.Picks, poolRandom, fullRandom}

		// 三方案共用同一副球位序列，隔离主球位效应
		periodWins := [3]bool{}
		periodHits := [3]int{}
		tickets := [3][][][]int{}
		dateRule := func(m, e int) (string, int) {
			name, rank, _, _ := lottery.JudgeOn(code, drawDate, m, e)
			return name, rank
		}
		for s := 0; s < 3; s++ {
			bestRank := 0
			tickets[s] = make([][][]int, 0, req.TicketBudget)
			for ti, main := range sets[s] {
				g := make([][]int, len(balls))
				g[0] = main
				for j := 1; j < len(balls); j++ {
					g[j] = extras[ti][j]
				}
				tickets[s] = append(tickets[s], g)
				mh, eh := hitCounts(g, actual, positional)
				_, rank, _, _ := lottery.JudgeOn(code, drawDate, mh, eh)
				if rank > 0 {
					wonPicks[s]++
					payout, _ := lottery.PayoutOn(code, drawDate, rank)
					payouts[s] += payout
					if bestRank == 0 || rank < bestRank {
						bestRank = rank
					}
				}
				periodHits[s] += mh + eh
			}
			periodWins[s] = bestRank > 0
			if periodWins[s] {
				wonRounds[s]++
			}
			wins[s] = append(wins[s], periodWins[s])
			if th, err := ExactTheoryOf(code, drawDate, balls, tickets[s], dateRule); err == nil {
				exactPs[s] = append(exactPs[s], th.ExactRoundWinProb)
				if th.Approximate {
					exactApprox[s] = true
				}
			} else {
				exactPs[s] = append(exactPs[s], 0)
			}
		}
		for s := 0; s < 3; s++ {
			diffs[s] = append(diffs[s], float64(periodHits[s]-periodHits[2]))
		}
		// 前提：开奖 k 个主号全部落入候选池；兑现：缩水票中至少一注主球命中 >=keep
		if setHits(actual[0], pool) == k {
			premiseHits++
			for _, main := range plan.Picks {
				if setHits(main, actual[0]) >= req.KeepMain {
					guaranteedHits++
					break
				}
			}
		}
	}

	res := &CoverLabResult{
		LotteryCode:   code,
		From:          sorted[start].DrawDate,
		To:            sorted[end-1].DrawDate,
		Rounds:        rounds,
		TicketBudget:  req.TicketBudget,
		PoolMode:      req.PoolMode,
		PrizeVersions: prizeVersions,
		PrizeRule:     ruleDesc,
		Schemes:       make([]CoverSchemeSummary, 3),
		Guarantee: CoverGuaranteeStat{
			PoolSize:           req.PoolSize,
			DrawCount:          k,
			KeepMain:           req.KeepMain,
			TotalCandidates:    lastPlan.TotalCandidates,
			TotalTargets:       lastPlan.TotalTargets,
			MinTicketsLower:    lastPlan.MinTicketsLower,
			GreedyTickets:      len(lastPlan.Picks),
			Coverage:           lastPlan.Coverage,
			Guaranteed:         lastPlan.Guaranteed,
			PremiseTheoryProb:  round(comboFloat(req.PoolSize, k)/mathMax(1, comboFloat(N, k)), 6),
			PremiseExpected:    round(float64(rounds)*comboFloat(req.PoolSize, k)/mathMax(1, comboFloat(N, k)), 3),
			PremiseObserved:    premiseHits,
			GuaranteedObserved: guaranteedHits,
			SingleKeepProb:     round(hyperAtLeast(N, k, k, req.KeepMain), 6),
		},
	}
	if len(prizeVersions) > 1 {
		res.PrizeRule = "【跨奖级版本，逐期按开奖日期结算】" + res.PrizeRule
	}
	for s := 0; s < 3; s++ {
		inf := ComputeInference(wins[s], wins[2], diffs[s],
			inferenceSeed(code, keyNames[s], req.PoolMode, res.From, res.To, fmt.Sprintf("%d", rounds)))
		totalPicks := rounds * req.TicketBudget
		cost := int64(totalPicks) * int64(TicketPrice)
		exactMean, exactExpected, exactP := 0.0, 0.0, 1.0
		if len(exactPs[s]) == rounds {
			for _, p := range exactPs[s] {
				exactMean += p
			}
			exactMean /= float64(rounds)
			exactExpected = exactMean * float64(rounds)
			exactP = poissonBinomialP(exactPs[s], wonRounds[s])
		}
		inf.ExactTheoryP = exactP
		inf.ExactTheoryExpected = exactExpected
		res.Schemes[s] = CoverSchemeSummary{
			Key:                 keyNames[s],
			Name:                names[s],
			WonRounds:           wonRounds[s],
			WonPicks:            wonPicks[s],
			TotalPicks:          totalPicks,
			RoundWinRate:        round(float64(wonRounds[s])/float64(rounds), 4),
			HitRate:             round(float64(wonPicks[s])/float64(totalPicks), 4),
			Wilson95:            inf.WilsonRoundWinCI,
			TotalCost:           cost,
			TotalPayout:         round(payouts[s], 2),
			ActualROI:           round(payouts[s]/float64(maxInt64(1, cost)), 6),
			VsRandomMcNemarP:    inf.McNemarP,
			VsRandomBootstrapCI: inf.BootstrapCI,
			ExactRoundWinProb:   round(exactMean, 4),
			ExactExpectedWins:   round(exactExpected, 2),
			ExactTheoryP:        exactP,
			ExactApproximate:    exactApprox[s],
			Inference:           inf,
		}
	}
	// 分层分解：缩水 vs 同池随机＝纯覆盖结构效应；同池随机 vs 全池随机＝纯候选池效应
	structureP := pairedMcNemar(wins[0], wins[1])
	poolP := pairedMcNemar(wins[1], wins[2])
	res.Schemes[0].VsPoolRandomMcNemarP = structureP
	res.Schemes[0].PremiseHits = premiseHits
	res.Schemes[0].GuaranteedHits = guaranteedHits
	res.Schemes[1].PremiseHits = premiseHits
	res.Conclusion = coverConclusion(res, structureP, poolP)
	return res, nil
}

func pairedMcNemar(a, b []bool) float64 {
	x, y := 0, 0
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] && !b[i] {
			x++
		} else if !a[i] && b[i] {
			y++
		}
	}
	return mcnemarExactP(x, y)
}

func coverConclusion(r *CoverLabResult, structureP, poolP float64) string {
	shrink, poolRand, fullRand := r.Schemes[0], r.Schemes[1], r.Schemes[2]
	premise := ""
	if r.Guarantee.Guaranteed {
		premise = fmt.Sprintf("候选池全覆盖已达成（需≥%d 注，本预算 %d 注），只要开奖 %d 个主号全落候选池，必胜至少 %d 个；",
			r.Guarantee.MinTicketsLower, r.Guarantee.GreedyTickets, r.Guarantee.DrawCount, r.Guarantee.KeepMain)
	} else {
		premise = fmt.Sprintf("本预算仅覆盖 %.1f%% 的保底目标（全覆盖理论下界 %d 注），条件保底尚未成立；",
			r.Guarantee.Coverage*100, r.Guarantee.MinTicketsLower)
	}
	return fmt.Sprintf("%s实测前提成立 %d/%d 期（理论期望 %.2f 期）。期级中奖率：缩水 %.2f%%、同池随机 %.2f%%、全池随机 %.2f%%；对应精确理论期望 %.2f%% / %.2f%% / %.2f%%，实测相对精确理论泊松二项 p=%.4f / %.4f / %.4f。纯覆盖结构效应（缩水 vs 同池）McNemar p=%.4f，纯候选池效应（同池 vs 全池）p=%.4f，总效应（缩水 vs 全池）p=%.4f。%s",
		premise, r.Guarantee.PremiseObserved, r.Rounds, r.Guarantee.PremiseExpected,
		shrink.RoundWinRate*100, poolRand.RoundWinRate*100, fullRand.RoundWinRate*100,
		shrink.ExactRoundWinProb*100, poolRand.ExactRoundWinProb*100, fullRand.ExactRoundWinProb*100,
		shrink.ExactTheoryP, poolRand.ExactTheoryP, fullRand.ExactTheoryP,
		structureP, poolP, shrink.VsRandomMcNemarP,
		"缩水覆盖的价值仅是满足条件前提时兑现确定性保底；它改变票间相关性与中奖分布形状，不提升单注概率，也不能突破注数/总组合数决定的头奖概率与每元期望回报率。")
}

func mathMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func sampleFromPool(rng *verifyRNG, pool []int, k int) []int {
	arr := append([]int(nil), pool...)
	n := len(arr)
	if k > n {
		k = n
	}
	for i := 0; i < k; i++ {
		j := i + rng.intn(n-i)
		arr[i], arr[j] = arr[j], arr[i]
	}
	out := append([]int(nil), arr[:k]...)
	sort.Ints(out)
	return out
}

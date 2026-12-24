package stats

import (
	"fmt"
	"math"
	"sort"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
	"caipiao/internal/strategy"
)

// 倍投 / 追号资金管理审计 + 分奖稀释（生日号碰撞）分析。
//
// 马丁格尔在独立彩票上无法改变期望：每注期望奖金恒定，放大注数等比例放大
// 成本与期望奖金，同时以 (1-p)^m 的概率触发连败上限（资金曲线断崖）。
// 唯一与「选哪几个号」有关的实用决策不是命中率，而是中奖后与他人的分奖人数：
// 生日号（≤31）在 33+ 号池中天然聚集，若不中奖则无影响，若中奖则分摊更多。

type MartingaleStep struct {
	Step            int     `json:"step"`
	Multiplier      int     `json:"multiplier"`
	Tickets         int64   `json:"tickets"`
	Cost            float64 `json:"cost"`
	CumulativeCost  float64 `json:"cumulative_cost"`
	ExactWinProb    float64 `json:"exact_win_prob"`     // 该步「至少中一注」精确概率
	ProbReach       float64 `json:"prob_reach"`         // 到达该步的概率
	ProbStopHere    float64 `json:"prob_stop_here"`     // 恰在该步停止的概率
	ExpectedPayout  float64 `json:"expected_payout"`    // 条件期望奖金（给定该步中奖，含参考浮动奖）
	NetIfWin        float64 `json:"net_if_win"`         // 若该步中奖并停止，相对整轮投入的净额（条件均值）
}

type BettingHistory struct {
	Rounds       int     `json:"rounds"`
	Wins         int     `json:"wins"`
	MaxStepUsed  int     `json:"max_step_used"`
	PeakCost     float64 `json:"peak_cost"`
	MaxDrawdown  float64 `json:"max_drawdown"`
	FinalNet     float64 `json:"final_net"`
	StopByLimit  int     `json:"stop_by_limit"`
}

type BettingSimulation struct {
	Paths  int     `json:"paths"`
	NetP05 float64 `json:"net_p05"`
	NetP50 float64 `json:"net_p50"`
	NetP95 float64 `json:"net_p95"`
}

type PrizeDilution struct {
	Applicable              bool    `json:"applicable"`
	MainPool                int     `json:"main_pool"`
	MainPick                int     `json:"main_pick"`
	BirthdayPool            int     `json:"birthday_pool"`
	AllBirthdayCombosShare  float64 `json:"all_birthday_combos_share"`  // 理论：主球全 ≤31 的组合占比
	ObservedBirthdayRate    float64 `json:"observed_birthday_rate"`     // 实测：历史开奖主球全 ≤31 的占比
	ObservedRounds          int     `json:"observed_rounds"`
	RelativeCollisionMult   float64 `json:"relative_collision_mult"`    // 生日号偏好人群的相对分奖碰撞倍数（简化模型）
	Note                    string  `json:"note"`
}

type BettingLabResult struct {
	LotteryCode              string             `json:"lottery_code"`
	LotteryName              string             `json:"lottery_name"`
	BaseTickets              int                `json:"base_tickets"`
	Multiplier               int                `json:"multiplier"`
	MaxSteps                 int                `json:"max_steps"`
	Rounds                   int                `json:"rounds"`
	SingleTicketAnyProb      float64            `json:"single_ticket_any_prob"`
	SingleTicketExpected     float64            `json:"single_ticket_expected"`      // 含参考浮动奖
	SingleTicketFixedExpect  float64            `json:"single_ticket_fixed_expect"`  // 仅固定奖
	SingleTicketExpectedNet  float64            `json:"single_ticket_expected_net"`
	Kelly                    float64            `json:"kelly"`
	Steps                    []MartingaleStep   `json:"steps"`
	MaxRoundCost             float64            `json:"max_round_cost"`
	RuinProb                 float64            `json:"ruin_prob"`                   // 连败至上限的概率
	RoundExpectedCost        float64            `json:"round_expected_cost"`
	RoundExpectedPayout      float64            `json:"round_expected_payout"`
	RoundExpectedNet         float64            `json:"round_expected_net"`
	RoundNormalNet           float64            `json:"round_normal_net"`            // 剔除浮动奖
	Historical               BettingHistory     `json:"historical"`
	Simulation               BettingSimulation  `json:"simulation"`
	Dilution                 PrizeDilution      `json:"dilution"`
	Conclusion               string             `json:"conclusion"`
	Note                     string             `json:"note"`
}

// BettingLab 审计倍投/追号资金曲线与生日号分奖稀释。
func BettingLab(draws []model.Draw, balls []model.BallSpec, req StatsRequest,
	baseTickets, multiplier, maxSteps, rounds int) (*BettingLabResult, error) {
	if len(draws) < 2 || len(balls) == 0 {
		return nil, fmt.Errorf("开奖记录或球位定义不足")
	}
	if baseTickets < 1 {
		baseTickets = 1
	}
	if baseTickets > 20 {
		baseTickets = 20
	}
	if multiplier < 1 {
		multiplier = 2
	}
	if multiplier > 5 {
		multiplier = 5
	}
	if maxSteps < 1 {
		maxSteps = 6
	}
	if maxSteps > 12 {
		maxSteps = 12
	}
	if rounds <= 0 {
		rounds = 100
	}
	if rounds > 500 {
		rounds = 500
	}
	sorted := append([]model.Draw(nil), draws...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].DrawDate != sorted[j].DrawDate {
			return sorted[i].DrawDate < sorted[j].DrawDate
		}
		return sorted[i].Issue < sorted[j].Issue
	})
	positional := auditIsPositional(balls)
	date := sorted[len(sorted)-1].DrawDate
	rule := func(m, e int) (string, int) {
		name, rank, _, _ := lottery.JudgeOn(req.LotteryCode, date, m, e)
		return name, rank
	}
	rankProbs := singleRankProbs(req.LotteryCode, balls, positional, rule)
	pAny, expPayout, fixedPayout := 0.0, 0.0, 0.0
	for rank, p := range rankProbs {
		pAny += p
		amount, isFloating := lottery.PayoutOn(req.LotteryCode, date, rank)
		expPayout += p * amount
		if !isFloating {
			fixedPayout += p * amount
		}
	}
	expNet := expPayout - TicketPrice
	kelly := 0.0
	variance := 0.0
	for rank, p := range rankProbs {
		amount, _ := lottery.PayoutOn(req.LotteryCode, date, rank)
		variance += p * (amount - expPayout) * (amount - expPayout)
	}
	if expNet > 0 && variance > 0 {
		kelly = round(expNet/variance, 6)
	}

	// 每步用与生产同源的去重票组精确计算期级中奖率
	steps := make([]MartingaleStep, 0, maxSteps)
	reach := 1.0
	cumCost := 0.0
	roundExpCost, roundExpPayout, roundFixedPayout := 0.0, 0.0, 0.0
	for s := 1; s <= maxSteps; s++ {
		mult := int(math.Pow(float64(multiplier), float64(s-1)))
		tickets := int64(baseTickets * mult)
		cost := float64(tickets * TicketPrice)
		cumCost += cost
		cfg := strategy.Default()
		cfg.PickCount = int(tickets)
		picks := GeneratePicksForCutoff(req.LotteryCode, balls, fmt.Sprintf("betting-%d-%d-%d", baseTickets, s, mult), cfg)
		th, err := ExactTheoryOf(req.LotteryCode, date, balls, picks, rule)
		if err != nil {
			return nil, err
		}
		stopP := reach * th.ExactRoundWinProb
		steps = append(steps, MartingaleStep{
			Step: s, Multiplier: mult, Tickets: tickets,
			Cost: cost, CumulativeCost: cumCost,
			ExactWinProb: th.ExactRoundWinProb, ProbReach: reach, ProbStopHere: stopP,
			ExpectedPayout: round(expPayout*float64(tickets)/maxFloat(th.ExactRoundWinProb, 1e-9), 2),
			NetIfWin:       round(expPayout*float64(tickets)-cumCost, 2),
		})
		roundExpCost += reach * cost
		roundExpPayout += reach * expPayout * float64(tickets)
		roundFixedPayout += reach * fixedPayout * float64(tickets)
		reach *= (1 - th.ExactRoundWinProb)
	}

	// 真实历史资金曲线：截断至最近 rounds 期，按「未中则加码、中奖重置」走期
	start := len(sorted) - rounds
	if start < 0 {
		start = 0
	}
	hist := BettingHistory{Rounds: len(sorted) - start}
	net, peak, maxDD := 0.0, 0.0, 0.0
	step := 0
	for i := start; i < len(sorted); i++ {
		d := sorted[i]
		step++
		if step > maxSteps {
			step = 1
			hist.StopByLimit++
		}
		mult := int(math.Pow(float64(multiplier), float64(step-1)))
		tickets := baseTickets * mult
		cost := float64(tickets * TicketPrice)
		cfg := strategy.Default()
		cfg.PickCount = int(tickets)
		picks := GeneratePicksForCutoff(req.LotteryCode, balls, d.Issue, cfg)
		ev, err := EvaluatePicks(req.LotteryCode, d.DrawDate, balls, picks, d)
		if err != nil {
			return nil, err
		}
		net += ev.Payout - cost
		if cost > peak {
			peak = cost
		}
		if -net > maxDD {
			maxDD = -net
		}
		if step > hist.MaxStepUsed {
			hist.MaxStepUsed = step
		}
		if ev.Won {
			hist.Wins++
			step = 0
		}
	}
	hist.PeakCost = round(peak, 2)
	hist.MaxDrawdown = round(maxDD, 2)
	hist.FinalNet = round(net, 2)

	// 确定性蒙特卡洛：按每步精确中奖概率与条件期望奖金走 200 条独立路径
	sim := bettingSimulate(steps, 200)
	ruinProb := 1.0
	for _, st := range steps {
		ruinProb *= (1 - st.ExactWinProb)
	}

	dilution := prizeDilution(draws, balls, positional)
	conclusion := fmt.Sprintf("倍投 %d 注 × %d 倍 × 至多 %d 步：单轮最大投入 ¥%.0f，连败触顶概率 %.2f%%；"+
		"每轮精确期望净额 ¥%.2f（仅固定奖 ¥%.2f），凯利 f*=%.1f —— 加码只放大成本与方差，不改善期望。",
		baseTickets, multiplier, maxSteps, cumCost, ruinProb*100,
		roundExpPayout-roundExpCost, roundFixedPayout-roundExpCost, kelly)
	if dilution.Applicable {
		conclusion += fmt.Sprintf(" 生日号（全 ≤31）组合占比 %.1f%%，对应简化碰撞倍数 ×%.2f，规避它不改中奖率，只降低分奖人数。",
			dilution.AllBirthdayCombosShare*100, dilution.RelativeCollisionMult)
	}

	return &BettingLabResult{
		LotteryCode: req.LotteryCode,
		LotteryName: lotteryNameOf(req.LotteryCode),
		BaseTickets: baseTickets, Multiplier: multiplier, MaxSteps: maxSteps,
		Rounds: len(sorted) - start,
		SingleTicketAnyProb: round(pAny, 6),
		SingleTicketExpected: round(expPayout, 4),
		SingleTicketFixedExpect: round(fixedPayout, 4),
		SingleTicketExpectedNet: round(expNet, 4),
		Kelly: kelly, Steps: steps,
		MaxRoundCost: round(cumCost, 2),
		RuinProb: round(ruinProb, 6),
		RoundExpectedCost: round(roundExpCost, 2),
		RoundExpectedPayout: round(roundExpPayout, 2),
		RoundExpectedNet: round(roundExpPayout-roundExpCost, 2),
		RoundNormalNet: round(roundFixedPayout-roundExpCost, 2),
		Historical: hist,
		Simulation: sim,
		Dilution: dilution,
		Conclusion: conclusion,
		Note: "倍投各步票组按确定性去重覆盖生成，期级中奖概率由 ExactTheoryOf 精确计算；" +
			"仿真以「给定中奖时的条件期望奖金」注入，不含头奖厚尾，因此只用于展示资金曲线跨度与连败风险。" +
			"生日号碰撞倍数基于「多数玩家偏好 ≤31 号且均匀分布于该集合」的简化假设，非精确人群统计。",
	}, nil
}

func bettingSimulate(steps []MartingaleStep, paths int) BettingSimulation {
	rng := newVerifyRNG(verifySeed("betting-sim", "v1"))
	nets := make([]float64, 0, paths)
	for p := 0; p < paths; p++ {
		net := 0.0
		for _, st := range steps {
			if rng.next() < st.ExactWinProb {
				net += st.NetIfWin
				break
			}
			if st.Step == len(steps) {
				net -= st.CumulativeCost
			}
		}
		nets = append(nets, net)
	}
	sort.Float64s(nets)
	quant := func(q float64) float64 {
		i := int(math.Floor(q * float64(len(nets)-1)))
		return round(nets[i], 2)
	}
	return BettingSimulation{Paths: paths, NetP05: quant(0.05), NetP50: quant(0.5), NetP95: quant(0.95)}
}

func prizeDilution(draws []model.Draw, balls []model.BallSpec, positional bool) PrizeDilution {
	main := balls[0]
	N := main.Max - main.Min + 1
	birthday := 31
	if N < birthday {
		birthday = N
	}
	share := float64(combInt(birthday, main.Count)) / float64(combInt(N, main.Count))
	observed, total := 0, 0
	for _, d := range draws {
		gs := groupsOfDraw(d, balls, positional)
		if len(gs) == 0 {
			continue
		}
		total++
		allBirthday := true
		for _, v := range gs[0] {
			if v-main.Min+1 > birthday {
				allBirthday = false
				break
			}
		}
		if allBirthday {
			observed++
		}
	}
	note := "生日号集合取主球位前 31 个号码（1–31）；相对碰撞倍数 = 1 / 全生日号组合占比，" +
		"表示若大量玩家集中在该集合，中头奖时分奖人数的相对放大，不改变任何中奖概率。"
	if positional {
		return PrizeDilution{Applicable: false, Note: "位选型每位 0–9，生日号规避不适用"}
	}
	return PrizeDilution{
		Applicable: true,
		MainPool: N, MainPick: main.Count, BirthdayPool: birthday,
		AllBirthdayCombosShare: round(share, 6),
		ObservedBirthdayRate:   round(float64(observed)/float64(maxInt(total, 1)), 4),
		ObservedRounds:         total,
		RelativeCollisionMult:  round(1/maxFloat(share, 1e-9), 2),
		Note:                   note,
	}
}

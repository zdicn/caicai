package stats

import (
	"fmt"
	"math"
	"sort"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// 追号回本审计（追号 = 亏损后加注，直到中奖或资金耗尽）。
//
// 与倍投审计（betting.go 逐阶独立评估）互补：这里直接回答彩民最关心的问题——
// 「只追 N 级、目标是在中奖时把前面累计亏损全部回本，最少要中多大的奖？」
//
// 数学事实：追号不能改变期望（每注期望奖金恒定），加码只是把「小概率大回本」换成
// 「大概率小额回本但有概率资金断崖」；追得越长，回本所需奖金越高、触及头奖才有
// 意义的概率越低，连败触顶概率趋近 1-(1-p)^m。

type ChaseStep struct {
	Step           int     `json:"step"`
	Multiplier     float64 `json:"multiplier"`      // 倍增系数累计倍数，如 1,2,4,8...
	Stake          float64 `json:"stake"`           // 本步投入（元）
	CumulativeCost float64 `json:"cumulative_cost"` // 本步后累计投入（元）
	ReachProb      float64 `json:"reach_prob"`      // 到达该步的概率（前期均未中奖）
	HitProb        float64 `json:"hit_prob"`        // 该步中奖（至少一注任一奖级）的精确概率
	StopProb       float64 `json:"stop_prob"`       // 恰在该步中奖停下的概率
	BreakevenRank  int     `json:"breakeven_rank"`  // 本步中奖需达到的最差奖级（rank 越小越好），0=已回本
	BreakevenName  string  `json:"breakeven_name"`
	BreakevenAmount float64 `json:"breakeven_amount"` // 该奖级金额（固定奖精确 / 浮动奖参考）
	RecoveryProb   float64 `json:"recovery_prob"`   // 该步骤中奖且能回本的概率（中奖等级 <= 盈亏平衡等级的精确概率）
}

type ChaseKillStep struct {
	Step  int `json:"step"`
	Prob  float64 `json:"prob"`
}

type ChaseLabResult struct {
	LotteryCode      string       `json:"lottery_code"`
	LotteryName      string       `json:"lottery_name"`
	Mode             string       `json:"mode"`              // "single" | "compound"
	StakePerStep     float64      `json:"stake_per_step"`    // 第 1 步投入（元）
	Multiplier       float64      `json:"multiplier"`        // 每步倍增系数
	Steps            int          `json:"steps"`             // 追号级数
	SingleTicketHit  float64      `json:"single_ticket_hit"` // 单注任意奖精确概率
	TotalCost        float64      `json:"total_cost"`        // 追满全部级数总投入
	RuinProb         float64      `json:"ruin_prob"`         // 追满全部级数仍未中奖的概率（资金触顶）
	OneHitRecoverProb float64     `json:"one_hit_recover_prob"` // 一键回本：任意步骤中奖即可回本的概率上界（=1-RuinProb，不含奖金不足覆盖）
	ExpectedCost     float64      `json:"expected_cost"`     // 每轮期望投入
	ExpectedPayout   float64      `json:"expected_payout"`   // 每轮期望奖金（含浮动参考）
	ExpectedNet      float64      `json:"expected_net"`      // 每轮期望净额（应为负）
	Kelly            float64      `json:"kelly"`             // 凯利值（负期望下为 0）
	StepTable        []ChaseStep  `json:"step_table"`
	KillSteps        []ChaseKillStep `json:"kill_steps"`     // 触发「回本必须中头奖及以上」的步骤
	Conclusion       string       `json:"conclusion"`
	Note             string       `json:"note"`
}

// prizeLevelName 按开奖日期适用版本取指定奖级名称。
func prizeLevelName(code, date string, rank int) string {
	if levels, ok := coverLevelsOn(code, date); ok {
		for _, lv := range levels {
			if lv.Rank == rank {
				return lv.Name
			}
		}
	}
	return fmt.Sprintf("%d等奖", rank)
}

// ChaseLab 追号回本审计：只追 steps 级，每步在前一步投入基础上乘以 multiplier，
// 一旦中奖即停止。以「中奖奖金 >= 累计投入（回本）」反推每一步所需的最差奖级。
func ChaseLab(draws []model.Draw, balls []model.BallSpec, req StatsRequest,
	ticketsPerStep int, multiplier float64, steps int) (*ChaseLabResult, error) {
	if len(balls) == 0 {
		return nil, fmt.Errorf("球位定义为空")
	}
	if ticketsPerStep < 1 {
		ticketsPerStep = 1
	}
	if ticketsPerStep > 200 {
		ticketsPerStep = 200
	}
	if multiplier < 1 {
		multiplier = 2
	}
	if multiplier > 4 {
		multiplier = 4
	}
	if steps < 1 {
		steps = 6
	}
	if steps > 12 {
		steps = 12
	}
	positional := auditIsPositional(balls)
	date := ""
	if len(draws) > 0 {
		sorted := append([]model.Draw(nil), draws...)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].DrawDate != sorted[j].DrawDate {
				return sorted[i].DrawDate < sorted[j].DrawDate
			}
			return sorted[i].Issue < sorted[j].Issue
		})
		date = sorted[len(sorted)-1].DrawDate
	}
	rule := func(m, e int) (string, int) {
		name, rank, _, _ := lottery.JudgeOn(req.LotteryCode, date, m, e)
		return name, rank
	}
	rankProbs := singleRankProbs(req.LotteryCode, balls, positional, rule)
	if len(rankProbs) == 0 {
		return nil, fmt.Errorf("彩种 %s 无有效奖级概率", req.LotteryCode)
	}
	pAny := 0.0
	for _, p := range rankProbs {
		pAny += p
	}
	ranks := make([]int, 0, len(rankProbs))
	for r := range rankProbs {
		ranks = append(ranks, r)
	}
	// 按奖级奖金从低到高排序（回本门槛按奖金跨越累计投入判定，而不是按固定奖 rank）
	sort.Slice(ranks, func(i, j int) bool {
		ai, _ := lottery.PayoutOn(req.LotteryCode, date, ranks[i])
		aj, _ := lottery.PayoutOn(req.LotteryCode, date, ranks[j])
		if ai != aj {
			return ai < aj
		}
		return ranks[i] > ranks[j]
	})
	// 奖级金额 + 浮动标记
	amount := map[int]float64{}
	floating := map[int]bool{}
	for _, r := range ranks {
		amt, fl := lottery.PayoutOn(req.LotteryCode, date, r)
		amount[r] = amt
		floating[r] = fl
	}
	// 单注命中奖金 >= 本奖级奖金（金额序下不差于本奖级）的累计概率
	cumBetter := map[int]float64{}
	acc := 0.0
	for _, r := range ranks {
		acc += rankProbs[r]
		cumBetter[r] = acc
	}
	_ = cumBetter

	// 每步固定投入：ticketsPerStep 注单式或 1 张同注数复式（此处按同注数单式口径，
	// 因复式展开后的注级概率与注数相同；chase 关注金额而非组号结构）。
	baseTickets := ticketsPerStep
	baseCost := float64(baseTickets) * TicketPrice

	stepTable := make([]ChaseStep, 0, steps)
	cum := 0.0
	reach := 1.0
	expCost, expPayout := 0.0, 0.0
	killSteps := make([]ChaseKillStep, 0)
	for s := 1; s <= steps; s++ {
		mult := math.Pow(multiplier, float64(s-1))
		stake := baseCost * mult
		cum += stake
		// 该步中奖率：至少一注中任意奖的精确概率（多注按独立近似，单注时精确）
		hit := 1 - math.Pow(1-pAny, float64(baseTickets)*mult)
		stop := reach * hit
		expCost += reach * stake
		// 该步期望奖金（含参考浮动）
		stepPayout := 0.0
		for _, r := range ranks {
			stepPayout += float64(ticketsPerStep)*mult*rankProbs[r]*amount[r]
		}
		expPayout += reach * stepPayout
		// 回本所需最差奖级：找累计中奖奖金 >= cum 的最差奖级（rank 越大越差）
		// 简化：单注中一注该奖级即回本
		needRank := 0
		needAmt := 0.0
		needName := ""
		for _, r := range ranks {
			if amount[r] >= cum {
				needRank = r
				needAmt = amount[r]
				needName = prizeLevelName(req.LotteryCode, date, r)
				break
			}
		}
		// 若一注奖金不足（如头奖参考也不够），则需多注合计；退化到头奖
		if needRank == 0 {
			needRank = ranks[len(ranks)-1]
			needAmt = amount[needRank]
			needName = prizeLevelName(req.LotteryCode, date, needRank)
		}
		// 回收概率：该步中奖且「单注奖金金额 >= 累计投入」的概率。
		// 由于 ranks 已按奖金升序，needRank 之前的奖级都是金额不足以回本的，不能直接
		// 用前缀和；按金额重新累加所有 >= amount[needRank] 的奖级（即累计命中金额）。
		recovery := 0.0
		for _, r := range ranks {
			if amount[r] >= amount[needRank] {
				recovery += rankProbs[r]
			}
		}
		stepTable = append(stepTable, ChaseStep{
			Step: s, Multiplier: mult, Stake: round(stake, 2), CumulativeCost: round(cum, 2),
			ReachProb: round(reach, 6), HitProb: round(hit, 6), StopProb: round(stop, 6),
			BreakevenRank: needRank, BreakevenName: needName, BreakevenAmount: needAmt,
			RecoveryProb: round(recovery, 6),
		})
		if floating[needRank] {
			killSteps = append(killSteps, ChaseKillStep{Step: s, Prob: round(reach, 6)})
		}
		reach *= 1 - hit
	}
	ruin := reach
	net := expPayout - expCost
	kelly := 0.0
	if net > 0 {
		kelly = net / expCost
	}
	res := &ChaseLabResult{
		LotteryCode: req.LotteryCode, Mode: "single",
		StakePerStep: round(baseCost, 2), Multiplier: multiplier, Steps: steps,
		SingleTicketHit: round(pAny, 8), TotalCost: round(cum, 2),
		RuinProb: round(ruin, 6), OneHitRecoverProb: round(1-ruin, 6),
		ExpectedCost: round(expCost, 2), ExpectedPayout: round(expPayout, 2),
		ExpectedNet: round(net, 2), Kelly: round(kelly, 6),
		StepTable: stepTable, KillSteps: killSteps,
	}
	// 结论
	last := stepTable[len(stepTable)-1]
	res.Conclusion = fmt.Sprintf(
		"追 %d 级总投入 ¥%.0f，全部追满仍未中奖（资金触顶）概率 %.2f%%；第 %d 级单注回本需达到「%s」（¥%.0f，参考值）。"+
			"每轮期望净额 ¥%.2f，凯利 f*=%.1f。追号不改变负期望，只把风险从「小奖少」换成「断崖面大」。",
		steps, cum, ruin*100, last.Step, last.BreakevenName, last.BreakevenAmount, net, kelly*100)
	res.Note = "回本等级按「单注命中该奖级即可覆盖累计投入」反推；浮动奖（一/二等奖等）金额为官方参考值，实际由奖池与中奖注数决定。" +
		"多注同买时中奖率按独立近似；单注时与官方精确中奖概率一致。"
	return res, nil
}

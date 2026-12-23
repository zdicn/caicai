package stats

import (
	"caipiao/internal/lottery"
	"caipiao/internal/model"
	"caipiao/internal/strategy"
)

// GeneratePicksForCutoff 由「数据截止期号 + 策略配置」确定性生成组号。
// 留样核验与前瞻台账共用本函数，保证冻结方案与回测同源、可独立复算。
func GeneratePicksForCutoff(code string, balls []model.BallSpec, cutoffIssue string, cfg strategy.Config) [][][]int {
	cfg = cfg.Normalize()
	rng := newVerifyRNG(verifySeed(code, cfg.Strategy, cutoffIssue))
	return generateVerifyPicksWithConfig(rng, balls, balls[0].Count == 1, cfg.PickCount, cfg)
}

// PickEvaluation 一组冻结单式对某期真实开奖的结算结果。
// 前瞻台账与留样核验共用同一套奖级判定与精确理论计算，避免口径漂移。
type PickEvaluation struct {
	Won             bool    `json:"won"`
	BestRank        int     `json:"best_rank"`
	BestPrize       string  `json:"best_prize"`
	WinTickets      int     `json:"win_tickets"`
	HitCount        int     `json:"hit_count"`
	Cost            int64   `json:"cost"`
	Payout          float64 `json:"payout"`
	FloatingPayout  float64 `json:"floating_payout"`
	ExactWinProb    float64 `json:"exact_win_prob"`
	IndependentProb float64 `json:"independent_prob"`
}

// EvaluatePicks 按当期生效的官方奖级版本，对已冻结的组号做逐注结算。
func EvaluatePicks(code, date string, balls []model.BallSpec, picks [][][]int, actual model.Draw) (PickEvaluation, error) {
	positional := balls[0].Count == 1
	rule := func(m, e int) (string, int) {
		name, rank, _, _ := lottery.JudgeOn(code, date, m, e)
		return name, rank
	}
	groups := groupsOfDraw(actual, balls, positional)
	ev := PickEvaluation{Cost: int64(len(picks)) * int64(TicketPrice)}
	for _, g := range picks {
		mh, eh := hitCounts(g, groups, positional)
		ev.HitCount += mh + eh
		prize, rank := rule(mh, eh)
		if rank > 0 {
			ev.WinTickets++
			payout, floating := lottery.PayoutOn(code, date, rank)
			ev.Payout += payout
			if floating {
				ev.FloatingPayout += payout
			}
			if ev.BestRank == 0 || rank < ev.BestRank {
				ev.BestRank = rank
				ev.BestPrize = prize
			}
		}
	}
	ev.Won = ev.BestRank > 0
	if th, err := ExactTheoryOf(code, date, balls, picks, rule); err == nil {
		ev.ExactWinProb = th.ExactRoundWinProb
		ev.IndependentProb = th.IndependentRoundWinProb
	}
	return ev, nil
}

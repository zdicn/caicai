package stats

import "caipiao/internal/model"

// CompoundRoundStat 单期内某档复式的核验结果
type CompoundRoundStat struct {
	Key            string  `json:"key"`
	Name           string  `json:"name"`
	Combos         int64   `json:"combos"`
	Cost           int64   `json:"cost"`            // 本期投入
	Payout         float64 `json:"payout"`          // 本期奖金（浮动奖按参考值）
	FloatingPayout float64 `json:"floating_payout"` // 其中浮动奖参考奖金
	WinTickets     int     `json:"win_tickets"`     // 本期中奖注数（可 >1）
	BestPrize      string  `json:"best_prize"`
	BestRank       int     `json:"best_rank"`
	Won            bool    `json:"won"` // 本期至少中一注
	Jackpot        bool    `json:"jackpot"`
}

// CompoundVerifyTier 复式档位在连续 N 期留样核验中的汇总
type CompoundVerifyTier struct {
	Key                    string  `json:"key"`
	Name                   string  `json:"name"`
	Combos                 int64   `json:"combos"`
	CostPerDraw            int64   `json:"cost_per_draw"`
	TotalTickets           int64   `json:"total_tickets"`
	WinTickets             int64   `json:"win_tickets"`
	HitRate                float64 `json:"hit_rate"`                 // 中奖注数 / 总注数
	WonRounds              int     `json:"won_rounds"`               // 至少中一注的期数
	RoundWinRate           float64 `json:"round_win_rate"`           // 期级中奖率
	JackpotRounds          int     `json:"jackpot_rounds"`
	TheoreticalAnyProb     float64 `json:"theoretical_any_prob"`     // 精确理论期级中奖率
	TheoreticalJackpotProb float64 `json:"theoretical_jackpot_prob"` // 精确理论头奖概率
	TotalCost              int64   `json:"total_cost"`              // 累计投入
	TotalPayout            float64 `json:"total_payout"`            // 累计奖金
	FloatingPayout         float64 `json:"floating_payout"`         // 其中浮动奖参考奖金
	ActualROI              float64 `json:"actual_roi"`              // 实测回报率
	FixedROI               float64 `json:"fixed_roi"`               // 理论固定奖回报率
	ReferenceROI           float64 `json:"reference_roi"`           // 理论含浮动参考回报率
	ExpectedPayout         float64 `json:"expected_payout"`         // 理论期望奖金合计
}

// compoundPool 按给定号池长度均匀抽样（确定性 PRNG，不含未来信息）
func compoundPool(rng *verifyRNG, spec model.BallSpec, m int) []int {
	n := spec.Max - spec.Min + 1
	if n <= 0 {
		return nil
	}
	if m > n {
		m = n
	}
	if m <= 0 {
		return nil
	}
	pool := make([]int, n)
	for i := range pool {
		pool[i] = spec.Min + i
	}
	// 部分 Fisher-Yates：只洗前 m 位
	for i := 0; i < m; i++ {
		j := i + rng.intn(n-i)
		pool[i], pool[j] = pool[j], pool[i]
	}
	out := append([]int(nil), pool[:m]...)
	// 保持升序，便于阅读与核对
	for i := 1; i < len(out); i++ {
		for k := i; k > 0 && out[k] < out[k-1]; k-- {
			out[k], out[k-1] = out[k-1], out[k]
		}
	}
	return out
}

// evalCompoundTier 枚举复式覆盖的全部组合，按当期真实开奖逐注核验
func evalCompoundTier(code string, rng *verifyRNG, balls []model.BallSpec, tier CompoundTier, actual [][]int, positional bool, rule prizeFunc) CompoundRoundStat {
	st := CompoundRoundStat{Key: tier.Key, Name: tier.Name, Combos: tier.Combos, Cost: tier.Cost}
	pools := make([][]int, len(balls))
	for i, b := range balls {
		pools[i] = compoundPool(rng, b, tier.PoolSizes[i])
	}

	ticket := make([][]int, len(balls))
	var enum func(pos int)
	enum = func(pos int) {
		if pos == len(balls) {
			// ticket 各球位内部已升序；按位型与各球位独立，直接判定
			cp := make([][]int, len(ticket))
			for i, g := range ticket {
				cp[i] = append([]int(nil), g...)
			}
			mh, eh := hitCounts(cp, actual, positional)
			_, rank := rule(mh, eh)
			if rank > 0 {
				st.WinTickets++
				payout, floating := payoutOfRank(code, rank)
				st.Payout += payout
				if floating {
					st.FloatingPayout += payout
				}
				if st.BestRank == 0 || rank < st.BestRank {
					st.BestRank = rank
					st.BestPrize = prizeNameOf(rank, rule)
				}
				if rank == 1 {
					st.Jackpot = true
				}
			}
			return
		}
		b := balls[pos]
		k := b.Count
		if positional {
			for _, n := range pools[pos] {
				ticket[pos] = []int{n}
				enum(pos + 1)
			}
			return
		}
		// 从 pools[pos] 中取 k 个的组合递归
		var comb func(start int, left int, cur []int)
		comb = func(start int, left int, cur []int) {
			if left == 0 {
				ticket[pos] = append([]int(nil), cur...)
				enum(pos + 1)
				return
			}
			for i := start; i <= len(pools[pos])-left; i++ {
				comb(i+1, left-1, append(cur, pools[pos][i]))
			}
		}
		comb(0, minInt(k, len(pools[pos])), nil)
	}
	enum(0)
	st.Won = st.WinTickets > 0
	return st
}

// prizeNameOf 通过探针反查奖级名（避免重复维护奖级文案）
func prizeNameOf(rank int, rule prizeFunc) string {
	for m := 0; m <= 8; m++ {
		for e := 0; e <= 3; e++ {
			if name, r := rule(m, e); r == rank {
				return name
			}
		}
	}
	return ""
}

// newCompoundVerify 初始化复式留样汇总（含精确理论概率）
func newCompoundVerify(odds *CompoundOddsResult) []CompoundVerifyTier {
	out := make([]CompoundVerifyTier, 0, len(odds.Tiers))
	for _, t := range odds.Tiers {
		out = append(out, CompoundVerifyTier{
			Key:                    t.Key,
			Name:                   t.Name,
			Combos:                 t.Combos,
			CostPerDraw:            t.Cost,
			TheoreticalAnyProb:     t.AnyPrizeProb,
			TheoreticalJackpotProb: t.JackpotProb,
			FixedROI:               t.FixedROI,
			ReferenceROI:           t.ReferenceROI,
			ExpectedPayout:         t.ExpectedPayout,
		})
	}
	return out
}

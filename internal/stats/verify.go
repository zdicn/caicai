package stats

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
	"caipiao/internal/strategy"
)

// Verify 前向留样核验：连续 N 期，每期仅用当期之前的开奖数据生成 5 注组号，
// 再用当期真实开奖核验，并给出与同口径纯随机 5 注的对照。
//
// 这是「留样检验」而非预测：每期的信息集严格截断在该期开奖之前，不使用任何未来数据。
type VerifyResult struct {
	LotteryCode   string               `json:"lottery_code"`
	LotteryName   string               `json:"lottery_name"`
	Window        string               `json:"window"`
	Strategy      string               `json:"strategy"`
	StrategyCfg   strategy.Config      `json:"strategy_config"`
	PickCount     int                  `json:"pick_count"`
	Rounds        int                  `json:"rounds"`
	TotalDraws    int                  `json:"total_draws"`
	From          string               `json:"from"`
	To            string               `json:"to"`
	PrizeRule     string               `json:"prize_rule"`
	PrizeVersions map[string]int       `json:"prize_versions"` // 各奖级版本覆盖期数（按开奖日期）
	PrizeApprox   bool                 `json:"prize_approx"`   // 是否含早于已建模版本的近似结算
	Inference     InferenceResult      `json:"inference"`      // 稳健统计推断（Wilson / McNemar / 区块 Bootstrap）
	Summary       VerifySummary        `json:"summary"`
	Periods       []VerifyRound        `json:"periods"`
	Compound      []CompoundVerifyTier `json:"compound,omitempty"`
}

type VerifySummary struct {
	TotalPicks              int            `json:"total_picks"`
	WonPicks                int            `json:"won_picks"`
	WonRounds               int            `json:"won_rounds"`
	HitRate                 float64        `json:"hit_rate"`       // 中奖注数 / 总注数
	RoundWinRate            float64        `json:"round_win_rate"` // 至少一注中奖的期数 / 期数
	JackpotRounds           int            `json:"jackpot_rounds"` // 中头奖的期数
	BestHit                 int            `json:"best_hit"`
	AvgHit                  float64        `json:"avg_hit"`
	ExpectedPerPick         float64        `json:"expected_per_pick"`
	RandomAvgHit            float64        `json:"random_avg_hit"`
	RandomHitRate           float64        `json:"random_hit_rate"`
	RandomWonRounds         int            `json:"random_won_rounds"`
	RandomRoundWinRate      float64        `json:"random_round_win_rate"`
	ExactRoundWinProb       float64        `json:"exact_round_win_prob"`        // 结构感知精确理论期级中奖概率均值
	ExactRandomRoundWinProb float64        `json:"exact_random_round_win_prob"` // 同注数均匀随机的精确理论概率均值
	IndependentRoundWinProb float64        `json:"independent_round_win_prob"`  // 忽略注间相关的独立对照 1-(1-p)^n
	StructureGain           float64        `json:"structure_gain"`              // 负相关带来的期级覆盖增益
	ExactExpectedWins       float64        `json:"exact_expected_wins"`         // 精确理论期望中奖期数
	ExactTheoryZ            float64        `json:"exact_theory_z"`              // 实测中奖期数相对精确理论的 z 值
	ExactTheoryP            float64        `json:"exact_theory_p"`              // 泊松二项精确双侧检验 p 值
	ExactApproximate        bool           `json:"exact_approximate"`           // 是否含蒙特卡洛近似轮次（注数过多时）
	HitDiff                 float64        `json:"hit_diff"`                    // 平均每注命中数差（推荐 − 随机）
	HitZ                    float64        `json:"hit_z"`                       // 配对期差值的 z 值
	PrizeCounts             map[string]int `json:"prize_counts"`
	TotalCost               int64          `json:"total_cost"`      // 每期注数 × rounds × 每注价格
	TotalPayout             float64        `json:"total_payout"`    // 实测奖金合计（浮动奖按参考值计）
	FloatingPayout          float64        `json:"floating_payout"` // 其中来自浮动奖参考值的奖金
	ActualROI               float64        `json:"actual_roi"`      // 实测回报率 = 实测奖金 ÷ 投入
	FixedROI                float64        `json:"fixed_roi"`       // 理论固定奖回报率（精确）
	ReferenceROI            float64        `json:"reference_roi"`   // 理论含浮动参考回报率
}

type VerifyRound struct {
	Index          int                 `json:"index"`
	Issue          string              `json:"issue"`
	Date           string              `json:"date"`
	TrainDraws     int                 `json:"train_draws"`
	Actual         [][]int             `json:"actual"`
	Picks          []VerifyPick        `json:"picks"`
	BestHit        int                 `json:"best_hit"`
	BestPrize      string              `json:"best_prize"`
	Won            bool                `json:"won"`
	RandomHits     float64             `json:"random_hits"`        // 本轮 5 注随机基线合计命中数
	RandomWon      bool                `json:"random_won"`         // 本轮随机基线是否至少中一注
	ExactWinProb   float64             `json:"exact_win_prob"`     // 本轮号码结构在均匀开奖下的精确中奖概率
	Cost           int64               `json:"cost"`               // 本轮 5 注投入
	Payout         float64             `json:"payout"`             // 本轮实测奖金
	FloatingPayout float64             `json:"floating_payout"`    // 其中浮动奖参考奖金
	Compound       []CompoundRoundStat `json:"compound,omitempty"` // 同期小复式/大复式核验
}

type VerifyPick struct {
	Groups   [][]int `json:"groups"`
	MainHit  int     `json:"main_hit"`
	ExtraHit int     `json:"extra_hit"`
	Hit      int     `json:"hit"`
	Prize    string  `json:"prize"`
	Rank     int     `json:"rank"`
	Payout   float64 `json:"payout"`   // 按官方奖级奖金计入（浮动奖取参考值）
	Floating bool    `json:"floating"` // 是否浮动奖
}

// mulberry32 确定性 PRNG（与前端 recommend.ts 同算法）
type verifyRNG struct{ s uint32 }

func newVerifyRNG(seed uint32) *verifyRNG { return &verifyRNG{s: seed} }

func (p *verifyRNG) next() float64 {
	p.s += 0x6D2B79F5
	t := p.s
	t = (t ^ (t >> 15)) * (t | 1)
	t ^= t + ((t ^ (t >> 7)) * (t | 61))
	return float64((t^(t>>14))>>0) / 4294967296.0
}

func (p *verifyRNG) intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(p.next() * float64(n))
}

func verifySeed(parts ...string) uint32 {
	h := fnv.New64a()
	for _, s := range parts {
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte("|"))
	}
	return uint32(h.Sum64())
}

// Verify 执行前向留样核验（默认从统计区间末尾连续取 rounds 期）。
func Verify(draws []model.Draw, balls []model.BallSpec, req StatsRequest, rounds int) (*VerifyResult, error) {
	return VerifyFrom(draws, balls, req, rounds, "")
}

// VerifyFrom 从 fromDate（YYYY-MM-DD，含当日）起连续留样 rounds 期。
// fromDate 为空时等价于 Verify（从末尾取）。每期历史严格截断在当期之前。
func VerifyFrom(draws []model.Draw, balls []model.BallSpec, req StatsRequest, rounds int, fromDate string) (*VerifyResult, error) {
	return VerifyWithConfig(draws, balls, req, rounds, fromDate, strategy.Default())
}

// VerifyWithConfig 按指定策略参数执行前向留样核验。
// 策略参数只影响组号生成，不改变奖级判定、赔率、复式档位与统计口径。
func VerifyWithConfig(draws []model.Draw, balls []model.BallSpec, req StatsRequest, rounds int, fromDate string, cfg strategy.Config) (*VerifyResult, error) {
	cfg = cfg.Normalize()
	if len(draws) == 0 || len(balls) == 0 {
		return nil, fmt.Errorf("无有效开奖记录或球位定义")
	}
	if rounds <= 0 {
		rounds = 30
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

	start := 0
	end := len(sorted)
	if fromDate != "" {
		start = sort.Search(len(sorted), func(i int) bool { return sorted[i].DrawDate >= fromDate })
		if start >= len(sorted) {
			return nil, fmt.Errorf("起始日期 %s 之后无开奖记录", fromDate)
		}
		end = start + rounds
		if end > len(sorted) {
			end = len(sorted)
		}
		rounds = end - start
		if rounds < 1 {
			return nil, fmt.Errorf("起始日期 %s 之后开奖期数不足", fromDate)
		}
	} else {
		if rounds >= len(sorted) {
			rounds = len(sorted) - 1
		}
		if rounds <= 0 {
			return nil, fmt.Errorf("开奖期数不足，无法留样核验（至少需要 2 期）")
		}
		start = len(sorted) - rounds
		end = len(sorted)
	}
	positional := auditIsPositional(balls)
	ruleDesc, _, _ := lottery.RuleDescOn(req.LotteryCode, sorted[end-1].DrawDate)

	res := &VerifyResult{
		LotteryCode:   req.LotteryCode,
		Window:        req.Window,
		Strategy:      cfg.Strategy,
		StrategyCfg:   cfg,
		PickCount:     cfg.PickCount,
		Rounds:        rounds,
		TotalDraws:    len(sorted),
		From:          sorted[start].DrawDate,
		To:            sorted[end-1].DrawDate,
		PrizeRule:     ruleDesc,
		PrizeVersions: map[string]int{},
		Periods:       make([]VerifyRound, 0, rounds),
		Summary:       VerifySummary{PrizeCounts: map[string]int{}},
	}

	odds, oddsErr := CompoundOdds(req.LotteryCode, "", balls)
	var compSummary []CompoundVerifyTier
	if oddsErr == nil {
		compSummary = newCompoundVerify(odds)
		res.Compound = compSummary
	}

	var pairDiffs []float64
	exactPs, randExactPs, indepPs := []float64{}, []float64{}, []float64{}
	sExactApprox := false
	expectedPerPeriod := 0.0
	for _, spec := range balls {
		N := spec.Max - spec.Min + 1
		if N > 0 {
			expectedPerPeriod += float64(spec.Count) * float64(spec.Count) / float64(N)
		}
	}

	randWonPicks, randTotalHits, recTotalHits := 0, 0, 0
	roundWins, randWins := make([]bool, 0, rounds), make([]bool, 0, rounds)
	for i := start; i < end; i++ {
		history := sorted[:i] // 严格不含当期，杜绝未来信息泄漏
		drawDate := sorted[i].DrawDate
		_, ver, approx := lottery.RuleDescOn(req.LotteryCode, drawDate)
		res.PrizeVersions[ver]++
		if approx {
			res.PrizeApprox = true
		}
		rule := func(m, e int) (string, int) {
			name, rank, _, _ := lottery.JudgeOn(req.LotteryCode, drawDate, m, e)
			return name, rank
		}
		actual := groupsOfDraw(sorted[i], balls, positional)
		seedIssue := sorted[i].Issue
		if len(history) > 0 {
			seedIssue = history[len(history)-1].Issue
		}
		picks := GeneratePicksForCutoff(req.LotteryCode, balls, seedIssue, cfg)

		vr := VerifyRound{
			Index:      i - start + 1,
			Issue:      sorted[i].Issue,
			Date:       sorted[i].DrawDate,
			TrainDraws: len(history),
			Actual:     actual,
			Picks:      make([]VerifyPick, 0, cfg.PickCount),
			Cost:       int64(len(picks)) * int64(TicketPrice),
		}
		bestRank := 0
		for _, g := range picks {
			mh, eh := hitCounts(g, actual, positional)
			prize, rank := rule(mh, eh)
			payout, floating := lottery.PayoutOn(req.LotteryCode, drawDate, rank)
			vp := VerifyPick{
				Groups:   g,
				MainHit:  mh,
				ExtraHit: eh,
				Hit:      mh + eh,
				Prize:    prize,
				Rank:     rank,
				Payout:   payout,
				Floating: floating,
			}
			vr.Picks = append(vr.Picks, vp)
			vr.Payout += payout
			if floating {
				vr.FloatingPayout += payout
			}
			recTotalHits += vp.Hit
			if vp.Hit > res.Summary.BestHit {
				res.Summary.BestHit = vp.Hit
			}
			if vp.Hit > vr.BestHit {
				vr.BestHit = vp.Hit
			}
			if rank > 0 {
				res.Summary.WonPicks++
				res.Summary.PrizeCounts[prize]++
			}
			if rank > 0 && (bestRank == 0 || rank < bestRank) {
				bestRank = rank
				vr.BestPrize = prize
			}
		}
		vr.Won = bestRank > 0
		if th, err := ExactTheoryOf(req.LotteryCode, drawDate, balls, picks, rule); err == nil {
			vr.ExactWinProb = th.ExactRoundWinProb
			exactPs = append(exactPs, th.ExactRoundWinProb)
			indepPs = append(indepPs, th.IndependentRoundWinProb)
			if th.Approximate {
				sExactApprox = true
			}
		}
		roundWins = append(roundWins, vr.Won)
		if vr.Won {
			res.Summary.WonRounds++
		}
		if bestRank == 1 {
			res.Summary.JackpotRounds++
		}

		// 同口径随机基线：同样注数、同开奖期，仅号码由均匀随机抽取
		randRNG := newVerifyRNG(verifySeed(req.LotteryCode, "random", sorted[i].Issue))
		randPicks := generateRandomPicks(randRNG, balls, cfg.PickCount)
		randSum := 0
		randBestRank := 0
		for _, g := range randPicks {
			rmh, reh := hitCounts(g, actual, positional)
			randSum += rmh + reh
			if _, rank := rule(rmh, reh); rank > 0 {
				randWonPicks++
				if randBestRank == 0 || rank < randBestRank {
					randBestRank = rank
				}
			}
		}
		vr.RandomHits = float64(randSum)
		vr.RandomWon = randBestRank > 0
		if th, err := ExactTheoryOf(req.LotteryCode, drawDate, balls, randPicks, rule); err == nil {
			randExactPs = append(randExactPs, th.ExactRoundWinProb)
		}
		randWins = append(randWins, vr.RandomWon)
		if vr.RandomWon {
			res.Summary.RandomWonRounds++
		}
		randTotalHits += randSum
		pairDiffs = append(pairDiffs, float64(sumHits(vr.Picks))-vr.RandomHits)

		// 同期小复式 / 大复式核验：号池由 history 期号确定性均匀抽样，严格无未来信息
		if oddsErr == nil {
			for ti, tier := range odds.Tiers {
				crng := newVerifyRNG(verifySeed(req.LotteryCode, "compound-"+tier.Key, seedIssue))
				cs := evalCompoundTier(req.LotteryCode, drawDate, crng, balls, tier, actual, positional)
				vr.Compound = append(vr.Compound, cs)
				compSummary[ti].TotalTickets += tier.Combos
				compSummary[ti].WinTickets += int64(cs.WinTickets)
				compSummary[ti].TotalCost += cs.Cost
				compSummary[ti].TotalPayout += cs.Payout
				compSummary[ti].FloatingPayout += cs.FloatingPayout
				if cs.Won {
					compSummary[ti].WonRounds++
				}
				if cs.Jackpot {
					compSummary[ti].JackpotRounds++
				}
			}
		}
		res.Periods = append(res.Periods, vr)
	}

	if len(res.PrizeVersions) > 1 {
		res.PrizeRule = "【跨奖级版本，逐期按开奖日期结算】" + res.PrizeRule
	}
	if res.PrizeApprox {
		res.PrizeRule += "【含早于 2019-02-20 的大乐透近似结算】"
	}

	s := &res.Summary
	s.TotalPicks = rounds * cfg.PickCount
	s.AvgHit = round(float64(recTotalHits)/float64(s.TotalPicks), 3)
	s.HitRate = round(float64(s.WonPicks)/float64(s.TotalPicks), 4)
	s.RoundWinRate = round(float64(s.WonRounds)/float64(rounds), 4)
	s.RandomAvgHit = round(float64(randTotalHits)/float64(s.TotalPicks), 3)
	s.RandomHitRate = round(float64(randWonPicks)/float64(s.TotalPicks), 4)
	s.RandomRoundWinRate = round(float64(s.RandomWonRounds)/float64(rounds), 4)
	s.ExpectedPerPick = round(expectedPerPeriod, 3)
	s.HitDiff = round(s.AvgHit-s.RandomAvgHit, 3)
	s.HitZ = round(pairZ(pairDiffs), 3)
	if len(exactPs) == rounds {
		mean, randMean, indepMean, variance := 0.0, 0.0, 0.0, 0.0
		for _, p := range exactPs {
			mean += p
			variance += p * (1 - p)
		}
		mean /= float64(rounds)
		for _, p := range indepPs {
			indepMean += p
		}
		indepMean /= float64(rounds)
		if len(randExactPs) > 0 {
			for _, p := range randExactPs {
				randMean += p
			}
			randMean /= float64(len(randExactPs))
		}
		s.ExactRoundWinProb = round(mean, 4)
		s.ExactRandomRoundWinProb = round(randMean, 4)
		s.IndependentRoundWinProb = round(indepMean, 4)
		s.StructureGain = round(mean-indepMean, 4)
		s.ExactExpectedWins = round(mean*float64(rounds), 2)
		if variance > 0 {
			s.ExactTheoryZ = round((float64(s.WonRounds)-s.ExactExpectedWins)/math.Sqrt(variance), 3)
		}
		s.ExactTheoryP = poissonBinomialP(exactPs, s.WonRounds)
		s.ExactApproximate = sExactApprox
	}
	res.Inference = ComputeInference(roundWins, randWins, pairDiffs,
		inferenceSeed(req.LotteryCode, cfg.Strategy, res.From, res.To, fmt.Sprintf("%d", rounds)))
	if s.ExactTheoryP > 0 {
		res.Inference.ExactTheoryP = s.ExactTheoryP
		res.Inference.ExactTheoryExpected = s.ExactExpectedWins
		switch {
		case s.ExactTheoryP < 0.05 && float64(s.WonRounds) > s.ExactExpectedWins:
			res.Inference.ExactTheoryVerdict = fmt.Sprintf("实测 %.0f 期显著高于结构感知精确理论期望 %.1f 期（泊松二项精确双侧 p=%.4f）；超出部分需更长独立前瞻样本复核，不能据此认定下期可预测",
				float64(s.WonRounds), s.ExactExpectedWins, s.ExactTheoryP)
		case s.ExactTheoryP < 0.05:
			res.Inference.ExactTheoryVerdict = fmt.Sprintf("实测 %.0f 期显著低于结构感知精确理论期望 %.1f 期（p=%.4f），建议检查分散/去重策略",
				float64(s.WonRounds), s.ExactExpectedWins, s.ExactTheoryP)
		default:
			res.Inference.ExactTheoryVerdict = fmt.Sprintf("实测 %.0f 期与结构感知精确理论期望 %.1f 期一致（泊松二项精确双侧 p=%.4f）：期级优势由注间负相关的组合几何完全解释，非号码命中率提升",
				float64(s.WonRounds), s.ExactExpectedWins, s.ExactTheoryP)
		}
		res.Inference.Verdict += " " + res.Inference.ExactTheoryVerdict
	}
	// 成本与回报率汇总（复式各档同理）
	s.TotalCost = int64(rounds) * int64(cfg.PickCount) * int64(TicketPrice)
	for _, p := range res.Periods {
		s.TotalPayout += p.Payout
		s.FloatingPayout += p.FloatingPayout
	}
	s.TotalPayout = round(s.TotalPayout, 2)
	s.FloatingPayout = round(s.FloatingPayout, 2)
	s.ActualROI = round(s.TotalPayout/float64(maxInt64(1, s.TotalCost)), 6)
	if oddsErr == nil && odds.Payout != nil {
		s.FixedROI = odds.Payout.FixedROI
		s.ReferenceROI = odds.Payout.ReferenceROI
	}
	for i := range compSummary {
		c := &compSummary[i]
		if c.TotalTickets > 0 {
			c.HitRate = round(float64(c.WinTickets)/float64(c.TotalTickets), 4)
		}
		c.RoundWinRate = round(float64(c.WonRounds)/float64(rounds), 4)
		c.TotalPayout = round(c.TotalPayout, 2)
		c.FloatingPayout = round(c.FloatingPayout, 2)
		c.ActualROI = round(c.TotalPayout/float64(maxInt64(1, c.TotalCost)), 6)
	}
	return res, nil
}

func sumHits(picks []VerifyPick) int {
	t := 0
	for _, p := range picks {
		t += p.Hit
	}
	return t
}

func pairZ(diffs []float64) float64 {
	n := len(diffs)
	if n < 2 {
		return 0
	}
	mean := 0.0
	for _, d := range diffs {
		mean += d
	}
	mean /= float64(n)
	variance := 0.0
	for _, d := range diffs {
		variance += (d - mean) * (d - mean)
	}
	variance /= float64(n - 1)
	if variance <= 0 {
		return 0
	}
	return mean / math.Sqrt(variance/float64(n))
}

// groupsOfDraw 将一期开奖拆成按球位分组的号码（顺序与 balls 对应）
func groupsOfDraw(d model.Draw, balls []model.BallSpec, positional bool) [][]int {
	out := make([][]int, 0, len(balls))
	if positional {
		nums, err := parseIntList(d.Numbers)
		for i := range balls {
			if err != nil || i >= len(nums) {
				out = append(out, nil)
			} else {
				out = append(out, []int{nums[i]})
			}
		}
		return out
	}
	nums, err := parseIntList(d.Numbers)
	if err != nil {
		nums = nil
	}
	out = append(out, nums)
	for i := 1; i < len(balls); i++ {
		out = append(out, positionNumbers(d, i, balls))
	}
	return out
}

// hitCounts 计算主球位命中数与其余球位命中数
func hitCounts(pick, actual [][]int, positional bool) (int, int) {
	mainHit, extraHit := 0, 0
	if positional {
		for i := 0; i < len(pick) && i < len(actual); i++ {
			if len(pick[i]) > 0 && len(actual[i]) > 0 && pick[i][0] == actual[i][0] {
				mainHit++
			}
		}
		return mainHit, 0
	}
	if len(pick) > 0 && len(actual) > 0 {
		mainHit = setHits(pick[0], actual[0])
	}
	for i := 1; i < len(pick) && i < len(actual); i++ {
		extraHit += setHits(pick[i], actual[i])
	}
	return mainHit, extraHit
}

func setHits(a, b []int) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	set := make(map[int]bool, len(b))
	for _, n := range b {
		set[n] = true
	}
	c := 0
	for _, n := range a {
		if set[n] {
			c++
		}
	}
	return c
}

type prizeFunc func(mainHit, extraHit int) (string, int)

// prizeRuleOf 官方奖级判定委托给领域包 lottery 的声明式奖级表。
func prizeRuleOf(code string, _ []model.BallSpec) (prizeFunc, string) {
	return func(m, e int) (string, int) { return lottery.Judge(code, m, e) }, lottery.RuleDesc(code)
}

// distinctExtraCands 为 n 注生成副球位号码：跨注尽量不重复，注内保证无重复。
func distinctExtraCands(rng *verifyRNG, balls []model.BallSpec, n int) [][][]int {
	out := make([][][]int, n)
	for idx := range out {
		out[idx] = make([][]int, len(balls))
	}
	for j := 1; j < len(balls); j++ {
		spec := balls[j]
		N := spec.Max - spec.Min + 1
		if N <= 0 || spec.Count <= 0 {
			continue
		}
		pool := make([]int, N)
		for i := range pool {
			pool[i] = spec.Min + i
		}
		for i := N - 1; i > 0; i-- {
			k := rng.intn(i + 1)
			pool[i], pool[k] = pool[k], pool[i]
		}
		k := spec.Count
		if k > N {
			k = N
		}
		for idx := 0; idx < n; idx++ {
			g := make([]int, 0, k)
			for t := 0; t < k; t++ {
				g = append(g, pool[(idx*k+t)%N])
			}
			seen := make(map[int]bool, k)
			for _, v := range g {
				seen[v] = true
			}
			for t := 0; len(g) < k && t < N; t++ {
				if !seen[pool[t]] {
					g = append(g, pool[t])
					seen[pool[t]] = true
				}
			}
			sort.Ints(g)
			out[idx][j] = g
		}
	}
	return out
}

// independentExtraCands 副球位跨注独立均匀抽样（关闭去重时的对照组）
func independentExtraCands(rng *verifyRNG, balls []model.BallSpec, n int) [][][]int {
	out := make([][][]int, n)
	for idx := range out {
		out[idx] = make([][]int, len(balls))
		for j := 1; j < len(balls); j++ {
			out[idx][j] = sampleWithoutReplacement(rng, balls[j].Min, balls[j].Max, balls[j].Count)
			sort.Ints(out[idx][j])
		}
	}
	return out
}

// generateRandomPicks 生成 n 注纯均匀随机单式
func generateRandomPicks(rng *verifyRNG, balls []model.BallSpec, n int) [][][]int {
	out := make([][][]int, 0, n)
	for i := 0; i < n; i++ {
		g := make([][]int, len(balls))
		for j, spec := range balls {
			g[j] = sampleWithoutReplacement(rng, spec.Min, spec.Max, spec.Count)
			sort.Ints(g[j])
		}
		out = append(out, g)
	}
	return out
}

func sampleWithoutReplacement(rng *verifyRNG, min, max, count int) []int {
	N := max - min + 1
	if N <= 0 || count <= 0 {
		return nil
	}
	if count > N {
		count = N
	}
	pool := make([]int, N)
	for i := 0; i < N; i++ {
		pool[i] = min + i
	}
	for i := 0; i < count; i++ {
		j := i + rng.intn(N-i)
		pool[i], pool[j] = pool[j], pool[i]
	}
	return append([]int(nil), pool[:count]...)
}

// generateVerifyPicks 用默认理论均衡策略生成 n 注单式（仅依赖球位配置，不使用未来开奖）
func generateVerifyPicks(rng *verifyRNG, balls []model.BallSpec, positional bool, n int) [][][]int {
	return generateVerifyPicksWithConfig(rng, balls, positional, n, strategy.Default())
}

// generateVerifyPicksWithConfig 按策略参数生成 n 注单式
func generateVerifyPicksWithConfig(rng *verifyRNG, balls []model.BallSpec, positional bool, n int, cfg strategy.Config) [][][]int {
	if positional {
		return generatePositionalPicksWithConfig(rng, balls, n, cfg)
	}
	return generateSelectionPicksWithConfig(rng, balls, n, cfg)
}

type verifyCandidate struct {
	groups [][]int
	score  float64
}

// generateSelectionPicksWithConfig 选号型：和值按 σ 分档、跨度与奇偶/大小落在典型域，贪心提升 n 注并集覆盖
func generateSelectionPicksWithConfig(rng *verifyRNG, balls []model.BallSpec, n int, cfg strategy.Config) [][][]int {
	spec := balls[0]
	N := spec.Max - spec.Min + 1
	k := spec.Count
	mu := float64(k) * float64(spec.Min+spec.Max) / 2.0
	sigma := math.Sqrt(float64(k*(N-k)*(N+1)) / 12.0)
	spanMu, spanLo, spanHi := spanBoundsQuantile(N, k, cfg.SpanQuantileLo, cfg.SpanQuantileHi)
	mid := (spec.Min + spec.Max) / 2
	oddP := oddProbability(spec.Min, spec.Max)
	bigP := bigProbability(spec.Min, spec.Max)
	corr := 1.0
	if N > 1 {
		corr = float64(N-k) / float64(N-1)
	}
	oddMu := float64(k) * oddP
	oddSigma := math.Sqrt(float64(k)*oddP*(1-oddP)*corr) * cfg.HyperSigma
	bigMu := float64(k) * bigP
	bigSigma := math.Sqrt(float64(k)*bigP*(1-bigP)*corr) * cfg.HyperSigma
	effSigma := math.Max(1, sigma*cfg.SumSigma)

	zs := make([]float64, n)
	if n == 1 {
		zs[0] = 0
	} else {
		for i := 0; i < n; i++ {
			zs[i] = -cfg.TargetSpread + 2*cfg.TargetSpread*float64(i)/float64(n-1)
		}
	}
	cands := make([][]verifyCandidate, n)
	for idx, z := range zs {
		target := mu + z*sigma*cfg.SumSigma
		pool := make([]verifyCandidate, 0, cfg.PoolKeep)
		for t := 0; t < cfg.CandidateCount; t++ {
			main := sampleWithoutReplacement(rng, spec.Min, spec.Max, k)
			sort.Ints(main)
			sum, odd, big := 0, 0, 0
			for _, v := range main {
				sum += v
				if v%2 == 1 {
					odd++
				}
				if v > mid {
					big++
				}
			}
			span := main[len(main)-1] - main[0]
			penalty := 0.0
			if float64(span) < spanLo || float64(span) > spanHi {
				penalty += 0.6 + math.Abs(float64(span)-spanMu)/math.Max(1, spanHi-spanLo)
			}
			if oddSigma > 0 && math.Abs(float64(odd)-oddMu) > oddSigma {
				penalty += 0.35
			}
			if bigSigma > 0 && math.Abs(float64(big)-bigMu) > bigSigma {
				penalty += 0.35
			}
			score := math.Abs(float64(sum)-target)/effSigma + penalty
			pool = append(pool, verifyCandidate{groups: [][]int{main}, score: score})
		}
		sort.Slice(pool, func(i, j int) bool { return pool[i].score < pool[j].score })
		if len(pool) > cfg.PoolKeep {
			pool = pool[:cfg.PoolKeep]
		}
		cands[idx] = pool
	}
	// 副球位去重分散：跨注尽量覆盖不同蓝球/后区/特别号。
	// 期望中奖注数由每注边际分布决定、与相关性无关（注级不变），
	// 但负相关会提高「至少一注中奖」的期级概率（可由组合数学精确证明）。
	var extraCands [][][]int
	if cfg.DistinctExtra {
		extraCands = distinctExtraCands(rng, balls, n)
	} else {
		extraCands = independentExtraCands(rng, balls, n)
	}
	picked := make([][][]int, 0, n)
	used := map[int]bool{}
	// 主球位增益按默认基准 3.0 归一化，保证默认参数与前版口径逐字节一致
	mainGainFactor := cfg.DiverseWeightMain / 3.0
	for idx := 0; idx < n; idx++ {
		best, bestGain := 0, math.Inf(-1)
		for c, cand := range cands[idx] {
			gain := 0.0
			for _, v := range cand.groups[0] {
				if !used[v] {
					gain++
				}
			}
			metric := gain*mainGainFactor - cand.score*cfg.ShapePenalty
			if metric > bestGain {
				bestGain = metric
				best = c
			}
		}
		g := make([][]int, len(balls))
		g[0] = append([]int(nil), cands[idx][best].groups[0]...)
		for j := 1; j < len(balls); j++ {
			g[j] = append([]int(nil), extraCands[idx][j]...)
		}
		for _, v := range g[0] {
			used[v] = true
		}
		picked = append(picked, g)
	}
	return picked
}

// generatePositionalPicks 位选型默认参数入口
func generatePositionalPicks(rng *verifyRNG, balls []model.BallSpec, n int) [][][]int {
	return generatePositionalPicksWithConfig(rng, balls, n, strategy.Default())
}

// generatePositionalPicksWithConfig 位选型：按和值目标跨度分档按位独立取号，尽量同列不重复
func generatePositionalPicksWithConfig(rng *verifyRNG, balls []model.BallSpec, n int, cfg strategy.Config) [][][]int {
	L := len(balls)
	N := balls[0].Max - balls[0].Min + 1
	sigma := math.Sqrt(float64(L*(N-L)*(N+1)) / 12.0)
	mean := 0.0
	for _, b := range balls {
		mean += float64(b.Min+b.Max) / 2.0
	}
	used := make([]map[int]bool, L)
	for i := range used {
		used[i] = map[int]bool{}
	}
	out := make([][][]int, 0, n)
	for i := 0; i < n; i++ {
		z := 0.0
		if n > 1 {
			z = -cfg.TargetSpread/2 + cfg.TargetSpread*float64(i)/float64(n-1)
		}
		target := mean + z*sigma
		best := make([]int, L)
		bestDiff := math.Inf(1)
		for t := 0; t < 80; t++ {
			cand := make([]int, L)
			sum := 0
			for j, b := range balls {
				v := b.Min + rng.intn(b.Max-b.Min+1)
				for tries := 0; tries < 12 && used[j][v] && t < 60; tries++ {
					v = b.Min + rng.intn(b.Max-b.Min+1)
				}
				cand[j] = v
				sum += v
			}
			diff := math.Abs(float64(sum) - target)
			if diff < bestDiff {
				bestDiff = diff
				best = cand
				if diff == 0 {
					break
				}
			}
		}
		g := make([][]int, L)
		for j, v := range best {
			g[j] = []int{v}
			used[j][v] = true
		}
		out = append(out, g)
	}
	return out
}

func oddProbability(min, max int) float64 {
	if max < min {
		return 0
	}
	total := max - min + 1
	odd := 0
	for v := min; v <= max; v++ {
		if v%2 == 1 {
			odd++
		}
	}
	return float64(odd) / float64(total)
}

func bigProbability(min, max int) float64 {
	if max < min {
		return 0
	}
	mid := (min + max) / 2
	return float64(max-mid) / float64(max-min+1)
}

// spanBounds 由精确跨度分布求均值与默认 P10/P90 边界
func spanBounds(N, k int) (float64, float64, float64) {
	return spanBoundsQuantile(N, k, 0.10, 0.90)
}

// spanBoundsQuantile 由精确跨度分布 P(span=s)∝(N-s)C(s-1,k-2) 求均值与指定分位边界
func spanBoundsQuantile(N, k int, loQ, hiQ float64) (float64, float64, float64) {
	if k < 2 || N < k {
		return 0, 0, float64(N)
	}
	weights := make([]float64, N+1)
	total, mean := 0.0, 0.0
	for s := k - 1; s <= N-1; s++ {
		w := float64(N-s) * comboFloat(s-1, k-2)
		weights[s] = w
		total += w
		mean += float64(s) * w
	}
	if total <= 0 {
		return 0, 0, float64(N)
	}
	mean /= total
	cum, lo, hi := 0.0, float64(k-1), float64(N-1)
	for s := k - 1; s <= N-1; s++ {
		cum += weights[s] / total
		if lo == float64(k-1) && cum >= loQ {
			lo = float64(s)
		}
		if cum >= hiQ {
			hi = float64(s)
			break
		}
	}
	return mean, lo, hi
}

func comboFloat(n, k int) float64 {
	if k < 0 || k > n {
		return 0
	}
	if k > n-k {
		k = n - k
	}
	v := 1.0
	for i := 1; i <= k; i++ {
		v = v * float64(n-k+i) / float64(i)
	}
	return v
}

package stats

import (
	"fmt"
	"math"
	"sort"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
	"caipiao/internal/strategy"
)

// 社区策略对撞机：把社区常见的选号信号（热号、追冷、遗漏回补、χ² 偏离、
// 重号/邻号/斜连、和值通道、尾数、一阶马尔可夫、多策略投票）统一到同一套
// 严格前向留样 + 精确理论基线下竞技，检验「信号」是否真的改变可证概率。
//
// 设计约束：
//   - 每轮只读取 sorted[:i]，与生产前瞻台账同口径，杜绝未来信息；
//   - 所有信号策略共用同一副球位去重序列与主球位分散覆盖逻辑，仅主球位权重不同，
//     从而把「选号信号」与「组合几何」严格分离；
//   - 对照理论均衡策略（生产算法）与纯随机策略（关闭副球位去重）；
//   - 逐期用 ExactTheoryOf 求精确零假设，用泊松二项双侧检验 + BH-FDR 校正。

type CommunityMethod struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Family  string `json:"family"`
	Note    string `json:"note"`
	PosOnly bool   `json:"positional_only,omitempty"` // 仅位选型适用
	SelOnly bool   `json:"selection_only,omitempty"`  // 仅选号型适用
}

// CommunityMethods 社区收集的策略清单（含两个基线）
func CommunityMethods() []CommunityMethod {
	return []CommunityMethod{
		{ID: "theory", Name: "理论均衡（生产算法）", Family: "基线", Note: "精确典型域 + 副球位去重，当前生产默认方案"},
		{ID: "random_dedup", Name: "均匀随机 + 副球位去重", Family: "基线", Note: "只保留组合几何，不引入任何历史信号"},
		{ID: "random_plain", Name: "纯均匀随机", Family: "基线", Note: "关闭副球位去重，用于量化去重的结构增益"},
		{ID: "hot", Name: "追热号", Family: "走势图", Note: "近 30 期高频加权（热手谬误）"},
		{ID: "cold", Name: "追冷号", Family: "走势图", Note: "近 30 期低频加权（冷号回补）"},
		{ID: "omission", Name: "遗漏回补", Family: "走势图", Note: "当前遗漏 / 平均遗漏加权（赌徒谬误）"},
		{ID: "deviation", Name: "χ² 偏离反转", Family: "统计", Note: "按实际与理论偏离度反向加权"},
		{ID: "repeat", Name: "重号 / 邻号 / 斜连", Family: "社区关系码", Note: "重叠码 + ±1 边码 + 上上期邻号三权重"},
		{ID: "sum_channel", Name: "和值均线通道", Family: "股票框架", Note: "候选票和值须落入近期 MA±0.7σ", SelOnly: true},
		{ID: "tail", Name: "尾数两级选号", Family: "走势图", Note: "先按近 30 期尾数频率选尾，再在尾内取号", SelOnly: true},
		{ID: "markov", Name: "一阶马尔可夫", Family: "序列", Note: "按 P(出现|上期状态) 相对似然加权"},
		{ID: "ensemble", Name: "多策略投票集成", Family: "集成", Note: "热号/遗漏/关系码/尾数权重归一后融合"},
	}
}

type CommunityStrategyRow struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Family            string    `json:"family"`
	Note              string    `json:"note"`
	RoundWins         int       `json:"round_wins"`
	Rounds            int       `json:"rounds"`
	RoundWinRate      float64   `json:"round_win_rate"`
	WilsonCI          [2]float64 `json:"wilson_ci"`
	ExactWinProb      float64   `json:"exact_win_prob"`       // 逐期精确理论概率均值
	ExactExpectedWins float64   `json:"exact_expected_wins"`  // 泊松二项精确期望中奖期数
	ExactP            float64   `json:"exact_p"`              // 精确双侧 p 值
	ExactBH           float64   `json:"exact_bh"`             // BH-FDR 校正后 p
	ExactSignificant  bool      `json:"exact_significant"`
	TicketWinRate     float64   `json:"ticket_win_rate"`      // 注级中奖率
	AvgHitPerTicket   float64   `json:"avg_hit_per_ticket"`
	Cost              float64   `json:"cost"`
	Payout            float64   `json:"payout"`
	FloatingPayout    float64   `json:"floating_payout"`
	ROI               float64   `json:"roi"`
	NormalROI         float64   `json:"normal_roi"`           // 剔除浮动奖后的常态 ROI
	StructureGain     float64   `json:"structure_gain"`       // 相对独立注对照的期级覆盖增益
	McNemarVsRandomP  float64   `json:"mcnemar_vs_random_p"`  // 与理论均衡策略的期级配对检验
	McNemarBH         float64   `json:"mcnemar_bh"`
}

type CommunityLeakage struct {
	HonestRoundWinRate float64 `json:"honest_round_win_rate"`
	LeakedRoundWinRate float64 `json:"leaked_round_win_rate"`
	InflationPP        float64 `json:"inflation_pp"`
	Note               string  `json:"note"`
}

type CommunityLabResult struct {
	LotteryCode string                 `json:"lottery_code"`
	LotteryName string                 `json:"lottery_name"`
	Rounds      int                    `json:"rounds"`
	From        string                 `json:"from"`
	To          string                 `json:"to"`
	PickCount   int                    `json:"pick_count"`
	Lookback    int                    `json:"lookback"`
	PrizeRule   string                 `json:"prize_rule"`
	Strategies  []CommunityStrategyRow `json:"strategies"`
	Leakage     CommunityLeakage       `json:"leakage"`
	Conclusion  string                 `json:"conclusion"`
	Note        string                 `json:"note"`
}

// CommunityLab 运行社区策略对撞实验。
func CommunityLab(draws []model.Draw, balls []model.BallSpec, req StatsRequest, rounds int, fromDate string, pickCount int) (*CommunityLabResult, error) {
	if len(draws) == 0 || len(balls) == 0 {
		return nil, fmt.Errorf("无有效开奖记录或球位定义")
	}
	if rounds <= 0 {
		rounds = 60
	}
	if rounds > 150 {
		rounds = 150
	}
	if pickCount < 1 {
		pickCount = 5
	}
	if pickCount > 16 {
		pickCount = 16
	}
	lookback := 30

	sorted := append([]model.Draw(nil), draws...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].DrawDate != sorted[j].DrawDate {
			return sorted[i].DrawDate < sorted[j].DrawDate
		}
		return sorted[i].Issue < sorted[j].Issue
	})
	start, end := verifyRange(sorted, rounds, fromDate)
	rounds = end - start
	positional := auditIsPositional(balls)
	methods := CommunityMethods()
	active := make([]CommunityMethod, 0, len(methods))
	for _, m := range methods {
		if (m.SelOnly && positional) || (m.PosOnly && !positional) {
			continue
		}
		active = append(active, m)
	}
	rows := make([]CommunityStrategyRow, len(active))
	for i, m := range active {
		rows[i] = CommunityStrategyRow{ID: m.ID, Name: m.Name, Family: m.Family, Note: m.Note, Rounds: rounds}
	}
	idxOf := map[string]int{}
	for i, m := range active {
		idxOf[m.ID] = i
	}

	// 累计器
	cost := make([]float64, len(active))
	payout := make([]float64, len(active))
	floating := make([]float64, len(active))
	ticketWins := make([]int, len(active))
	ticketTotal := make([]int, len(active))
	hits := make([]int, len(active))
	exactPs := make([][]float64, len(active))
	winFlags := make([][]bool, len(active))
	structureGains := make([]float64, len(active))
	for i := range active {
		exactPs[i] = make([]float64, 0, rounds)
		winFlags[i] = make([]bool, 0, rounds)
	}

	cfg := strategy.Default()
	cfg.PickCount = pickCount
	_, ruleDesc, _ := lottery.RuleDescOn(req.LotteryCode, sorted[end-1].DrawDate)
	leakHonestWins := 0

	for r := start; r < end; r++ {
		history := sorted[:r]
		drawDate := sorted[r].DrawDate
		seedIssue := sorted[r].Issue
		if len(history) > 0 {
			seedIssue = history[len(history)-1].Issue
		}
		rule := func(m, e int) (string, int) {
			name, rank, _, _ := lottery.JudgeOn(req.LotteryCode, drawDate, m, e)
			return name, rank
		}
		actual := groupsOfDraw(sorted[r], balls, positional)
		histGroups := make([][][]int, len(history))
		for h, d := range history {
			histGroups[h] = groupsOfDraw(d, balls, positional)
		}
		feats := extractCommunitySignals(histGroups, balls, positional, lookback)

		for si, m := range active {
			var picks [][][]int
			switch m.ID {
			case "theory":
				picks = GeneratePicksForCutoff(req.LotteryCode, balls, seedIssue, cfg)
			case "random_dedup":
				rng := newVerifyRNG(verifySeed(req.LotteryCode, "community", m.ID, seedIssue))
				picks = communityBuildPicks(rng, balls, positional, pickCount, nil, false, 0, 0, false)
			case "random_plain":
				rng := newVerifyRNG(verifySeed(req.LotteryCode, "community", m.ID, seedIssue))
				picks = generateRandomPicks(rng, balls, pickCount)
			default:
				rng := newVerifyRNG(verifySeed(req.LotteryCode, "community", m.ID, seedIssue))
				weights := communityWeights(m.ID, feats, balls, positional)
				sumMean, sumStd := feats.sumMean, feats.sumStd
				picks = communityBuildPicks(rng, balls, positional, pickCount, weights, m.ID == "sum_channel", sumMean, sumStd, false)
			}
			if len(picks) == 0 {
				continue
			}
			th, err := ExactTheoryOf(req.LotteryCode, drawDate, balls, picks, rule)
			if err != nil {
				return nil, err
			}
			exactPs[si] = append(exactPs[si], th.ExactRoundWinProb)
			structureGains[si] += th.StructureGain
			cost[si] += float64(len(picks) * TicketPrice)
			won := false
			for _, g := range picks {
				mh, eh := hitCounts(g, actual, positional)
				_, rank := rule(mh, eh)
				ticketTotal[si]++
				hits[si] += mh + eh
				if rank > 0 {
					ticketWins[si]++
					won = true
					p, isFloating := lottery.PayoutOn(req.LotteryCode, drawDate, rank)
					payout[si] += p
					if isFloating {
						floating[si] += p
					}
				}
			}
			winFlags[si] = append(winFlags[si], won)
			if m.ID == "theory" && won {
				leakHonestWins++
			}
		}
	}

	// BH-FDR：分别对「相对精确理论」与「相对理论均衡策略的配对 McNemar」做多重校正
	theoryPS := make([]float64, len(active))
	for i := range active {
		wins := countTrue(winFlags[i])
		theoryPS[i] = ExactTheoryPValue(exactPs[i], wins)
	}
	theoryBH := auditBH(theoryPS)

	mcP := make([]float64, len(active))
	base := idxOf["theory"]
	for i := range active {
		if i == base || len(winFlags[i]) != len(winFlags[base]) {
			mcP[i] = 1
			continue
		}
		b, c := 0, 0
		for t := range winFlags[i] {
			if winFlags[i][t] && !winFlags[base][t] {
				b++
			} else if !winFlags[i][t] && winFlags[base][t] {
				c++
			}
		}
		mcP[i] = mcnemarExactP(b, c)
	}
	mcBH := auditBH(mcP)

	for i := range active {
		row := &rows[i]
		wins := countTrue(winFlags[i])
		row.RoundWins = wins
		row.RoundWinRate = round(float64(wins)/float64(rounds), 4)
		row.WilsonCI = wilsonCI(wins, rounds)
		if n := len(exactPs[i]); n > 0 {
			sum := 0.0
			for _, p := range exactPs[i] {
				sum += p
			}
			row.ExactWinProb = round(sum/float64(n), 4)
			row.ExactExpectedWins = round(sum, 2)
			row.StructureGain = round(structureGains[i]/float64(n), 4)
		}
		row.ExactP = round(theoryPS[i], 6)
		row.ExactBH = round(theoryBH[i], 6)
		row.ExactSignificant = theoryBH[i] < 0.05
		row.TicketWinRate = round(float64(ticketWins[i])/float64(maxInt(ticketTotal[i], 1)), 4)
		row.AvgHitPerTicket = round(float64(hits[i])/float64(maxInt(ticketTotal[i], 1)), 4)
		row.Cost = round(cost[i], 2)
		row.Payout = round(payout[i], 2)
		row.FloatingPayout = round(floating[i], 2)
		row.ROI = round((payout[i]-cost[i])/maxFloat(cost[i], 1), 4)
		row.NormalROI = round((payout[i]-floating[i]-cost[i])/maxFloat(cost[i], 1), 4)
		row.McNemarVsRandomP = round(mcP[i], 6)
		row.McNemarBH = round(mcBH[i], 6)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].RoundWinRate > rows[j].RoundWinRate })

	sig := 0
	for _, r := range rows {
		if r.ExactSignificant {
			sig++
		}
	}
	dedupGain := 0.0
	byID := map[string]CommunityStrategyRow{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	if rd, ok1 := byID["random_dedup"]; ok1 {
		if rp, ok2 := byID["random_plain"]; ok2 {
			dedupGain = (rd.ExactWinProb - rp.ExactWinProb) * 100
		}
	}
	conclusion := fmt.Sprintf("%d 个社区策略 × %d 期严格前向留样：BH-FDR 5%% 下 %d/%d 项偏离精确理论；"+
		"副球位去重带来约 +%.2fpp 期级覆盖增益，其余选号信号仅改变抽样路径，注级期望与每元回报恒定。",
		len(rows), rounds, sig, len(rows), dedupGain)

	return &CommunityLabResult{
		LotteryCode: req.LotteryCode,
		LotteryName: lotteryNameOf(req.LotteryCode),
		Rounds:      rounds,
		From:        sorted[start].DrawDate,
		To:          sorted[end-1].DrawDate,
		PickCount:   pickCount,
		Lookback:    lookback,
		PrizeRule:   ruleDesc,
		Strategies:  rows,
		Leakage: CommunityLeakage{
			HonestRoundWinRate: round(float64(leakHonestWins)/float64(rounds), 4),
			LeakedRoundWinRate: 1,
			InflationPP:        round((1-float64(leakHonestWins)/float64(rounds))*100, 2),
			Note:               "方法学对照：若回测偷看当期开奖号（前视偏差），理论均衡方案的期级中奖率可被人为抬升到 100%；生产核验与前瞻台账均严格按 draws[:i] 截断。",
		},
		Conclusion: conclusion,
		Note: "所有策略共用同一副球位去重与分散覆盖逻辑（纯均匀随机对照除外），差异仅在主球位信号。" +
			"精确理论值由 ExactTheoryOf 对每期实际生成的票组计算，零假设为均匀随机开奖；" +
			"ExactP 为泊松二项精确双侧检验，ExactBH / McNemarBH 为 BH-FDR 校正后 p 值。" +
			"热号、冷号、遗漏、关系码、马尔可夫等信号不产生预测力，历史频率描述不构成未来概率优势。",
	}, nil
}

// verifyRange 与 VerifyWithConfig 同口径确定留样起止下标
func verifyRange(sorted []model.Draw, rounds int, fromDate string) (int, int) {
	if fromDate != "" {
		start := sort.Search(len(sorted), func(i int) bool { return sorted[i].DrawDate >= fromDate })
		if start >= len(sorted) {
			return len(sorted) - 1, len(sorted)
		}
		end := start + rounds
		if end > len(sorted) {
			end = len(sorted)
		}
		return start, end
	}
	if rounds >= len(sorted) {
		rounds = len(sorted) - 1
	}
	if rounds < 1 {
		rounds = 0
	}
	return len(sorted) - rounds, len(sorted)
}

func lotteryNameOf(code string) string {
	spec, ok := lottery.ByCode(code)
	if !ok {
		return code
	}
	return spec.Name
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// communitySignals 由严格历史窗口提取社区常用特征
type communitySignals struct {
	count    []float64 // 近 lookback 期出现次数（按主球位拼接索引）
	omission []float64 // 当前遗漏
	avgGap   []float64 // 平均间隔
	deviate  []float64 // χ² 偏离反转权重
	repeat   []float64 // 重叠码 / 邻号 / 斜连权重
	tailFreq []float64 // 尾数 0..9 频率
	markov   []float64 // 一阶转移相对似然
	trans    [][4]float64 // [HH, HM, MH, MM] 转移计数
	sumMean  float64
	sumStd   float64
	total    int
}

func extractCommunitySignals(hist [][][]int, balls []model.BallSpec, positional bool, lookback int) communitySignals {
	// 建立「全局位置索引 -> (球位 j, 号码 v)」映射
	type slot struct{ j, v int }
	slots := []slot{}
	for j, b := range balls {
		for v := b.Min; v <= b.Max; v++ {
			slots = append(slots, slot{j, v})
		}
	}
	idxOf := map[slot]int{}
	for i, s := range slots {
		idxOf[s] = i
	}
	n := len(slots)
	f := communitySignals{
		count: make([]float64, n), omission: make([]float64, n),
		avgGap: make([]float64, n), deviate: make([]float64, n),
		repeat: make([]float64, n), tailFreq: make([]float64, 10),
		markov: make([]float64, n), trans: make([][4]float64, n),
	}
	lo := len(hist) - lookback
	if lo < 0 {
		lo = 0
	}
	f.total = len(hist) - lo
	if f.total == 0 {
		for i := range f.markov {
			f.markov[i] = 1
		}
		return f
	}

	lastSeen := make([]int, n)
	gapSum := make([]float64, n)
	gapCnt := make([]float64, n)
	for i := range lastSeen {
		lastSeen[i] = -1
	}
	hitFlags := make([][]bool, 0, f.total)
	sums := make([]float64, 0, f.total)
	for t, g := range hist {
		hit := make([]bool, n)
		sum := 0
		for j, vals := range g {
			for _, v := range vals {
				sum += v
				if j == 0 {
					f.tailFreq[v%10]++
				}
				if id, ok := idxOf[slot{j, v}]; ok {
					hit[id] = true
				}
			}
		}
		sums = append(sums, float64(sum))
		for i := 0; i < n; i++ {
			if hit[i] {
				f.count[i]++
				if lastSeen[i] >= 0 {
					gapSum[i] += float64(t - lastSeen[i])
					gapCnt[i]++
				}
				lastSeen[i] = t
			}
		}
		if t == f.total-1 {
			// 关系码：上期重叠码 + 上上期 ±1 邻号 + 斜连号
			for j, vals := range g {
				for _, v := range vals {
					if id, ok := idxOf[slot{j, v}]; ok {
						f.repeat[id] += 3 // 重叠码
					}
					for _, d := range []int{-1, 1} {
						if id, ok := idxOf[slot{j, v + d}]; ok {
							f.repeat[id] += 2 // 邻号（边码）
						}
					}
				}
			}
			if len(hist) >= 2 {
				for j, vals := range hist[len(hist)-2] {
					for _, v := range vals {
						for _, d := range []int{-1, 1} {
							if id, ok := idxOf[slot{j, v + d}]; ok {
								f.repeat[id] += 1 // 斜连码
							}
						}
					}
				}
			}
		}
		hitFlags = append(hitFlags, hit)
	}

	// 一阶马尔可夫：每个号按「上期出现/未出现 → 本期出现/未出现」计数，带 Laplace 平滑
	for t := 1; t < len(hitFlags); t++ {
		for i := 0; i < n; i++ {
			switch {
			case hitFlags[t-1][i] && hitFlags[t][i]:
				f.trans[i][0]++
			case hitFlags[t-1][i] && !hitFlags[t][i]:
				f.trans[i][1]++
			case !hitFlags[t-1][i] && hitFlags[t][i]:
				f.trans[i][2]++
			default:
				f.trans[i][3]++
			}
		}
	}

	for i, s := range slots {
		N := float64(balls[s.j].Max - balls[s.j].Min + 1)
		exp := float64(f.total) * float64(balls[s.j].Count) / N
		obs := f.count[i]
		om := float64(f.total - 1 - lastSeen[i])
		if lastSeen[i] < 0 {
			om = float64(f.total)
		}
		f.omission[i] = om
		if gapCnt[i] > 0 {
			f.avgGap[i] = gapSum[i] / gapCnt[i]
		} else {
			f.avgGap[i] = N / float64(balls[s.j].Count)
		}
		dev := (obs - exp) * (obs - exp) / maxFloat(exp, 1e-9)
		f.deviate[i] = dev / (obs + 1) // 偏离大且偏冷侧权重高
		if f.repeat[i] == 0 {
			f.repeat[i] = 0.2
		}
		// 马尔可夫：P(出现|上期出现) / P(出现|上期未出现)，独立过程下收敛到 1
		pHit := (f.trans[i][0] + 1) / (f.trans[i][0] + f.trans[i][1] + 2)
		pMiss := (f.trans[i][2] + 1) / (f.trans[i][2] + f.trans[i][3] + 2)
		f.markov[i] = math.Min(4, math.Max(0.25, pHit/maxFloat(pMiss, 1e-9)))
	}

	mean, variance := 0.0, 0.0
	for _, s := range sums {
		mean += s
	}
	mean /= float64(len(sums))
	for _, s := range sums {
		variance += (s - mean) * (s - mean)
	}
	f.sumMean = mean
	f.sumStd = math.Sqrt(variance / float64(len(sums)))
	return f
}

// communityWeights 按策略生成各位置候选号的权重
func communityWeights(id string, f communitySignals, balls []model.BallSpec, positional bool) []float64 {
	n := len(f.count)
	w := make([]float64, n)
	idx := 0
	for _, b := range balls {
		for v := b.Min; v <= b.Max; v++ {
			switch id {
			case "hot":
				w[idx] = 0.5 + f.count[idx]
			case "cold":
				w[idx] = 1 / (1 + f.count[idx])
			case "omission":
				w[idx] = 0.2 + f.omission[idx]/(f.avgGap[idx]+1)
			case "deviation":
				w[idx] = 0.3 + f.deviate[idx]
			case "repeat":
				w[idx] = f.repeat[idx]
			case "tail":
				w[idx] = 0.2 + f.tailFreq[v%10]/float64(maxInt(f.total, 1))
			case "markov":
				w[idx] = f.markov[idx]
			case "ensemble":
				hot := (0.5 + f.count[idx]) / (0.5 + float64(f.total))
				cold := 1 / (1 + f.count[idx])
				om := f.omission[idx] / (f.avgGap[idx] + 1)
				rep := f.repeat[idx] / 3
				tail := 0.2 + f.tailFreq[v%10]/float64(maxInt(f.total, 1))
				w[idx] = (hot + cold + om + rep + tail) / 5
			default:
				w[idx] = 1
			}
			idx++
		}
	}
	return w
}

// communityBuildPicks 生成 n 注：信号策略先按权重抽候选票，再做主球位分散覆盖选择；
// 副球位统一去重（dedup=true 时）。
func communityBuildPicks(rng *verifyRNG, balls []model.BallSpec, positional bool, n int, weights []float64,
	sumChannel bool, sumMean, sumStd float64, _ bool) [][][]int {
	extras := distinctExtraCands(rng, balls, n)
	out := make([][][]int, 0, n)
	covered := map[int]bool{}
	for i := 0; i < n; i++ {
		best := []int(nil)
		bestGain := -1
		for attempt := 0; attempt < 8; attempt++ {
			main := communityMainSample(rng, balls, positional, weights)
			if sumChannel && sumStd > 0 {
				s := 0
				for _, v := range main {
					s += v
				}
				if float64(s) < sumMean-0.7*sumStd || float64(s) > sumMean+0.7*sumStd {
					continue
				}
			}
			gain := 0
			for _, v := range main {
				if !covered[v] {
					gain++
				}
			}
			if gain > bestGain {
				bestGain = gain
				best = main
			}
		}
		if best == nil {
			best = communityMainSample(rng, balls, positional, weights)
		}
		for _, v := range best {
			covered[v] = true
		}
		g := make([][]int, len(balls))
		g[0] = best
		for j := 1; j < len(balls); j++ {
			g[j] = extras[i][j]
		}
		out = append(out, g)
	}
	return out
}

// communityMainSample 按权重不放回抽取主球位号码（位选型按各位置独立抽 1 个）
func communityMainSample(rng *verifyRNG, balls []model.BallSpec, positional bool, weights []float64) []int {
	if positional {
		out := make([]int, 0, len(balls))
		offset := 0
		for _, b := range balls {
			N := b.Max - b.Min + 1
			w := make([]float64, N)
			if weights == nil {
				for t := range w {
					w[t] = 1
				}
			} else {
				copy(w, weights[offset:offset+N])
			}
			total := 0.0
			for t := 0; t < N; t++ {
				total += w[t]
			}
			pick := rng.intn(N)
			if total > 0 {
				x := rng.next() * total
				acc := 0.0
				pick = N - 1
				for t := 0; t < N; t++ {
					acc += w[t]
					if x < acc {
						pick = t
						break
					}
				}
			}
			out = append(out, b.Min+pick)
			offset += N
		}
		return out
	}
	main := balls[0]
	N := main.Max - main.Min + 1
	w := make([]float64, N)
	if weights == nil {
		for i := range w {
			w[i] = 1
		}
	} else {
		copy(w, weights[:N])
	}
	chosen := make([]int, 0, main.Count)
	for t := 0; t < main.Count; t++ {
		total := 0.0
		for i := 0; i < N; i++ {
			total += w[i]
		}
		pick := -1
		if total <= 0 {
			for i := 0; i < N; i++ {
				if w[i] > 0 {
					pick = i
					break
				}
			}
		} else {
			x := rng.next() * total
			acc := 0.0
			for i := 0; i < N; i++ {
				acc += w[i]
				if x < acc {
					pick = i
					break
				}
			}
		}
		if pick < 0 {
			break
		}
		chosen = append(chosen, main.Min+pick)
		w[pick] = 0
	}
	sort.Ints(chosen)
	return chosen
}

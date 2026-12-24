package stats

import (
	"fmt"
	"math"
	"sort"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// 拆单结构优化器：同选号池、同注数预算，怎么拆单式中奖最多。
//
// 彩民常见问题：「我选了 10 个红球 + 3 个蓝球，是打一张复式，还是拆成 N 注单式？」
// 二者成本完全相同（注数 × 2 元），单注中奖率与每元期望回报率也完全相同（期望线性性），
// 但期级中奖率（至少中一注的概率）取决于票组结构：
//   - 复式展开注间共享大量号码 → 强正相关 → 期级中奖率低（中则同时多注中奖，不中则全不中）；
//   - 把同样注数拆成「尽量不重叠」的单式 → 注间负相关 → 期级中奖率更高。
//
// 本优化器在固定候选池（各球位选号数）与固定注数预算下，对比：
//   - compound：复式展开（取池内全部 C(m,k) 组合的前 budget 注）
//   - greedy：贪心拆单（按主球号码使用次数与副球覆盖逐注选最优）
//   - random：同池随机拆单
//   - repeat：重复同一注
//
// 概率按完整零假设精确计算：主球从全号段 N 选 k，副球从全号段独立开；
// 不依赖「开奖全落池」的条件假设，零抽样误差。

type SplitScheme struct {
	Key           string  `json:"key"`
	Name          string  `json:"name"`
	Tickets       int     `json:"tickets"`
	DistinctMain  int     `json:"distinct_main"`  // 球位主球不同组合数
	DistinctExtra int     `json:"distinct_extra"` // 球位副球不同组合数
	AnyPrizeProb  float64 `json:"any_prize_prob"` // 全号段零假设下的精确期级任意奖概率
	Note          string  `json:"note"`
}

type SplitLabResult struct {
	LotteryCode string        `json:"lottery_code"`
	PoolSizes   []int         `json:"pool_sizes"`
	PickCounts  []int         `json:"pick_counts"`
	Budget      int           `json:"budget"`
	Cost        int64         `json:"cost"`
	PoolCombos  int64         `json:"pool_combos"` // 池内可展开注数 ∏C(m_i,k_i)
	Schemes     []SplitScheme `json:"schemes"`
	BestKey     string        `json:"best_key"`
	Conclusion  string        `json:"conclusion"`
	Note        string        `json:"note"`
}

// rankOfLevel 给定 (主球命中 mh, 副球命中 eh) 返回奖级（0 未中奖）
func rankOfLevel(code, date string, mh, eh int) int {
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

func seqInts(m int) []int {
	out := make([]int, m)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

// allDrawCombinations 生成一个球位在完整零假设下的全部开奖组合（属性组合 × 号段）。
// 注意：实际开奖是全号段开（1..N），但票组选号只在「池内」。为让命中数有意义，
// 先对开奖号做「是否落入池内各位置」的归约：池内第 t 个实际号映射成池位 t，
// 池外号映射成「池外占位」（不命中任何票组号）。这样票组（池编号 0..m-1，见
// splitLabPoolPositions）与开奖归约到同一坐标系。
func allDrawCombinations(min, max, count int) [][]int {
	pool := make([]int, 0, max-min+1)
	for v := min; v <= max; v++ {
		pool = append(pool, v)
	}
	return poolCombinations(pool, count)
}

// positionMap 池内第 t 个（0-based）→ 实际号码 min+t。
// 票组在 split_lab 中用池编号 1..m 表示，故这里直接把实际号写回为 t+1。

// splitSchemeProbByPos 在完整零假设（主球全号段 N 选 k、副球全号段独立开）下
// 精确计算票组「至少一注中任意奖」的概率。
//
// 做法与 ExactTheoryOf 同源：
//  1. 枚举副球位全部开奖结果（副球位 16 选 1（ssq）→ 16 种，大乐透 12 选 2 → 66 种）；
//  2. 给定副球结果，对每注求主球最低中奖命中数阈值 t_i（由官方奖级表判定）；
//  3. 主球 P(至少一注中奖) = 1 − P(∀i: m_i < t_i)。
//     主球 P(∀i: m_i < t_i) 对选号型可用精确组合计数：按每注号码做 membership 单元分解
//     截断 DP（ExactTheoryOf 已有 noWinMainProb）。这里直接复用该 DP。
func splitSchemeProbByPos(code, date string, balls []model.BallSpec, picks [][][]int) float64 {
	if len(picks) == 0 || len(balls) == 0 {
		return 0
	}
	// 位置型：无主/副球之分，用单注概率按注数线性期望（注间相关性对位置型无意义）
	if auditIsPositional(balls) {
		rule := func(mh, eh int) (string, int) {
			name, rank, _, _ := lottery.JudgeOn(code, date, mh, eh)
			return name, rank
		}
		probs := singleRankProbs(code, balls, true, rule)
		pAny := 0.0
		for _, p := range probs {
			pAny += p
		}
		return 1 - math.Pow(1-pAny, float64(len(picks)))
	}
	if len(balls) < 2 {
		return 0
	}
	main, extra := balls[0], balls[1]
	k := main.Count
	n := len(picks)
	mainSets := make([]map[int]bool, n)
	extraSets := make([]map[int]bool, n)
	for i, t := range picks {
		if len(t) > 0 {
			mainSets[i] = intSet(t[0])
		}
		if len(t) > 1 {
			extraSets[i] = intSet(t[1])
		}
	}
	// 副球位全部开奖结果（全号段）
	extraOutcomes := allDrawCombinations(extra.Min, extra.Max, extra.Count)
	if len(extraOutcomes) == 0 {
		return 0
	}
	levels, ok := coverLevelsOn(code, date)
	if !ok {
		return 0
	}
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
	// 主球池：所有票组主球号的并集
	poolSet := map[int]bool{}
	for _, ms := range mainSets {
		for v := range ms {
			poolSet[v] = true
		}
	}
	pool := make([]int, 0, len(poolSet))
	for v := range poolSet {
		pool = append(pool, v)
	}
	sort.Ints(pool)
	mPool := len(pool)
	N := main.Max - main.Min + 1
	if mPool == 0 {
		return 0
	}
	// 主球：N 选 k 中，池内恰好开 x 个、池外开 k-x 个。
	// 给定池内开出集合 S，各注主球命中 = |S ∩ ticket_i|。
	// 注意：主球开奖的池外部分对命中无影响，故只需枚举池内开出集合 S。
	// 副球：全号段枚举（含池外号），对每注求 e_i；同一副球开奖下判定是否有注中奖。
	// 最后：P(至少一注中奖) = Σ_{x,S} P(x,S) × P(副球结果使至少一注中奖 | S)
	extraTotal := float64(len(extraOutcomes))
	win := 0.0
	den := comboFloat(N, k)
	for x := maxInt(0, k-(N-mPool)); x <= minInt(k, mPool); x++ {
		px := comboFloat(mPool, x) * comboFloat(N-mPool, k-x) / den
		if px <= 0 {
			continue
		}
		sets := poolCombinations(pool, x)
		setProb := px / float64(len(sets))
		for _, ss := range sets {
			sset := intSet(ss)
			mh := make([]int, n)
			for i := 0; i < n; i++ {
				mh[i] = setHits(mapKeys(mainSets[i]), mapKeys(sset))
			}
			winExtra := 0
			for _, de := range extraOutcomes {
				eset := intSet(de)
				for i := 0; i < n; i++ {
					eh := setHits(mapKeys(extraSets[i]), mapKeys(eset))
					if rankOf(mh[i], eh) > 0 {
						winExtra++
						break
					}
				}
			}
			win += setProb * float64(winExtra) / extraTotal
		}
	}
	return win
}

// mapPicksToActual 把池编号（1..m）票组映射到实际号码：第 t 个池内号 → min+t。
func mapPicksToActual(picks [][][]int, balls []model.BallSpec) [][][]int {
	out := make([][][]int, len(picks))
	for i, t := range picks {
		out[i] = make([][]int, len(balls))
		for j := 0; j < len(balls) && j < len(t); j++ {
			arr := make([]int, len(t[j]))
			for k, v := range t[j] {
				arr[k] = balls[j].Min + v - 1
			}
			out[i][j] = arr
		}
	}
	return out
}

// allCombinations 枚举 [min,max] 中取 count 个的全部组合（支持任意进制偏移）。
func allCombinations(min, max, count int) [][]int {
	pool := make([]int, 0, max-min+1)
	for v := min; v <= max; v++ {
		pool = append(pool, v)
	}
	return poolCombinations(pool, count)
}

func mapKeys(m map[int]bool) []int {
	if len(m) == 0 {
		return nil
	}
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// SplitLab 在固定候选池（poolSizes）与固定注数预算下，对比四种拆单结构的精确期级中奖率。
func SplitLab(code, date string, balls []model.BallSpec, poolSizes []int, budget int) (*SplitLabResult, error) {
	if len(balls) == 0 {
		return nil, errNoBalls
	}
	if auditIsPositional(balls) {
		return nil, fmt.Errorf("拆单优化仅适用于选号型彩种")
	}
	if len(poolSizes) != len(balls) {
		return nil, fmt.Errorf("选号数需与球位一一对应")
	}
	counts := make([]int, len(balls))
	for i, b := range balls {
		counts[i] = b.Count
		if poolSizes[i] < b.Count || poolSizes[i] > b.Max-b.Min+1 {
			return nil, fmt.Errorf("第 %d 个球位选号数需在 %d~%d 之间", i+1, b.Count, b.Max-b.Min+1)
		}
	}
	poolCombos := lottery.TicketCount(poolSizes, counts)
	if budget <= 0 || int64(budget) > poolCombos {
		budget = int(poolCombos)
	}
	if budget > 500 {
		budget = 500
	}
	// 控制精确枚举规模：C(m,k)×C(m1,k1) × budget ≤ 2e9 以内
	drawSize := comboFloat(balls[0].Max-balls[0].Min+1, balls[0].Count) *
		comboFloat(balls[1].Max-balls[1].Min+1, balls[1].Count)
	if drawSize*float64(budget) > 2e9 {
		return nil, fmt.Errorf("枚举规模过大（开奖组合 %.0f × 注数 %d），请减少选号数或预算", drawSize, budget)
	}

	all := expandCompoundPicks(poolSizes, counts)
	if len(all) == 0 {
		return nil, fmt.Errorf("候选池无法展开")
	}
	compound := all
	if len(compound) > budget {
		compound = compound[:budget]
	}
	// 拆单候选：从池内全部 C(m,k) 组合按「分散优先」贪心选出 budget 注，
	// 而不是只在前 budget 个组合里选——否则候选受组合枚举顺序偏差影响。
	// 候选池 = 全组合按确定率打乱后取前多倍，增加多样性。
	shuffled := append([][][]int(nil), all...)
	shufRNG := newVerifyRNG(verifySeed(code, "split-shuffle", fmt.Sprintf("%v", poolSizes)))
	for i := len(shuffled) - 1; i > 0; i-- {
		j := shufRNG.intn(i + 1)
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	}
	// 候选 = 打乱后的前 max(budget, min(len(all), budget*4)) 注
	candN := minInt(len(shuffled), budget*4)
	candidates := shuffled[:maxInt(budget, candN)]
	compound = fillToBudget(compound, budget)
	greedy := fillToBudget(greedySplit(candidates, poolSizes, countsOfPicks(candidates), budget), budget)
	rng := newVerifyRNG(verifySeed(code, "split-random", fmt.Sprintf("%v", poolSizes), fmt.Sprintf("%d", budget)))
	random := randomSplit(rng, all, poolSizes, counts, budget)
	repeat := make([][][]int, 0, budget)
	for i := 0; i < budget; i++ {
		repeat = append(repeat, all[0])
	}

	mk := func(key, name string, picks [][][]int, note string) SplitScheme {
		actual := mapPicksToActual(picks, balls)
		return SplitScheme{
			Key: key, Name: name, Tickets: len(picks),
			DistinctMain:  distinctCount(picks, 0),
			DistinctExtra: distinctCount(picks, 1),
			AnyPrizeProb:  round(splitSchemeProbByPos(code, date, balls, actual), 6),
			Note:          note,
		}
	}
	schemes := []SplitScheme{
		mk("compound", "复式展开（整组）", compound, "一张复式票，全部组合一次买齐；注间强相关"),
		mk("greedy", "贪心拆单（最大覆盖）", greedy, "按主球号码使用次数与副球覆盖逐注挑选，压低注间重叠"),
		mk("random", "同池随机拆单", random, "从池内均匀随机抽 budget 注"),
		mk("repeat", "重复同注", repeat, "同一注打满预算，注间完全相关"),
	}
	best := schemes[0]
	for _, s := range schemes[1:] {
		if s.AnyPrizeProb > best.AnyPrizeProb {
			best = s
		}
	}
	res := &SplitLabResult{
		LotteryCode: code, PoolSizes: append([]int(nil), poolSizes...), PickCounts: counts,
		Budget: budget, Cost: int64(budget) * 2, PoolCombos: poolCombos,
		BestKey: best.Key, Schemes: schemes,
	}
	res.Conclusion = fmt.Sprintf(
		"同池 %v 码、同预算 %d 注（¥%d）：复式展开期级中奖率 %.2f%%，贪心拆单 %.2f%%，同池随机 %.2f%%，重复同注 %.2f%%。"+
			"最优「%s」比整组复式高 %.2fpp。注数预算相同、单注概率与每元期望回报相同，差别只在票间相关性：拆单越分散期级中奖率越高。",
		poolSizes, budget, res.Cost,
		schemes[0].AnyPrizeProb*100, schemes[1].AnyPrizeProb*100, schemes[2].AnyPrizeProb*100, schemes[3].AnyPrizeProb*100,
		best.Name, (best.AnyPrizeProb-schemes[0].AnyPrizeProb)*100)
	res.Note = "期级中奖率按完整零假设精确枚举（主球全号段 N 选 k、副球全号段独立开），无条件假设、无抽样误差。" +
		"拆单优化只改变期级中奖率与中奖分布形状，不改变单注概率与每元期望回报。"
	return res, nil
}

// premiseProb 前提概率（开奖号全落所选号池），供前端展示参考。
func premiseProb(poolSizes, counts []int, balls []model.BallSpec) float64 {
	p := 1.0
	for i, b := range balls {
		N := b.Max - b.Min + 1
		p *= comboFloat(poolSizes[i], counts[i]) / math.Max(1, comboFloat(N, counts[i]))
	}
	return p
}

// expandCompoundPicks 给定各球位选号数，展开为全部单式票组（号码按 1..m 池内编号）。
// 支持任意球位数：先把每个球位的组合集合生成，再按笛卡尔积展开。
func expandCompoundPicks(poolSizes []int, counts []int) [][][]int {
	perPos := make([][][]int, len(poolSizes))
	for i, m := range poolSizes {
		perPos[i] = poolCombinations(seqInts(m), counts[i])
	}
	return cartesianPicks(perPos)
}

// cartesianPicks 按球位组合集合的笛卡尔积展开完整单式票。
func cartesianPicks(perPos [][][]int) [][][]int {
	var out [][][]int
	var rec func(pos int, cur [][]int)
	rec = func(pos int, cur [][]int) {
		if pos == len(perPos) {
			cp := make([][]int, len(cur))
			for i, c := range cur {
				cp[i] = append([]int(nil), c...)
			}
			out = append(out, cp)
			return
		}
		for _, c := range perPos[pos] {
			rec(pos+1, append(cur, c))
		}
	}
	rec(0, nil)
	return out
}

// greedySplit 贪心拆单：在「新增覆盖目标最多」的候选里选与已选票最大重叠最小的一注。
// 覆盖目标 = 单注中奖所依赖的「最小号码单元」：六等奖中蓝球 → 蓝球本身；
// 其余奖级 → 命中主球数（如 6+0 需 6 个 = 整注主球）。复用票组中每个「可达最小中奖组合」
// 被覆盖的计数，选新增覆盖最多者，把注间相关性压到最低。
// 这里按实际头奖组合（主球全 6 + 副球全中）与蓝球（六等奖）两类目标计数：
// 蓝球覆盖优先（因为六等奖「中蓝即中」是单注最容易命中的奖级）。
func greedySplit(all [][][]int, poolSizes []int, counts []int, budget int) [][][]int {
	used := make([]bool, len(all))
	mainCnt := map[int]int{}
	extraCnt := map[int]int{}
	out := make([][][]int, 0, budget)
	for step := 0; step < budget; step++ {
		bestIdx, bestScore := -1, math.MinInt
		for i, p := range all {
			if used[i] {
				continue
			}
			newMain := 0
			for _, v := range p[0] {
				if mainCnt[v] == 0 {
					newMain++
				}
			}
			newExtra := 0
			if len(p) > 1 {
				for _, v := range p[1] {
					if extraCnt[v] == 0 {
						newExtra++
					}
				}
			}
			// 与已选各注的主球最大重叠（越小越分散）
			maxOverlap := 0
			for _, q := range out {
				ov := 0
				if len(q) > 0 && len(p) > 0 {
					ov = setHits(q[0], p[0])
				}
				if ov > maxOverlap {
					maxOverlap = ov
				}
			}
			score := newMain*100 + newExtra*10 - maxOverlap*25
			if score > bestScore || (score == bestScore && bestIdx < 0) {
				bestScore = score
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		used[bestIdx] = true
		p := all[bestIdx]
		for _, v := range p[0] {
			mainCnt[v]++
		}
		if len(p) > 1 {
			for _, v := range p[1] {
				extraCnt[v]++
			}
		}
		out = append(out, p)
	}
	return out
}

func countsOfPicks(picks [][][]int) []int {
	if len(picks) == 0 || len(picks[0]) == 0 {
		return nil
	}
	out := make([]int, len(picks[0]))
	for i, g := range picks[0] {
		out[i] = len(g)
	}
	return out
}

// randomSplit 同池无放回随机拆单：从池内全部组合中无放回均匀抽 budget 注
// （注数超过池内组合数时循环补齐，与复式展开的「同注数」对照一致）。
func randomSplit(rng *verifyRNG, all [][][]int, poolSizes []int, counts []int, budget int) [][][]int {
	idx := make([]int, len(all))
	for i := range idx {
		idx[i] = i
	}
	for i := len(idx) - 1; i > 0; i-- {
		j := rng.intn(i + 1)
		idx[i], idx[j] = idx[j], idx[i]
	}
	out := make([][][]int, 0, minInt(len(idx), budget))
	for _, i := range idx {
		if len(out) >= budget {
			break
		}
		p := all[i]
		cp := make([][]int, len(p))
		for d, g := range p {
			cp[d] = append([]int(nil), g...)
		}
		out = append(out, cp)
	}
	return out
}

// fillToBudget 票组不足 budget 注时循环补齐（允许重复），保证同预算可比。
func fillToBudget(picks [][][]int, budget int) [][][]int {
	if len(picks) == 0 {
		return picks
	}
	out := picks
	for len(out) < budget {
		out = append(out, out[len(out)%len(picks)])
	}
	return out
}

// distinctCount 统计某球位票组中不同（完整）组合的数量
func distinctCount(picks [][][]int, dim int) int {
	seen := map[string]bool{}
	for _, p := range picks {
		if dim >= len(p) {
			continue
		}
		seen[intsKey(p[dim])] = true
	}
	return len(seen)
}

// splitSchemeProbPooled 保留：单号池条件（枚举池内全部开奖），已被全号段版本取代。
func splitSchemeProbPooled(code, date string, balls []model.BallSpec, poolSizes []int, picks [][][]int) float64 {
	_ = poolSizes
	return splitSchemeProbByPos(code, date, balls, picks)
}

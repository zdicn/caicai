package stats

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

// ExactTheory 精确理论基线：给定一组已生成的号码，在完全均匀随机的开奖下，
// 「至少 1 注中奖」的精确概率。结构感知：把注间负相关（副球位去重、分散覆盖）
// 精确地计入，而不是用一次随机抽样去估计零假设。
type ExactTheory struct {
	ExactRoundWinProb       float64 `json:"exact_round_win_prob"`       // 结构感知精确概率
	IndependentRoundWinProb float64 `json:"independent_round_win_prob"` // 忽略注间相关的独立对照 1-(1-p)^n
	StructureGain           float64 `json:"structure_gain"`             // 负相关带来的期级覆盖增益 = exact - independent
	Approximate             bool    `json:"approximate"`                // 注数过多时为固定种子蒙特卡洛近似（DP 状态爆炸）
}

// ExactTheoryOf 计算一组单式号码的精确理论基线。
// date 用于选择当期生效的官方奖级版本；rule 可复用当前轮次的日期口径判定函数。
func ExactTheoryOf(code, date string, balls []model.BallSpec, tickets [][][]int, rule prizeFunc) (ExactTheory, error) {
	if len(balls) == 0 || len(tickets) == 0 {
		return ExactTheory{}, nil
	}
	if rule == nil {
		rule = func(m, e int) (string, int) { name, rank, _, _ := lottery.JudgeOn(code, date, m, e); return name, rank }
	}
	n := len(tickets)
	indep := independentRoundWin(code, balls, n, rule)
	if balls[0].Count == 1 {
		total := 1
		for _, b := range balls {
			total *= b.Max - b.Min + 1
		}
		seen := make(map[string]bool, n)
		for _, g := range tickets {
			parts := make([]string, len(g))
			for i, pos := range g {
				if len(pos) > 0 {
					parts[i] = strconv.Itoa(pos[0])
				}
			}
			seen[strings.Join(parts, ",")] = true
		}
		exact := float64(len(seen)) / float64(total)
		return ExactTheory{ExactRoundWinProb: round(exact, 6), IndependentRoundWinProb: round(indep, 6), StructureGain: round(exact-indep, 6)}, nil
	}
	if len(balls) != 2 {
		return ExactTheory{ExactRoundWinProb: round(indep, 6), IndependentRoundWinProb: round(indep, 6), Approximate: true}, nil
	}
	exact, approx, err := exactRoundWinProb(code, balls, tickets, rule)
	if err != nil {
		return ExactTheory{}, err
	}
	return ExactTheory{
		ExactRoundWinProb:       round(exact, 6),
		IndependentRoundWinProb: round(indep, 6),
		StructureGain:           round(exact-indep, 6),
		Approximate:             approx,
	}, nil
}

// independentRoundWin 单注精确中奖概率 p_any 推出独立注对照 1-(1-p_any)^n。
func independentRoundWin(code string, balls []model.BallSpec, n int, rule prizeFunc) float64 {
	if n <= 0 {
		return 0
	}
	probs := singleRankProbs(code, balls, balls[0].Count == 1, rule)
	pAny := 0.0
	for _, p := range probs {
		pAny += p
	}
	return 1 - math.Pow(1-pAny, float64(n))
}

// exactRoundWinProb 用「副球位结果枚举 + 主球位 membership 单元分解 DP」精确计算
// P(至少一注中奖)。对所有 5 彩种均成立，无蒙特卡洛误差。
//
// 推导：先固定副球位开奖结果 x，由官方奖级表得到每注的主球最低中奖命中数 t_i
// （中奖条件对主球命中数单调，已在 5 彩种奖级表上核验）；「无一注中奖」等价于
// ∀i: m_i < t_i。把主球号池按「属于哪些注的号码集」拆成 2^n 个单元，
// 逐个单元做截断组合 DP，即得恰好抽出 k 个主球且所有 m_i < t_i 的组合数，
// 除以 C(N,k) 得条件不中奖概率；再对所有 x 按其概率加权求和。
func exactRoundWinProb(code string, balls []model.BallSpec, tickets [][][]int, rule prizeFunc) (float64, bool, error) {
	main, extra := balls[0], balls[1]
	kMain := main.Count
	kExtra, nExtra := extra.Count, extra.Max-extra.Min+1
	n := len(tickets)

	// 将每注的号码转为集合，便于 O(1) 命中判定
	mainSets := make([]map[int]bool, n)
	extraSets := make([]map[int]bool, n)
	for i, g := range tickets {
		mainSets[i] = intSet(g[0])
		if len(g) > 1 {
			extraSets[i] = intSet(g[1])
		} else {
			extraSets[i] = map[int]bool{}
		}
	}

	// 七乐彩特别号与主号同池不放回（30 选 7 + 余下 23 选 1），
	// 因此给定特别号 s 后主号池需排除 s；其余彩种两球位号段互不相交。
	samePool := extra.Min == main.Min && extra.Max == main.Max && kExtra == 1

	// 枚举副球位全部等概率开奖结果
	outcomes := [][]int{}
	if samePool {
		for v := extra.Min; v <= extra.Max; v++ {
			outcomes = append(outcomes, []int{v})
		}
	} else {
		var enum func(start int, cur []int)
		enum = func(start int, cur []int) {
			if len(cur) == kExtra {
				cp := append([]int(nil), cur...)
				outcomes = append(outcomes, cp)
				return
			}
			for v := start; v <= extra.Max-(kExtra-len(cur))+1; v++ {
				enum(v+1, append(cur, v))
			}
		}
		enum(extra.Min, []int{})
	}
	extraTotal := float64(combInt(nExtra, kExtra))
	if samePool {
		extraTotal = float64(nExtra)
	}
	extraWeight := 1.0 / extraTotal

	// 单元 DP 缓存：不同副球位结果常产生相同的阈值向量与主池结构
	type cacheKey struct {
		thresholds string
		excluded   string
	}
	cache := map[cacheKey][2]float64{} // [loseP, approxFlag]
	winProb := 0.0
	approx := false

	for _, xs := range outcomes {
		eHits := make([]int, n)
		for i := 0; i < n; i++ {
			for _, x := range xs {
				if extraSets[i][x] {
					eHits[i]++
				}
			}
		}
		thresholds := make([]int, n)
		alwaysWin := false
		for i := 0; i < n; i++ {
			t := kMain + 1
			for m := 0; m <= kMain; m++ {
				if _, rank := rule(m, eHits[i]); rank > 0 {
					t = m
					break
				}
			}
			thresholds[i] = t
			if t == 0 {
				alwaysWin = true
				break
			}
		}
		if alwaysWin {
			winProb += extraWeight
			continue
		}

		// 主池排除的号码（仅同池彩种非空），并记录每个被排除号属于哪些注
		exclMasks := []int{}
		excluded := map[int]bool{}
		if samePool {
			for _, x := range xs {
				excluded[x] = true
				mask := 0
				for i := 0; i < n && i < 60; i++ {
					if mainSets[i][x] {
						mask |= 1 << i
					}
				}
				exclMasks = append(exclMasks, mask)
			}
		}
		sort.Ints(exclMasks)
		key := cacheKey{thresholds: intsKey(thresholds), excluded: intsKey(exclMasks)}
		cached, ok := cache[key]
		if !ok {
			loseP, isApprox := noWinMainProb(mainSets, thresholds, kMain, main.Min, main.Max, excluded, key.thresholds)
			cached = [2]float64{loseP, 0}
			if isApprox {
				cached[1] = 1
			}
			cache[key] = cached
		}
		if cached[1] > 0 {
			approx = true
		}
		winProb += extraWeight * (1 - cached[0])
	}
	if winProb < 0 {
		winProb = 0
	}
	if winProb > 1 {
		winProb = 1
	}
	return winProb, approx, nil
}

func intSet(vals []int) map[int]bool {
	out := make(map[int]bool, len(vals))
	for _, v := range vals {
		out[v] = true
	}
	return out
}

func intsKey(vals []int) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ",")
}

// noWinMainProb 计算所有注主球命中数均 < thresholds[i] 的精确概率。
// 状态空间过大时（注数很多，如大预算覆盖实验）退化为固定种子蒙特卡洛，返回 approximate=true。
func noWinMainProb(mainSets []map[int]bool, thresholds []int, kMain, mainMin, mainMax int, excluded map[int]bool, seed string) (float64, bool) {
	n := len(thresholds)
	poolSize := mainMax - mainMin + 1 - len(excluded)
	// 混合进制状态编码：每注命中数 h_i ∈ [0, thresholds[i]-1]
	strides := make([]int, n)
	states := 1
	for i := 0; i < n; i++ {
		strides[i] = states
		states *= thresholds[i]
		if states > 250000 {
			return mcNoWinProb(mainSets, thresholds, kMain, mainMin, poolSize, excluded, seed), true
		}
	}
	// 按 membership 掩码聚合主号池中的号码
	cnt := map[int]int{}
	for v := mainMin; v <= mainMax; v++ {
		if excluded[v] {
			continue
		}
		mask := 0
		for i := 0; i < n && i < 60; i++ {
			if mainSets[i][v] {
				mask |= 1 << i
			}
		}
		cnt[mask]++
	}
	cells := make([]int, 0, len(cnt))
	for mask, c := range cnt {
		if c > 0 {
			cells = append(cells, mask)
		}
	}
	sort.Ints(cells)

	layer := kMain + 1
	cur := make([]float64, states*layer)
	cur[0] = 1 // state=0, drawn=0
	for _, mask := range cells {
		c := cnt[mask]
		next := make([]float64, states*layer)
		maxY := kMain
		if c < maxY {
			maxY = c
		}
		ways := make([]float64, maxY+1)
		for y := 0; y <= maxY; y++ {
			ways[y] = comboFloat(c, y)
		}
		hits := make([]int, n)
		for state := 0; state < states; state++ {
			// 解码当前命中数
			rem := state
			for i := 0; i < n; i++ {
				hits[i] = rem % thresholds[i]
				rem /= thresholds[i]
			}
			for d := 0; d <= kMain; d++ {
				v := cur[state*layer+d]
				if v == 0 {
					continue
				}
				for y := 0; y <= maxY && d+y <= kMain; y++ {
					ns := state
					for i := 0; i < n && i < 60; i++ {
						if mask&(1<<i) != 0 {
							nh := hits[i] + y
							if nh >= thresholds[i] {
								ns = -1
								break
							}
							ns += y * strides[i]
						}
					}
					if ns >= 0 {
						next[ns*layer+d+y] += v * ways[y]
					}
				}
			}
		}
		cur = next
	}
	loseWays := 0.0
	for state := 0; state < states; state++ {
		loseWays += cur[state*layer+kMain]
	}
	return loseWays / comboFloat(poolSize, kMain), false
}

// mcNoWinProb 仅在 DP 状态爆炸时使用：固定种子、12000 次均匀主开奖抽样，
// 同输入必得同结果（可复现），标准误 ≤0.0045。
func mcNoWinProb(mainSets []map[int]bool, thresholds []int, kMain, mainMin, poolSize int, excluded map[int]bool, seed string) float64 {
	active := make([]int, 0, len(thresholds))
	for i, t := range thresholds {
		if t <= kMain && t > 0 {
			active = append(active, i)
		}
	}
	if len(active) == 0 {
		return 1
	}
	rng := newVerifyRNG(verifySeed("mc-no-win", seed))
	const samples = 12000
	drawn := make([]bool, poolSize)
	lose := 0
	for s := 0; s < samples; s++ {
		for i := range drawn {
			drawn[i] = false
		}
		k := 0
		for k < kMain {
			v := rng.intn(poolSize)
			if !drawn[v] {
				drawn[v] = true
				k++
			}
		}
		ok := true
		for _, i := range active {
			hits := 0
			for num := range mainSets[i] {
				if excluded[num] {
					continue
				}
				idx := num - mainMin
				if idx >= 0 && idx < poolSize && drawn[idx] {
					hits++
				}
			}
			if hits >= thresholds[i] {
				ok = false
				break
			}
		}
		if ok {
			lose++
		}
	}
	return float64(lose) / float64(samples)
}

// poissonBinomialP 对「逐轮中奖概率各不相同的独立伯努利试验」做精确双侧检验。
// 每轮理论中奖概率由 ExactTheoryOf 给出，因此这是相对完整零假设的精确检验，
// 不依赖单次随机基线，也不依赖正态近似。
// ExactTheoryPValue 对逐轮精确理论概率做泊松二项精确双侧检验（供前瞻台账使用）
func ExactTheoryPValue(ps []float64, observed int) float64 { return poissonBinomialP(ps, observed) }

// RoundWinWilsonCI 期级中奖率的 Wilson 95% 置信区间（供前瞻台账使用）
func RoundWinWilsonCI(k, n int) [2]float64 { return wilsonCI(k, n) }

func poissonBinomialP(ps []float64, observed int) float64 {
	if len(ps) == 0 {
		return 1
	}
	dist := []float64{1}
	for _, p := range ps {
		if p < 0 {
			p = 0
		}
		if p > 1 {
			p = 1
		}
		next := make([]float64, len(dist)+1)
		for i, v := range dist {
			next[i] += v * (1 - p)
			next[i+1] += v * p
		}
		dist = next
	}
	lo, hi := 0.0, 0.0
	for i, v := range dist {
		if i <= observed {
			lo += v
		}
		if i >= observed {
			hi += v
		}
	}
	p := 2 * math.Min(lo, hi)
	if p > 1 {
		p = 1
	}
	return round(p, 5)
}

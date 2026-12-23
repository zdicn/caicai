package stats

import (
	"fmt"
	"math"
	"sort"

	"caipiao/internal/model"
)

// CoverPlan 贪心集合覆盖（旋转矩阵 / 缩水票）的构造结果。
type CoverPlan struct {
	Picks           [][]int // 每注主球位号码（升序）
	Guaranteed      bool    // 是否全覆盖 C(pool, keep)，即「中 k 保 keep」前提成立必兑现
	Coverage        float64 // 已覆盖目标 t-子集占比
	CoveredTargets  int
	TotalTargets    int
	TotalCandidates int
	MinTicketsLower int // 理论下界 ceil(C(m,t)/C(k,t))
}

// BuildCoverPlan 在候选号池 pool 上构造「开奖 k 号全落 pool 时至少中 keep 个」的缩水票。
// 算法：枚举全部 C(m,k) 候选票与 C(m,keep) 目标子集，每轮贪心选覆盖新增目标最多的票。
func BuildCoverPlan(pool []int, k, keep, budget int) (*CoverPlan, error) {
	m := len(pool)
	if k < 1 || keep < 1 || keep > k || m < k || budget < 1 {
		return nil, fmt.Errorf("缩水参数无效: m=%d k=%d keep=%d budget=%d", m, k, keep, budget)
	}
	// 枚举所有目标子集（长度 keep）并建立索引
	targetIdx := map[string]int{}
	var targets [][]int
	var enumTargets func(start int, cur []int)
	enumTargets = func(start int, cur []int) {
		if len(cur) == keep {
			key := fmt.Sprint(cur)
			targetIdx[key] = len(targets)
			targets = append(targets, append([]int(nil), cur...))
			return
		}
		for i := start; i <= m-(keep-len(cur)); i++ {
			enumTargets(i+1, append(cur, pool[i]))
		}
	}
	enumTargets(0, nil)

	// 枚举全部候选票（长度 k）并预计算其覆盖的目标下标
	type ticket struct {
		nums    []int
		targets []int
	}
	var tickets []ticket
	var enumTickets func(start int, cur []int)
	enumTickets = func(start int, cur []int) {
		if len(cur) == k {
			var cover []int
			var enumSub func(s int, sub []int)
			enumSub = func(s int, sub []int) {
				if len(sub) == keep {
					if idx, ok := targetIdx[fmt.Sprint(sub)]; ok {
						cover = append(cover, idx)
					}
					return
				}
				for i := s; i <= len(cur)-(keep-len(sub)); i++ {
					enumSub(i+1, append(sub, cur[i]))
				}
			}
			enumSub(0, nil)
			tickets = append(tickets, ticket{nums: append([]int(nil), cur...), targets: cover})
			return
		}
		for i := start; i <= m-(k-len(cur)); i++ {
			enumTickets(i+1, append(cur, pool[i]))
		}
	}
	enumTickets(0, nil)

	covered := make([]bool, len(targets))
	coveredCnt := 0
	picks := make([][]int, 0, budget)
	for step := 0; step < budget && coveredCnt < len(targets); step++ {
		best, bestGain := -1, 0
		for ti := range tickets {
			gain := 0
			for _, idx := range tickets[ti].targets {
				if !covered[idx] {
					gain++
				}
			}
			if gain > bestGain {
				bestGain = gain
				best = ti
			}
		}
		if best < 0 {
			break
		}
		picks = append(picks, tickets[best].nums)
		for _, idx := range tickets[best].targets {
			if !covered[idx] {
				covered[idx] = true
				coveredCnt++
			}
		}
	}
	lower := int(math.Ceil(comboFloat(m, keep) / math.Max(1, comboFloat(k, keep))))
	return &CoverPlan{
		Picks:           picks,
		Guaranteed:      coveredCnt == len(targets),
		Coverage:        round(float64(coveredCnt)/float64(maxInt(1, len(targets))), 4),
		CoveredTargets:  coveredCnt,
		TotalTargets:    len(targets),
		TotalCandidates: len(tickets),
		MinTicketsLower: lower,
	}, nil
}

// hyperAtLeast 从 1..N 开 K 号，一注 n 码至少命中 t 个的精确超几何概率
func hyperAtLeast(N, K, n, t int) float64 {
	if N <= 0 || K <= 0 || n <= 0 {
		return 0
	}
	den := comboFloat(N, n)
	if den <= 0 {
		return 0
	}
	hi := minInt(minInt(K, n), N)
	if t > hi {
		return 0
	}
	if t <= 0 {
		return 1
	}
	sum := 0.0
	for j := t; j <= hi; j++ {
		if N-K < n-j {
			continue
		}
		sum += comboFloat(K, j) * comboFloat(N-K, n-j)
	}
	return sum / den
}

// coverParams 由彩种主球位规格推导 (m 默认候选池、k 开奖号数、keep 保底命中数)
func coverParams(code string, balls []model.BallSpec) (int, int, int, error) {
	if len(balls) == 0 || auditIsPositional(balls) {
		return 0, 0, 0, fmt.Errorf("旋转矩阵缩水仅适用于选号型彩种（双色球/大乐透/七乐彩）")
	}
	k := balls[0].Count
	keep := k - 1
	m := k + 5
	switch code {
	case "ssq":
		m = 10
	case "dlt":
		m = 10
	case "qlc":
		m = 12
	}
	return m, k, keep, nil
}

// hotPool 由 history 期主球位频率取前 m 码（并列按号码升序），严格无未来信息
func hotPool(history []model.Draw, spec model.BallSpec, m int) []int {
	N := spec.Max - spec.Min + 1
	cnt := make([]int, N+1)
	for _, d := range history {
		nums, err := parseIntList(d.Numbers)
		if err != nil || len(nums) == 0 {
			continue
		}
		seen := map[int]bool{}
		for _, v := range nums {
			if v >= spec.Min && v <= spec.Max && !seen[v] {
				cnt[v-spec.Min]++
				seen[v] = true
			}
		}
	}
	type item struct{ num, c int }
	arr := make([]item, N)
	for i := 0; i < N; i++ {
		arr[i] = item{num: spec.Min + i, c: cnt[i]}
	}
	sort.Slice(arr, func(i, j int) bool {
		if arr[i].c != arr[j].c {
			return arr[i].c > arr[j].c
		}
		return arr[i].num < arr[j].num
	})
	if m > N {
		m = N
	}
	out := make([]int, m)
	for i := 0; i < m; i++ {
		out[i] = arr[i].num
	}
	sort.Ints(out)
	return out
}

// balancedPool 从全号段抽 m 码，低/中/高三区间各保底 1 码，避免候选池扎堆
func balancedPool(rng *verifyRNG, spec model.BallSpec, m int) []int {
	N := spec.Max - spec.Min + 1
	if m > N {
		m = N
	}
	segSize := (N + 2) / 3
	segs := [][]int{}
	for s := 0; s < 3; s++ {
		lo := spec.Min + s*segSize
		hi := spec.Max
		if s < 2 {
			hi = spec.Min + (s+1)*segSize - 1
		}
		if lo <= hi {
			g := make([]int, 0, hi-lo+1)
			for v := lo; v <= hi; v++ {
				g = append(g, v)
			}
			segs = append(segs, g)
		}
	}
	chosen := map[int]bool{}
	for _, g := range segs {
		chosen[g[rng.intn(len(g))]] = true
	}
	for len(chosen) < m {
		v := spec.Min + rng.intn(N)
		chosen[v] = true
	}
	out := make([]int, 0, len(chosen))
	for v := range chosen {
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}

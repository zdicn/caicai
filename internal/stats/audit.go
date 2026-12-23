package stats

import (
	"fmt"
	"math"
	"sort"

	"caipiao/internal/model"
)

// ===== 随机性与漂移体检（多因素可证伪检验）=====

type AuditCheck struct {
	Key        string  `json:"key"`
	Name       string  `json:"name"`
	Statistic  float64 `json:"statistic"`
	PValue     float64 `json:"p_value"`
	Adjusted   float64 `json:"adjusted_p"`
	Significant bool   `json:"significant"`
	Detail     string  `json:"detail"`
}

type AuditResult struct {
	LotteryCode      string       `json:"lottery_code"`
	LotteryName      string       `json:"lottery_name"`
	Window           string       `json:"window"`
	From             string       `json:"from"`
	To               string       `json:"to"`
	TotalDraws       int          `json:"total_draws"`
	EffectiveFrom    string       `json:"effective_from"`
	MinDetectableDev float64      `json:"min_detectable_deviation"` // Bonferroni z=3 可检出的最小相对偏差
	Checks           []AuditCheck `json:"checks"`
	Conclusion       string       `json:"conclusion"`
}

func auditNormSF(z float64) float64 {
	return 0.5 * math.Erfc(math.Abs(z)/math.Sqrt2)
}

func auditBH(ps []float64) []float64 {
	m := len(ps)
	order := make([]int, m)
	for i := range ps {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool { return ps[order[i]] < ps[order[j]] })
	adj := make([]float64, m)
	prev := 1.0
	for rank := m - 1; rank >= 0; rank-- {
		i := order[rank]
		// rank 为 0-based 升序秩次，BH 系数 = m/(rank+1)
		prev = math.Min(prev, ps[i]*float64(m)/float64(rank+1))
		adj[i] = prev
	}
	return adj
}

func auditDrawNums(d model.Draw) []int {
	nums, err := parseIntList(d.Numbers)
	if err != nil {
		return nil
	}
	return nums
}

func auditIsPositional(balls []model.BallSpec) bool {
	return len(balls) > 0 && balls[0].Count == 1
}

// auditUniformity 均匀性：选号型主球位卡方；位选型三位分别卡方后 BH 校正
func auditUniformity(draws []model.Draw, balls []model.BallSpec, pos bool) (float64, float64, string) {
	n := len(draws)
	if pos {
		ps := make([]float64, 3)
		x2s := make([]float64, 3)
		for p := 0; p < 3; p++ {
			cnt := map[int]int{}
			for _, d := range draws {
				nums := auditDrawNums(d)
				if p < len(nums) {
					cnt[nums[p]]++
				}
			}
			exp := float64(n) / 10
			x2 := 0.0
			for v := 0; v < 10; v++ {
				diff := float64(cnt[v]) - exp
				x2 += diff * diff / exp
			}
			x2s[p] = x2
			ps[p] = chiSquarePValue(x2, 9)
		}
		adj := auditBH(ps)
		best := 0
		for p := 1; p < 3; p++ {
			if adj[p] < adj[best] {
				best = p
			}
		}
		return adj[best], x2s[best], fmt.Sprintf("三位分别 χ²(df=9)，取 BH 最小校正 p（第%d位 χ²=%.1f）", best+1, x2s[best])
	}
	spec := balls[0]
	lo, hi := spec.Min, spec.Max
	size := hi - lo + 1
	cnt := map[int]int{}
	for _, d := range draws {
		for _, v := range auditDrawNums(d) {
			cnt[v]++
		}
	}
	exp := float64(n*spec.Count) / float64(size)
	x2 := 0.0
	for v := lo; v <= hi; v++ {
		diff := float64(cnt[v]) - exp
		x2 += diff * diff / exp
	}
	return chiSquarePValue(x2, size-1), x2, fmt.Sprintf("主球位 %d~%d 均匀性 χ²(df=%d)", lo, hi, size-1)
}

// auditComb 浮点组合数（N≤40 无溢出风险）
func auditComb(n, k int) float64 {
	if k < 0 || k > n {
		return 0
	}
	if k > n-k {
		k = n - k
	}
	r := 1.0
	for i := 1; i <= k; i++ {
		r = r * float64(n-k+i) / float64(i)
	}
	return r
}

// auditShapeTheory 精确理论均值与方差：和值、跨度
func auditShapeTheory(balls []model.BallSpec, pos bool) (sumMean, sumVar, spanMean, spanVar float64) {
	if pos {
		// 3 位 0~9 有放回，1000 种等可能枚举
		sumSum, sumSq, spanSum, spanSq := 0.0, 0.0, 0.0, 0.0
		for a := 0; a < 10; a++ {
			for b := 0; b < 10; b++ {
				for c := 0; c < 10; c++ {
					s := float64(a + b + c)
					sp := float64(max(a, b, c) - min(a, b, c))
					sumSum += s
					sumSq += s * s
					spanSum += sp
					spanSq += sp * sp
				}
			}
		}
		sumMean, spanMean = sumSum/1000, spanSum/1000
		sumVar, spanVar = sumSq/1000-sumMean*sumMean, spanSq/1000-spanMean*spanMean
		return
	}
	spec := balls[0]
	N := spec.Max - spec.Min + 1
	k := spec.Count
	sumMean = float64(k*(spec.Min+spec.Max)) / 2
	sumVar = float64(k*(N-k)*(N+1)) / 12
	tot := auditComb(N, k)
	for s := k - 1; s <= N-1; s++ {
		p := float64(N-s) * auditComb(s-1, k-2) / tot
		spanMean += float64(s) * p
		spanVar += float64(s*s) * p
	}
	spanVar -= spanMean * spanMean
	return
}

// auditShape 和值/跨度均值与精确理论分布的偏离（Bonferroni×2）
func auditShape(draws []model.Draw, balls []model.BallSpec, pos bool) (float64, float64, string) {
	n := len(draws)
	sm, sv, pm, pv := auditShapeTheory(balls, pos)
	sumObs, spanObs := 0.0, 0.0
	for _, d := range draws {
		nums := auditDrawNums(d)
		if len(nums) == 0 {
			continue
		}
		s, mn, mx := 0, nums[0], nums[0]
		for _, v := range nums {
			s += v
			if v < mn {
				mn = v
			}
			if v > mx {
				mx = v
			}
		}
		sumObs += float64(s)
		spanObs += float64(mx - mn)
	}
	zs := (sumObs/float64(n) - sm) / math.Sqrt(sv/float64(n))
	zp := (spanObs/float64(n) - pm) / math.Sqrt(pv/float64(n))
	maxZ := math.Max(math.Abs(zs), math.Abs(zp))
	return math.Min(1, 2*auditNormSF(maxZ)*2), maxZ,
		fmt.Sprintf("和值 Z=%+.2f / 跨度 Z=%+.2f（精确理论，Bonferroni×2）", zs, zp)
}

// auditSerial 序列独立性：和值/跨度/奇数数 lag1..5 自相关，Bonferroni×15
func auditSerial(draws []model.Draw, pos bool) (float64, float64, string) {
	feats := make([][]float64, 3)
	for _, d := range draws {
		nums := auditDrawNums(d)
		if len(nums) == 0 {
			continue
		}
		s, odd, mn, mx := 0, 0, nums[0], nums[0]
		for _, v := range nums {
			s += v
			if v%2 == 1 {
				odd++
			}
			if v < mn {
				mn = v
			}
			if v > mx {
				mx = v
			}
		}
		feats[0] = append(feats[0], float64(s))
		feats[1] = append(feats[1], float64(mx-mn))
		feats[2] = append(feats[2], float64(odd))
	}
	n := len(feats[0])
	if n < 30 {
		return 1, 0, "样本不足 30 期"
	}
	maxZ, detail := 0.0, ""
	for fi, name := range []string{"和值", "跨度", "奇数数"} {
		seq := feats[fi]
		mu := mean(seq)
		den := 0.0
		for _, v := range seq {
			den += (v - mu) * (v - mu)
		}
		if den <= 0 {
			continue
		}
		for lag := 1; lag <= 5; lag++ {
			num := 0.0
			for i := lag; i < n; i++ {
				num += (seq[i] - mu) * (seq[i-lag] - mu)
			}
			r := num / den
			z := r * math.Sqrt(float64(n-lag))
			if math.Abs(z) > maxZ {
				maxZ, detail = math.Abs(z), fmt.Sprintf("%s lag%d (r=%+.3f)", name, lag, r)
			}
		}
	}
	return math.Min(1, 15*2*auditNormSF(maxZ)), maxZ, "max|z| " + detail + "（Bonferroni×15）"
}

// auditDependence 联合依赖：选号型号码对共现（MC 置换）；位选型位间 10×10 χ²（BH）
func auditDependence(draws []model.Draw, balls []model.BallSpec, pos bool, r *rngImpl) (float64, float64, string) {
	n := len(draws)
	if pos {
		ps := make([]float64, 3)
		maxX := 0.0
		pairs := [][2]int{{0, 1}, {0, 2}, {1, 2}}
		for idx, pr := range pairs {
			tab := map[[2]int]int{}
			for _, d := range draws {
				nums := auditDrawNums(d)
				if pr[0] < len(nums) && pr[1] < len(nums) {
					tab[[2]int{nums[pr[0]], nums[pr[1]]}]++
				}
			}
			exp := float64(n) / 100
			x2 := 0.0
			for a := 0; a < 10; a++ {
				for b := 0; b < 10; b++ {
					diff := float64(tab[[2]int{a, b}]) - exp
					x2 += diff * diff / exp
				}
			}
			ps[idx] = chiSquarePValue(x2, 81)
			if x2 > maxX {
				maxX = x2
			}
		}
		return auditBH(ps)[0], maxX, "三位两两 10×10 独立性 χ²(df=81)，取 BH 最小校正 p"
	}
	spec := balls[0]
	N, k := spec.Max-spec.Min+1, spec.Count
	if N < 3 || k < 2 {
		return 1, 0, "球位配置不支持对共现检验"
	}
	type pair struct{ a, b int }
	pairs := []pair{}
	for a := spec.Min; a <= spec.Max; a++ {
		for b := a + 1; b <= spec.Max; b++ {
			pairs = append(pairs, pair{a, b})
		}
	}
	ep := float64(n*k*(k-1)) / float64(N*(N-1))
	sd := math.Sqrt(math.Max(ep*(1-float64(k*(k-1))/(float64(N*(N-1)))), 1e-9))
	obs := map[pair]int{}
	for _, d := range draws {
		set := map[int]bool{}
		for _, v := range auditDrawNums(d) {
			set[v] = true
		}
		for _, p := range pairs {
			if set[p.a] && set[p.b] {
				obs[p]++
			}
		}
	}
	maxZ := 0.0
	for _, p := range pairs {
		if z := math.Abs(float64(obs[p]) - ep) / sd; z > maxZ {
			maxZ = z
		}
	}
	const reps = 300
	hit := 0
	for rep := 0; rep < reps; rep++ {
		c2 := map[pair]int{}
		for t := 0; t < n; t++ {
			pool := make([]int, N)
			for i := range pool {
				pool[i] = spec.Min + i
			}
			r.Shuffle(pool)
			set := map[int]bool{}
			for i := 0; i < k; i++ {
				set[pool[i]] = true
			}
			for _, p := range pairs {
				if set[p.a] && set[p.b] {
					c2[p]++
				}
			}
		}
		mx := 0.0
		for _, p := range pairs {
			if z := math.Abs(float64(c2[p]) - ep) / sd; z > mx {
				mx = z
			}
		}
		if mx >= maxZ {
			hit++
		}
	}
	return float64(hit) / reps, maxZ, fmt.Sprintf("号码对 max|Z|=%.2f，蒙特卡洛置换 p（%d 次）", maxZ, reps)
}

// auditChangepoint 滑动 200 期变点扫描（观测与零分布使用完全相同的窗口扫描口径）
func auditChangepoint(draws []model.Draw, balls []model.BallSpec, pos bool, r *rngImpl) (float64, float64, string) {
	const W = 200
	const step = 10
	n := len(draws)
	if n < W+20 {
		return 1, 0, "样本不足 220 期，跳过变点扫描"
	}
	spec := balls[0]
	N := spec.Max - spec.Min + 1
	if pos {
		N = 10
	}
	perDraw := 1
	if !pos {
		perDraw = spec.Count
	}
	exp := float64(W*perDraw) / float64(N)
	// 滑动窗口 χ²：增量维护计数，O(n*perDraw + 窗口数*N)
	scan := func(vals []int) float64 {
		cnt := make([]int, N)
		for i := 0; i < W*perDraw; i++ {
			cnt[vals[i]]++
		}
		chi2 := func() float64 {
			x2 := 0.0
			for v := 0; v < N; v++ {
				diff := float64(cnt[v]) - exp
				x2 += diff * diff / exp
			}
			return x2
		}
		maxX := chi2()
		for st := step; st+step <= n-W; st += step {
			removeStart := st * perDraw
			addStart := (st + W) * perDraw
			for i := removeStart; i < removeStart+step*perDraw; i++ {
				cnt[vals[i]]--
			}
			for i := addStart; i < addStart+step*perDraw; i++ {
				cnt[vals[i]]++
			}
			if x2 := chi2(); x2 > maxX {
				maxX = x2
			}
		}
		return maxX
	}
	// 观测序列：映射为 0..N-1
	obs := make([]int, 0, n*perDraw)
	for _, d := range draws {
		nums := auditDrawNums(d)
		if pos {
			if len(nums) > 0 {
				obs = append(obs, nums[0])
			}
		} else {
			for _, v := range nums {
				obs = append(obs, v-spec.Min)
			}
		}
	}
	if len(obs) < n*perDraw {
		return 1, 0, "开奖号码解析不完整，跳过变点扫描"
	}
	maxX := scan(obs)
	const reps = 400
	hit := 0
	pool := make([]int, N)
	for i := range pool {
		pool[i] = i
	}
	for rep := 0; rep < reps; rep++ {
		sim := make([]int, 0, n*perDraw)
		for t := 0; t < n; t++ {
			if pos {
				sim = append(sim, r.Intn(N))
			} else {
				r.Shuffle(pool)
				sim = append(sim, pool[:perDraw]...)
			}
		}
		if scan(sim) >= maxX {
			hit++
		}
	}
	return float64(hit) / reps, maxX, fmt.Sprintf("W=%d 扫描 max χ²=%.1f，同口径蒙特卡洛校正 p（%d 次）", W, maxX, reps)
}

// auditOOS 样本外预测力：70/30 留出，热/冷/遗漏 vs 均匀基线
func auditOOS(draws []model.Draw, balls []model.BallSpec, pos bool) (float64, float64, string) {
	cut := int(float64(len(draws)) * 0.7)
	if len(draws)-cut < 20 {
		return 1, 0, "样本不足，跳过样本外检验"
	}
	train, test := draws[:cut], draws[cut:]
	names := []string{"hot", "cold", "omit"}
	zs := make([]float64, 3)
	if pos {
		cnts := make([]map[int]int, 3)
		for p := range cnts {
			cnts[p] = map[int]int{}
			for _, d := range train {
				nums := auditDrawNums(d)
				if p < len(nums) {
					cnts[p][nums[p]]++
				}
			}
		}
		for si, strat := range names {
			hits, tot := 0, 0
			for _, d := range test {
				nums := auditDrawNums(d)
				for p := 0; p < 3; p++ {
					best, bestScore := 0, math.Inf(-1)
					for v := 0; v < 10; v++ {
						var sc float64
						switch strat {
						case "hot":
							sc = float64(cnts[p][v])
						case "cold":
							sc = -float64(cnts[p][v])
						default:
							sc = -float64(cut + cnts[p][v])
						}
						if sc > bestScore {
							bestScore, best = sc, v
						}
					}
					if p < len(nums) && nums[p] == best {
						hits++
					}
					tot++
				}
			}
			zs[si] = (float64(hits)/float64(tot) - 0.1) / math.Sqrt(0.09/float64(tot))
		}
	} else {
		spec := balls[0]
		N, k := spec.Max-spec.Min+1, spec.Count
		cnt := map[int]int{}
		for _, d := range train {
			for _, v := range auditDrawNums(d) {
				cnt[v]++
			}
		}
		for si, strat := range names {
			score := make([]float64, N+1)
			for v := spec.Min; v <= spec.Max; v++ {
				switch strat {
				case "hot":
					score[v-spec.Min] = float64(cnt[v])
				case "cold":
					score[v-spec.Min] = -float64(cnt[v])
				default:
					score[v-spec.Min] = -float64(cut + cnt[v])
				}
			}
			idx := make([]int, N)
			for i := range idx {
				idx[i] = i
			}
			sort.Slice(idx, func(a, b int) bool { return score[idx[a]] > score[idx[b]] })
			chosen := map[int]bool{}
			for i := 0; i < k; i++ {
				chosen[spec.Min+idx[i]] = true
			}
			hits, tot := 0, 0
			for _, d := range test {
				for _, v := range auditDrawNums(d) {
					if chosen[v] {
						hits++
					}
					tot++
				}
			}
			exp := float64(k) / float64(N)
			zs[si] = (float64(hits)/float64(tot) - exp) / math.Sqrt(exp*(1-exp)/float64(tot))
		}
	}
	maxZ := math.Max(math.Abs(zs[0]), math.Max(math.Abs(zs[1]), math.Abs(zs[2])))
	return math.Min(1, 3*2*auditNormSF(maxZ)), maxZ,
		fmt.Sprintf("hot=%+.2f cold=%+.2f omit=%+.2f（70/30 留出，Bonferroni×3）", zs[0], zs[1], zs[2])
}

// Audit 随机性与漂移体检主入口
func Audit(draws []model.Draw, balls []model.BallSpec, req StatsRequest) (*AuditResult, error) {
	if len(draws) == 0 || len(balls) == 0 {
		return nil, fmt.Errorf("无有效开奖数据或球位配置")
	}
	pos := auditIsPositional(balls)
	r := newRNG(20261224)
	from, to := "", ""
	for _, d := range draws {
		if len(d.DrawDate) < 10 {
			continue
		}
		if from == "" || d.DrawDate < from {
			from = d.DrawDate
		}
		if to == "" || d.DrawDate > to {
			to = d.DrawDate
		}
	}
	window := req.Window
	if window == "" {
		window = "effective"
	}
	n := len(draws)
	pHit := float64(balls[0].Count) / float64(balls[0].Max-balls[0].Min+1)
	if pos {
		pHit = 0.1 // 位选型均匀性检验按单一位（0~9）计，单号出现率 0.1
	}
	minDev := 3.0 / math.Sqrt(float64(n)*pHit/(1-pHit))
	depName := "号码对共现"
	if pos {
		depName = "位间独立性"
	}
	checks := []AuditCheck{
		{Key: "uniform", Name: "号码均匀性"},
		{Key: "shape", Name: "形态均值（和值/跨度）"},
		{Key: "serial", Name: "序列独立性（滞后自相关）"},
		{Key: "dependence", Name: depName},
		{Key: "changepoint", Name: "滚动变点扫描"},
		{Key: "oos", Name: "样本外预测力"},
	}
	ps := make([]float64, len(checks))
	for i, ck := range checks {
		var p, stat float64
		var detail string
		switch ck.Key {
		case "uniform":
			p, stat, detail = auditUniformity(draws, balls, pos)
		case "shape":
			p, stat, detail = auditShape(draws, balls, pos)
		case "serial":
			p, stat, detail = auditSerial(draws, pos)
		case "dependence":
			p, stat, detail = auditDependence(draws, balls, pos, r)
		case "changepoint":
			p, stat, detail = auditChangepoint(draws, balls, pos, r)
		case "oos":
			p, stat, detail = auditOOS(draws, balls, pos)
		}
		ps[i] = p
		checks[i].Statistic = round(stat, 3)
		checks[i].PValue = round(p, 4)
		checks[i].Detail = detail
	}
	adj := auditBH(ps)
	sig := false
	for i := range checks {
		checks[i].Adjusted = round(adj[i], 4)
		checks[i].Significant = adj[i] < 0.05
		if checks[i].Significant {
			sig = true
		}
	}
	conclusion := "六项检验均未见超出抽样噪声的结构信号，历史数据符合均匀独立假设"
	if sig {
		conclusion = "存在统计显著项，需结合多重校正与样本外复现判断；切勿直接作为选号规律"
	}
	return &AuditResult{
		LotteryCode:      req.LotteryCode,
		Window:           window,
		From:             from,
		To:               to,
		TotalDraws:       n,
		EffectiveFrom:    EffectiveFrom(req.LotteryCode),
		MinDetectableDev: round(minDev, 4),
		Checks:           checks,
		Conclusion:       conclusion,
	}, nil
}

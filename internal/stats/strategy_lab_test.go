package stats

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"sort"
	"testing"

	"caipiao/internal/model"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

// 策略对照实验：固定 5 注单式，检验「覆盖设计」能否稳健提高中奖率。
// 所有策略无未来信息泄漏，种子确定性；与生产代码同源（RNG/奖级/理论域）。

type labStrategy struct {
	name      string
	shape     bool // 是否套用 ±1σ 形态约束
	greedy    bool // 主球位贪心提升并集覆盖
	gainW     float64
	scoreW    float64
	extraMode string // indep / distinct
	posMode   string // theory / random / distinct
}

var labStrategies = []labStrategy{
	{name: "current", shape: true, greedy: true, gainW: 1, scoreW: 0.5, extraMode: "indep", posMode: "theory"},
	{name: "random", shape: false, greedy: false, extraMode: "indep", posMode: "random"},
	{name: "current+副去重", shape: true, greedy: true, gainW: 1, scoreW: 0.5, extraMode: "distinct", posMode: "theory"},
	{name: "无形态+副去重", shape: false, greedy: false, extraMode: "distinct", posMode: "distinct"},
	{name: "无形态+并集贪心+副去重", shape: false, greedy: true, gainW: 2, scoreW: 0, extraMode: "distinct", posMode: "distinct"},
	{name: "理论+强并集+副去重", shape: true, greedy: true, gainW: 3, scoreW: 0.2, extraMode: "distinct", posMode: "theory"},
}

var labWindows = [][2]any{
	{"2025-06-01", 50},
	{"2025-06-01", 100},
	{"2025-06-01", 200},
	{"2024-06-01", 50},
	{"2023-06-01", 200},
}

func labBalls(code string) []model.BallSpec {
	switch code {
	case "ssq":
		return []model.BallSpec{{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}}
	case "dlt":
		return []model.BallSpec{{Name: "前区", Count: 5, Min: 1, Max: 35}, {Name: "后区", Count: 2, Min: 1, Max: 12}}
	case "qlc":
		return []model.BallSpec{{Name: "号码", Count: 7, Min: 1, Max: 30}, {Name: "特别号", Count: 1, Min: 1, Max: 30}}
	default:
		return []model.BallSpec{{Name: "百位", Count: 1, Min: 0, Max: 9}, {Name: "十位", Count: 1, Min: 0, Max: 9}, {Name: "个位", Count: 1, Min: 0, Max: 9}}
	}
}

func loadLabDraws(t *testing.T, code string) []model.Draw {
	t.Helper()
	db, err := sql.Open("sqlite3", "../../data/caipiao.db")
	require.NoError(t, err)
	defer db.Close()
	rows, err := db.Query("select issue, draw_date, numbers, special from draws where lottery_code=? order by draw_date, issue", code)
	require.NoError(t, err)
	defer rows.Close()
	var out []model.Draw
	for rows.Next() {
		var d model.Draw
		d.LotteryCode = code
		require.NoError(t, rows.Scan(&d.Issue, &d.DrawDate, &d.Numbers, &d.Special))
		if eff := EffectiveFrom(code); eff != "" && d.DrawDate < eff {
			continue
		}
		out = append(out, d)
	}
	require.NoError(t, rows.Err())
	return out
}

func labDistinctExtra(rng *verifyRNG, spec model.BallSpec, n int) [][]int {
	N := spec.Max - spec.Min + 1
	pool := make([]int, N)
	for i := range pool {
		pool[i] = spec.Min + i
	}
	for i := N - 1; i > 0; i-- {
		j := rng.intn(i + 1)
		pool[i], pool[j] = pool[j], pool[i]
	}
	out := make([][]int, n)
	idx := 0
	for i := 0; i < n; i++ {
		for j := 0; j < spec.Count; j++ {
			out[i] = append(out[i], pool[idx%N])
			idx++
		}
		sort.Ints(out[i])
	}
	return out
}

func labGenerate(t *testing.T, rng *verifyRNG, code string, balls []model.BallSpec, positional bool, st labStrategy) [][][]int {
	t.Helper()
	if st.name == "current" {
		return generateVerifyPicks(rng, balls, positional, 5)
	}
	if st.name == "random" {
		return generateRandomPicks(rng, balls, 5)
	}
	n := 5
	if positional {
		return labPositional(rng, st, n)
	}
	spec := balls[0]
	N, k := spec.Max-spec.Min+1, spec.Count
	mu := float64(k) * float64(spec.Min+spec.Max) / 2
	sigma := math.Sqrt(float64(k*(N-k)*(N+1)) / 12)
	spanMu, spanLo, spanHi := spanBounds(N, k)
	mid := (spec.Min + spec.Max) / 2
	oddP, bigP := oddProbability(spec.Min, spec.Max), bigProbability(spec.Min, spec.Max)
	corr := float64(N-k) / float64(N-1)
	oddMu, oddSig := float64(k)*oddP, math.Sqrt(float64(k)*oddP*(1-oddP)*corr)
	bigMu, bigSig := float64(k)*bigP, math.Sqrt(float64(k)*bigP*(1-bigP)*corr)

	cands := make([][]labCand, n)
	for idx := 0; idx < n; idx++ {
		z := -1.0 + 2*float64(idx)/float64(n-1)
		target := mu + z*sigma
		pool := make([]labCand, 0, 120)
		for t := 0; t < 120; t++ {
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
			if st.shape {
				if float64(span) < spanLo || float64(span) > spanHi {
					penalty += 0.6 + math.Abs(float64(span)-spanMu)/math.Max(1, spanHi-spanLo)
				}
				if oddSig > 0 && math.Abs(float64(odd)-oddMu) > oddSig {
					penalty += 0.35
				}
				if bigSig > 0 && math.Abs(float64(big)-bigMu) > bigSig {
					penalty += 0.35
				}
			}
			score := math.Abs(float64(sum)-target)/math.Max(1, sigma) + penalty
			pool = append(pool, labCand{main: main, score: score})
		}
		sort.Slice(pool, func(i, j int) bool { return pool[i].score < pool[j].score })
		cands[idx] = pool[:16]
	}
	extras := make([][][]int, n)
	for i := 0; i < n; i++ {
		extras[i] = make([][]int, len(balls))
	}
	if st.extraMode == "distinct" {
		for j := 1; j < len(balls); j++ {
			de := labDistinctExtra(rng, balls[j], n)
			for i := 0; i < n; i++ {
				extras[i][j] = de[i]
			}
		}
	} else {
		for i := 0; i < n; i++ {
			for j := 1; j < len(balls); j++ {
				extras[i][j] = sampleWithoutReplacement(rng, balls[j].Min, balls[j].Max, balls[j].Count)
				sort.Ints(extras[i][j])
			}
		}
	}
	used := map[int]bool{}
	out := make([][][]int, 0, n)
	for idx := 0; idx < n; idx++ {
		main := cands[idx][0].main
		if st.greedy {
			best, bestMetric := 0, math.Inf(-1)
			for c, cand := range cands[idx] {
				gain := 0
				for _, v := range cand.main {
					if !used[v] {
						gain++
					}
				}
				metric := st.gainW*float64(gain) - st.scoreW*cand.score
				if metric > bestMetric {
					bestMetric, best = metric, c
				}
			}
			main = cands[idx][best].main
		}
		g := make([][]int, len(balls))
		g[0] = main
		for j := 1; j < len(balls); j++ {
			g[j] = extras[idx][j]
		}
		for _, v := range main {
			used[v] = true
		}
		out = append(out, g)
	}
	return out
}

type labCand struct {
	main  []int
	score float64
}

func labPositional(rng *verifyRNG, st labStrategy, n int) [][][]int {
	if st.posMode == "random" {
		out := make([][][]int, 0, n)
		for i := 0; i < n; i++ {
			out = append(out, [][]int{{rng.intn(10)}, {rng.intn(10)}, {rng.intn(10)}})
		}
		return out
	}
	if st.posMode == "distinct" {
		pools := make([][]int, 3)
		for j := range pools {
			p := make([]int, 10)
			for i := range p {
				p[i] = i
			}
			for i := 9; i > 0; i-- {
				k := rng.intn(i + 1)
				p[i], p[k] = p[k], p[i]
			}
			pools[j] = p[:n]
		}
		// 按和值排序，使 5 注和值尽量分散到 5 档
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		sort.Slice(idx, func(a, b int) bool {
			sa := pools[0][idx[a]] + pools[1][idx[a]] + pools[2][idx[a]]
			sb := pools[0][idx[b]] + pools[1][idx[b]] + pools[2][idx[b]]
			return sa < sb
		})
		out := make([][][]int, 0, n)
		for _, i := range idx {
			out = append(out, [][]int{{pools[0][i]}, {pools[1][i]}, {pools[2][i]}})
		}
		return out
	}
	return generatePositionalPicks(rng, labBalls("fc3d"), n)
}

func TestStrategyLab(t *testing.T) {
	if os.Getenv("LAB") == "" {
		t.Skip("策略对照实验：LAB=1 go test -run 'TestStrategyLab' -v ./internal/stats")
	}
	codes := []string{"ssq", "dlt", "qlc", "fc3d", "pl3"}
	all := map[string][]model.Draw{}
	balls := map[string][]model.BallSpec{}
	for _, code := range codes {
		all[code] = loadLabDraws(t, code)
		balls[code] = labBalls(code)
		positional := auditIsPositional(balls[code])
		rule, _ := prizeRuleOf(code, balls[code])
		fmt.Printf("\n=== %s (有效区间 %d 期) ===\n", code, len(all[code]))
		fmt.Printf("%-20s %-24s %-20s %-20s %-10s %s\n", "窗口", "策略", "中奖注(注级)", "中奖期(期级)", "平均命中", "配对z(vs随机)")
		totals := map[string]*[2]int{}
		for _, st := range labStrategies {
			totals[st.name] = &[2]int{}
		}
		baseTot := [2]int{}
		for _, w := range labWindows {
			startDate := w[0].(string)
			rounds := w[1].(int)
			start := sort.Search(len(all[code]), func(i int) bool { return all[code][i].DrawDate >= startDate })
			if start+rounds > len(all[code]) {
				continue
			}
			winCnt := map[string]int{}
			roundCnt := map[string]int{}
			hitSum := map[string]float64{}
			diffs := map[string][]float64{}
			baseWin := 0
			for i := start; i < start+rounds; i++ {
				actual := groupsOfDraw(all[code][i], balls[code], positional)
				seedIssue := all[code][i].Issue
				if i > 0 {
					seedIssue = all[code][i-1].Issue
				}
				for _, st := range labStrategies {
					rng := newVerifyRNG(verifySeed(code, "theory", seedIssue))
					picks := labGenerate(t, rng, code, balls[code], positional, st)
					w, h := 0, 0
					for _, p := range picks {
						m, e := hitCounts(p, actual, positional)
						if _, rank := rule(m, e); rank > 0 {
							w++
						}
						h += m + e
					}
					winCnt[st.name] += w
					if w > 0 {
						roundCnt[st.name]++
					}
					hitSum[st.name] += float64(h)
					if st.name == "random" {
						baseWin += w
						baseTot[0] += w
					} else {
						diffs[st.name] = append(diffs[st.name], float64(h))
					}
					totals[st.name][0] += w
					totals[st.name][1] += 5
				}
				baseTot[1] += 5
				_ = baseWin
			}
			// 每轮基线命中数（用于配对差）
			baseHits := make([]float64, rounds)
			for k := 0; k < rounds; k++ {
				i := start + k
				actual := groupsOfDraw(all[code][i], balls[code], positional)
				seedIssue := all[code][i].Issue
				if i > 0 {
					seedIssue = all[code][i-1].Issue
				}
				rng := newVerifyRNG(verifySeed(code, "theory", seedIssue))
				picks := generateRandomPicks(rng, balls[code], 5)
				s := 0
				for _, p := range picks {
					m, e := hitCounts(p, actual, positional)
					s += m + e
				}
				baseHits[k] = float64(s)
			}
			for _, st := range labStrategies {
				if st.name == "random" {
					continue
				}
				for k := range diffs[st.name] {
					diffs[st.name][k] -= baseHits[k]
				}
			}
			label := fmt.Sprintf("%s+%d", startDate, rounds)
			for _, st := range labStrategies {
				z := 0.0
				if st.name != "random" {
					z = pairZ(diffs[st.name])
				}
				fmt.Printf("%-20s %-24s %d/%d (%.1f%%)   %d/%d (%.1f%%)   %.3f   %+.2f\n",
					label, st.name, winCnt[st.name], rounds*5, float64(winCnt[st.name])/float64(rounds*5)*100,
					roundCnt[st.name], rounds, float64(roundCnt[st.name])/float64(rounds)*100,
					hitSum[st.name]/float64(rounds*5), z)
			}
		}
		fmt.Printf("%-20s %-24s %d/%d (%.2f%%)   随机基线 %d/%d (%.2f%%)\n",
			"合计", "", totals["current"][0], totals["current"][1], float64(totals["current"][0])/float64(totals["current"][1])*100,
			baseTot[0], baseTot[1], float64(baseTot[0])/float64(baseTot[1])*100)
		for _, st := range labStrategies {
			if st.name == "current" || st.name == "random" {
				continue
			}
			fmt.Printf("%-20s %-24s %d/%d (%.2f%%)\n", "", st.name, totals[st.name][0], totals[st.name][1], float64(totals[st.name][0])/float64(totals[st.name][1])*100)
		}
	}
}

// 全有效区间 × 多种子：分离「结构性覆盖优势」与单批 50 期运气。
func TestStrategyLabLargeSample(t *testing.T) {
	if os.Getenv("LAB") == "" {
		t.Skip("大样本对照实验：LAB=1 go test -run 'TestStrategyLabLargeSample' -v ./internal/stats")
	}
	seeds := 6
	for _, code := range []string{"ssq", "dlt", "qlc"} {
		draws := loadLabDraws(t, code)
		balls := labBalls(code)
		rule, _ := prizeRuleOf(code, balls)
		type acc struct{ won, hits, roundsWon int }
		sum := map[string]acc{}
		pair := map[string][]float64{}
		for _, st := range labStrategies {
			sum[st.name] = acc{}
			pair[st.name] = make([]float64, len(draws))
		}
		for i, d := range draws {
			actual := groupsOfDraw(d, balls, false)
			for s := 0; s < seeds; s++ {
				perStrategy := map[string]int{}
				for _, st := range labStrategies {
					rng := newVerifyRNG(verifySeed(code, "lab", fmt.Sprintf("%d:%d", s, i)))
					picks := labGenerate(t, rng, code, balls, false, st)
					w, h := 0, 0
					for _, p := range picks {
						m, e := hitCounts(p, actual, false)
						if _, rank := rule(m, e); rank > 0 {
							w++
						}
						h += m + e
					}
					a := sum[st.name]
					a.won += w
					a.hits += h
					if w > 0 {
						a.roundsWon++
					}
					sum[st.name] = a
					perStrategy[st.name] = h
				}
				for _, st := range labStrategies {
					pair[st.name][i] += float64(perStrategy[st.name] - perStrategy["random"])
				}
			}
		}
		total := len(draws) * seeds * 5
		roundTotal := len(draws) * seeds
		fmt.Printf("\n=== 大样本 %s：%d 期 × %d 种子 = %d 注 / %d 轮 ===\n", code, len(draws), seeds, total, roundTotal)
		base := sum["random"]
		for _, st := range labStrategies {
			a := sum[st.name]
			z := pairZ(pair[st.name])
			fmt.Printf("  %-24s 注级 %6d/%d(%5.2f%%)  期级 %5d/%d(%5.2f%%, 差 %+5.2f pp)  命中 %.3f  配对z %+.2f\n",
				st.name, a.won, total, float64(a.won)/float64(total)*100,
				a.roundsWon, roundTotal, float64(a.roundsWon)/float64(roundTotal)*100,
				float64(a.roundsWon-base.roundsWon)/float64(roundTotal)*100,
				float64(a.hits)/float64(total), z)
		}
	}
}

// 副球位去重带来的低奖级覆盖增益（纯组合数学，与开奖数据无关）
func TestExtraDistinctCoverage(t *testing.T) {
	// 双色球六等奖：中蓝即中奖。5 注蓝球互异 vs 5 注独立
	pIndep := 1 - math.Pow(15.0/16.0, 5)
	pDistinct := 5.0 / 16.0
	fmt.Printf("\n双色球中蓝覆盖：独立 %.2f%% -> 去重 %.2f%% (+%.2f pp)\n", pIndep*100, pDistinct*100, (pDistinct-pIndep)*100)
	assertGreater := func(name string, a, b float64) {
		t.Helper()
		if a <= b {
			t.Fatalf("%s 去重未提升: %.4f <= %.4f", name, a, b)
		}
	}
	assertGreater("ssq blue", pDistinct, pIndep)
	// 大乐透后区 2/12：5 注取 10 个互异号，至少中 1 个后区号
	c112 := comboFloat(12, 2)
	pDLTIndep := 1 - math.Pow(comboFloat(10, 2)/c112, 5)
	pDLTDistinct := 1 - comboFloat(2, 2)/c112
	fmt.Printf("大乐透后区至少中 1 号：独立 %.2f%% -> 去重 %.2f%% (+%.2f pp)\n", pDLTIndep*100, pDLTDistinct*100, (pDLTDistinct-pDLTIndep)*100)
	assertGreater("dlt back", pDLTDistinct, pDLTIndep)
	// 七乐彩特别号 1/30
	pQLCIndep := 1 - math.Pow(29.0/30.0, 5)
	pQLCDistinct := 5.0 / 30.0
	fmt.Printf("七乐彩中特别号：独立 %.2f%% -> 去重 %.2f%% (+%.2f pp)\n", pQLCIndep*100, pQLCDistinct*100, (pQLCDistinct-pQLCIndep)*100)
	assertGreater("qlc special", pQLCDistinct, pQLCIndep)
}

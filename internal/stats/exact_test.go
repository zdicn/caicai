package stats

import (
	"math"
	"strconv"
	"testing"

	"caipiao/internal/lottery"
	"caipiao/internal/model"
)

func testBalls(t *testing.T, code string) []model.BallSpec {
	t.Helper()
	for _, c := range model.PredefinedLotteries() {
		if c.Code == code {
			return c.Balls
		}
	}
	t.Fatalf("no balls for %s", code)
	return nil
}

func testRule(code, date string) prizeFunc {
	return func(m, e int) (string, int) { name, rank, _, _ := lottery.JudgeOn(code, date, m, e); return name, rank }
}

func testRandomDraw(rng *verifyRNG, balls []model.BallSpec, positional bool) [][]int {
	if positional {
		out := make([][]int, len(balls))
		for i, b := range balls {
			out[i] = []int{rng.intn(b.Max-b.Min+1) + b.Min}
		}
		return out
	}
	out := [][]int{sampleWithoutReplacement(rng, balls[0].Min, balls[0].Max, balls[0].Count)}
	for i := 1; i < len(balls); i++ {
		b := balls[i]
		if b.Min == balls[0].Min && b.Max == balls[0].Max {
			// 同池不放回：特别号不能与主号重复
			for {
				v := rng.intn(b.Max-b.Min+1) + b.Min
				dup := false
				for _, x := range out[0] {
					if x == v {
						dup = true
						break
					}
				}
				if !dup {
					out = append(out, []int{v})
					break
				}
			}
		} else {
			out = append(out, sampleWithoutReplacement(rng, b.Min, b.Max, b.Count))
		}
	}
	return out
}

func testAnyWin(tickets [][][]int, actual [][]int, positional bool, rule prizeFunc) bool {
	for _, g := range tickets {
		m, e := hitCounts(g, actual, positional)
		if _, rank := rule(m, e); rank > 0 {
			return true
		}
	}
	return false
}

// 单注时精确结构概率必须等于官方奖级表推导的单注中奖概率（五项彩种逐一核验）
func TestExactTheorySingleTicket(t *testing.T) {
	date := "2026-04-30"
	for _, code := range []string{"ssq", "dlt", "fc3d", "pl3", "qlc"} {
		balls := testBalls(t, code)
		rule := testRule(code, date)
		pos := balls[0].Count == 1
		var tickets [][][]int
		if pos {
			g := make([][]int, len(balls))
			for i, b := range balls {
				g[i] = []int{i + b.Min}
			}
			tickets = [][][]int{g}
		} else {
			g := [][]int{sampleWithoutReplacement(newVerifyRNG(verifySeed(code, "ticket")), balls[0].Min, balls[0].Max, balls[0].Count)}
			for i := 1; i < len(balls); i++ {
				b := balls[i]
				g = append(g, sampleWithoutReplacement(newVerifyRNG(verifySeed(code, "extra", code)), b.Min, b.Max, b.Count))
			}
			tickets = [][][]int{g}
		}
		got, err := ExactTheoryOf(code, date, balls, tickets, rule)
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		probs := singleRankProbs(code, balls, pos, rule)
		want := 0.0
		for _, p := range probs {
			want += p
		}
		if math.Abs(got.ExactRoundWinProb-want) > 1e-5 {
			t.Errorf("%s single exact=%.6f want=%.6f", code, got.ExactRoundWinProb, want)
		}
		if math.Abs(got.StructureGain) > 1e-5 {
			t.Errorf("%s single structure gain should be 0, got %.6f", code, got.StructureGain)
		}
	}
}

// 五注结构：精确算法与 200000 次均匀蒙特卡洛对照（误差须在 4σ 内）
func TestExactTheoryFiveTicketsMonteCarlo(t *testing.T) {
	date := "2026-04-30"
	const N = 200000
	for _, code := range []string{"ssq", "dlt", "fc3d", "pl3", "qlc"} {
		balls := testBalls(t, code)
		rule := testRule(code, date)
		pos := balls[0].Count == 1
		rng := newVerifyRNG(verifySeed(code, "five"))
		tickets := generateRandomPicks(rng, balls, 5)
		got, err := ExactTheoryOf(code, date, balls, tickets, rule)
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		drawRNG := newVerifyRNG(verifySeed(code, "mc"))
		wins := 0
		for i := 0; i < N; i++ {
			if testAnyWin(tickets, testRandomDraw(drawRNG, balls, pos), pos, rule) {
				wins++
			}
		}
		emp := float64(wins) / float64(N)
		se := math.Sqrt(got.ExactRoundWinProb * (1 - got.ExactRoundWinProb) / float64(N))
		if math.Abs(emp-got.ExactRoundWinProb) > 4*se+0.001 {
			t.Errorf("%s exact=%.5f mc=%.5f se=%.5f", code, got.ExactRoundWinProb, emp, se)
		}
		t.Logf("%s exact=%.5f independent=%.5f gain=%+.5f mc=%.5f", code,
			got.ExactRoundWinProb, got.IndependentRoundWinProb, got.StructureGain, emp)
	}
}

// 副球位去重应严格提升期级覆盖（数学上可证的负相关收益）
func TestExactTheoryDistinctExtraGain(t *testing.T) {
	balls := testBalls(t, "ssq")
	rule := testRule("ssq", "2026-04-30")
	mainSets := [][]int{
		{1, 2, 3, 4, 5, 6}, {7, 8, 9, 10, 11, 12}, {13, 14, 15, 16, 17, 18},
		{19, 20, 21, 22, 23, 24}, {25, 26, 27, 28, 29, 30},
	}
	distinct := make([][][]int, 5)
	same := make([][][]int, 5)
	for i := 0; i < 5; i++ {
		distinct[i] = [][]int{mainSets[i], {i + 1}}
		same[i] = [][]int{mainSets[i], {1}}
	}
	a, _ := ExactTheoryOf("ssq", "2026-04-30", balls, distinct, rule)
	b, _ := ExactTheoryOf("ssq", "2026-04-30", balls, same, rule)
	if a.ExactRoundWinProb <= b.ExactRoundWinProb {
		t.Errorf("distinct extra %.6f should exceed same extra %.6f", a.ExactRoundWinProb, b.ExactRoundWinProb)
	}
	t.Logf("distinct=%.5f same=%.5f indep=%.5f", a.ExactRoundWinProb, b.ExactRoundWinProb, a.IndependentRoundWinProb)
}

// 大注数（>16 注，DP 状态爆炸走固定种子蒙特卡洛）：双色球全覆盖 16 个蓝球时理论必胜
func TestExactTheoryLargeTicketAllBlueCovered(t *testing.T) {
	balls := testBalls(t, "ssq")
	rule := testRule("ssq", "2026-04-30")
	tickets := make([][][]int, 20)
	for i := 0; i < 20; i++ {
		main := sampleWithoutReplacement(newVerifyRNG(verifySeed("large-main", strconv.Itoa(i))), 1, 33, 6)
		tickets[i] = [][]int{main, {i%16 + 1}}
	}
	got, err := ExactTheoryOf("ssq", "2026-04-30", balls, tickets, rule)
	if err != nil {
		t.Fatal(err)
	}
	if got.ExactRoundWinProb < 0.9999 {
		t.Errorf("all 16 blue covered should be certain win, got %.5f", got.ExactRoundWinProb)
	}
	// 确定性：同输入两次结果逐位一致
	again, _ := ExactTheoryOf("ssq", "2026-04-30", balls, tickets, rule)
	if got != again {
		t.Errorf("non-deterministic fallback: %+v vs %+v", got, again)
	}
}

func TestPoissonBinomialP(t *testing.T) {
	// 常概率时退化为精确二项双侧检验：n=20, p=0.3, k=12 → p=0.01028
	ps := make([]float64, 20)
	for i := range ps {
		ps[i] = 0.3
	}
	got := poissonBinomialP(ps, 12)
	if math.Abs(got-0.01028) > 0.0005 {
		t.Errorf("poissonBinomialP=%.5f want≈0.01028", got)
	}
	if poissonBinomialP(ps, 6) < 0.9 {
		t.Errorf("near-mean should be non-significant")
	}
}

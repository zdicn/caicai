package lottery

import (
	"encoding/json"
	"testing"
)

func TestLotterySpecs(t *testing.T) {
	all := All()
	if len(all) != 5 {
		t.Fatalf("want 5 lotteries, got %d", len(all))
	}
	wantBalls := map[string]string{
		"ssq":  `[{"name":"红球","count":6,"max":33,"min":1},{"name":"蓝球","count":1,"max":16,"min":1}]`,
		"dlt":  `[{"name":"前区","count":5,"max":35,"min":1},{"name":"后区","count":2,"max":12,"min":1}]`,
		"fc3d": `[{"name":"百位","count":1,"max":9,"min":0},{"name":"十位","count":1,"max":9,"min":0},{"name":"个位","count":1,"max":9,"min":0}]`,
		"pl3":  `[{"name":"百位","count":1,"max":9,"min":0},{"name":"十位","count":1,"max":9,"min":0},{"name":"个位","count":1,"max":9,"min":0}]`,
		"qlc":  `[{"name":"号码","count":7,"max":30,"min":1},{"name":"特别号","count":1,"max":30,"min":1}]`,
	}
	for i, s := range all {
		if wantBalls[s.Code] == "" {
			t.Fatalf("unexpected code %s", s.Code)
		}
		if s.Sort != i+1 {
			t.Fatalf("%s sort = %d, want %d", s.Code, s.Sort, i+1)
		}
		if s.PricePerTicket != 2 {
			t.Fatalf("%s price mismatch: %v", s.Code, s.PricePerTicket)
		}
		if TicketPrice != 2 {
			t.Fatalf("TicketPrice mismatch: %v", TicketPrice)
		}
		if len(s.Levels) == 0 || s.RuleDesc == "" || s.FloatingAssumptions == "" {
			t.Fatalf("%s rules not filled", s.Code)
		}
		if got := EffectiveFrom(s.Code); got != s.EffectiveFrom {
			t.Fatalf("%s EffectiveFrom mismatch", s.Code)
		}
	}
	if EffectiveFrom("dlt") != "2014-01-01" {
		t.Fatal("dlt effective from mismatch")
	}
	for code, want := range wantBalls {
		s, ok := ByCode(code)
		if !ok {
			t.Fatalf("ByCode(%s) missing", code)
		}
		b, err := json.Marshal(s.Balls)
		if err != nil || string(b) != want {
			t.Fatalf("%s balls = %s, want %s (err=%v)", code, b, want, err)
		}
	}
}

// TestJudgeOfficialRules 用独立书写的官方奖级期望表核对声明式 Matches，
// 覆盖所有可能的 (主球命中, 副球命中) 组合，防止规则表内部错配。
func TestJudgeOfficialRules(t *testing.T) {
	expect := map[string]map[[2]int]int{
		"ssq": {
			{6, 1}: 1, {6, 0}: 2, {5, 1}: 3,
			{5, 0}: 4, {4, 1}: 4,
			{4, 0}: 5, {3, 1}: 5,
			{0, 1}: 6, {1, 1}: 6, {2, 1}: 6, {3, 1}: 5, {4, 1}: 4, {5, 1}: 3, {6, 1}: 1,
		},
		"dlt": {
			{5, 2}: 1, {5, 1}: 2, {5, 0}: 3, {4, 2}: 3, {4, 1}: 4,
			{4, 0}: 5, {3, 2}: 5, {3, 1}: 6, {2, 2}: 6,
			{3, 0}: 7, {2, 1}: 7, {1, 2}: 7, {0, 2}: 7,
		},
		"qlc": {
			{7, 0}: 1, {6, 1}: 2, {6, 0}: 3, {5, 1}: 4,
			{5, 0}: 5, {4, 1}: 6, {4, 0}: 7,
		},
		"fc3d": {{3, 0}: 1},
		"pl3":  {{3, 0}: 1},
	}
	for code, cases := range expect {
		maxM, maxE := 7, 2
		if code == "ssq" {
			maxM, maxE = 6, 1
		}
		if code == "qlc" {
			maxE = 1 // 仅 1 个特别号
		}
		if code == "fc3d" || code == "pl3" {
			maxM, maxE = 3, 0
		}
		for m := 0; m <= maxM; m++ {
			for e := 0; e <= maxE; e++ {
				if code == "qlc" && m == 7 && e == 1 {
					continue // 特别号与主号同池不放回，此组合不可能出现
				}
				_, rank := Judge(code, m, e)
				want := cases[[2]int{m, e}]
				if rank != want {
					t.Errorf("%s (%d,%d) rank = %d, want %d", code, m, e, rank, want)
				}
			}
		}
	}
	if _, r := Judge("unknown", 6, 1); r != 0 {
		t.Fatal("unknown code should not win")
	}
}

func TestPayoutAndBreakeven(t *testing.T) {
	wantLevels := map[string]int{"ssq": 6, "dlt": 7, "qlc": 7, "fc3d": 1, "pl3": 1}
	for code, n := range wantLevels {
		levels, official, current, assumptions, ok := PayoutTable(code)
		if !ok || len(levels) != n || official <= 0 || current <= 0 || assumptions == "" {
			t.Fatalf("%s payout table invalid", code)
		}
		for _, lv := range levels {
			amt, flt := PayoutOfRank(code, lv.Rank)
			if amt != lv.Amount || flt != lv.Floating {
				t.Fatalf("%s rank %d payout mismatch", code, lv.Rank)
			}
			name, rank := Judge(code, lv.Matches[0].Main, lv.Matches[0].Extra)
			if rank != lv.Rank || name != lv.Name {
				t.Fatalf("%s rank %d condition/name mismatch: got %s/%d", code, lv.Rank, name, rank)
			}
		}
	}
	if got := BreakevenText("ssq", Cost(14)); got == "" {
		t.Fatal("ssq breakeven empty")
	}
	if got := BreakevenText("ssq", 0); got != "" {
		t.Fatal("zero cost should give empty breakeven")
	}
}

func TestOddsAndCompoundPools(t *testing.T) {
	specs := All()
	wantTotal := map[string]int64{
		"ssq": 17721088, "dlt": 21425712,
		"qlc": 61074000, "fc3d": 1000, "pl3": 1000,
	}
	wantTiers := map[string][2]int64{
		"ssq": {14, 84}, "dlt": {18, 126},
		"qlc": {16, 108}, "fc3d": {8, 27}, "pl3": {8, 27},
	}
	for _, s := range specs {
		counts, ranges := make([]int, len(s.Balls)), make([]int, len(s.Balls))
		for i, b := range s.Balls {
			counts[i], ranges[i] = b.Count, b.Range()
		}
		if got := TotalCombos(counts, ranges); got != wantTotal[s.Code] {
			t.Fatalf("%s total = %d, want %d", s.Code, got, wantTotal[s.Code])
		}
		for ti, add := range TierAdds {
			pools := PoolSizes(add, counts, ranges)
			if s.Balls[0].Positional() {
				pools = positionalPoolsForTest(add+1, ranges)
			}
			combos := TicketCount(pools, counts)
			if combos != wantTiers[s.Code][ti] {
				t.Fatalf("%s tier %d combos = %d, want %d", s.Code, ti, combos, wantTiers[s.Code][ti])
			}
			if Cost(combos) != 2*combos {
				t.Fatalf("%s cost mismatch", s.Code)
			}
		}
	}
	if Comb(33, 6) != 1107568 || Comb(5, 9) != 0 || Comb(-1, 0) != 0 {
		t.Fatal("Comb boundary check failed")
	}
}

func positionalPoolsForTest(add int, ranges []int) []int {
	out := make([]int, len(ranges))
	for i, n := range ranges {
		if add < n {
			out[i] = add
		} else {
			out[i] = n
		}
	}
	return out
}

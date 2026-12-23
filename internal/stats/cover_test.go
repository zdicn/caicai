package stats

import (
	"fmt"
	"math"
	"testing"

	"caipiao/internal/model"
)

func TestBuildCoverPlanGuarantee(t *testing.T) {
	pool := []int{1, 2, 3, 4, 5, 6}
	plan, err := BuildCoverPlan(pool, 3, 2, 30)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Guaranteed || plan.Coverage != 1 || plan.TotalTargets != 15 || plan.TotalCandidates != 20 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if plan.MinTicketsLower != 5 || len(plan.Picks) < 5 {
		t.Fatalf("lower=%d picks=%d", plan.MinTicketsLower, len(plan.Picks))
	}
	// 枚举全部可能开奖 3 子集，验证「中 3 保 2」必然兑现
	for a := 1; a <= 4; a++ {
		for b := a + 1; b <= 5; b++ {
			for c := b + 1; c <= 6; c++ {
				actual := []int{a, b, c}
				ok := false
				for _, p := range plan.Picks {
					if setHits(p, actual) >= 2 {
						ok = true
						break
					}
				}
				if !ok {
					t.Fatalf("guarantee broken for %v", actual)
				}
			}
		}
	}
	// 预算 1 注时不可能全覆盖
	small, err := BuildCoverPlan(pool, 3, 2, 1)
	if err != nil || small.Guaranteed || len(small.Picks) != 1 {
		t.Fatalf("small plan = %+v err=%v", small, err)
	}
}

func TestHyperAtLeast(t *testing.T) {
	// 双色球 6 红中至少 5 个：(C(6,5)*C(27,1)+C(6,6))/C(33,6) = 163/1107568
	want := 163.0 / 1107568.0
	got := hyperAtLeast(33, 6, 6, 5)
	if math.Abs(got-want) > 1e-10 {
		t.Fatalf("got %.10f want %.10f", got, want)
	}
	if hyperAtLeast(33, 6, 6, 7) != 0 || hyperAtLeast(33, 6, 6, 0) != 1 {
		t.Fatal("boundary check failed")
	}
}

func TestCoverLabDeterministic(t *testing.T) {
	draws := make([]model.Draw, 30)
	for i := range draws {
		draws[i] = model.Draw{
			LotteryCode: "ssq",
			Issue:       fmt.Sprintf("2026%03d", i+1),
			DrawDate:    fmt.Sprintf("2026-01-%02d", i+1),
			Numbers:     fmt.Sprintf("%02d,%02d,%02d,%02d,%02d,%02d|%02d", i%33+1, (i+3)%33+1, (i+7)%33+1, (i+11)%33+1, (i+17)%33+1, (i+23)%33+1, i%16+1),
		}
	}
	balls := []model.BallSpec{{Min: 1, Max: 33, Count: 6}, {Min: 1, Max: 16, Count: 1}}
	req := CoverLabRequest{LotteryCode: "ssq", Rounds: 15, PoolSize: 10, TicketBudget: 14, KeepMain: 5, PoolMode: "balanced"}
	a, err := CoverLab(draws, balls, req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := CoverLab(draws, balls, req)
	if err != nil || a.Conclusion != b.Conclusion || a.Schemes[0].RoundWinRate != b.Schemes[0].RoundWinRate {
		t.Fatal("cover lab not deterministic")
	}
	if len(a.Schemes) != 3 || a.Guarantee.Coverage <= 0 || a.Conclusion == "" {
		t.Fatalf("invalid result: %+v", a)
	}
	if a.Schemes[2].Key != "full_random" || a.Schemes[2].TotalPicks != 15*14 {
		t.Fatalf("baseline mismatch: %+v", a.Schemes[2])
	}
	// 位选型应拒绝
	if _, err := CoverLab(draws, []model.BallSpec{{Min: 0, Max: 9, Count: 1}, {Min: 0, Max: 9, Count: 1}, {Min: 0, Max: 9, Count: 1}}, req); err == nil {
		t.Fatal("positional should be rejected")
	}
}

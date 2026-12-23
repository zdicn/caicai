package stats

import (
	"math"
	"testing"

	"caipiao/internal/model"
	"caipiao/internal/strategy"
)

func TestWilsonCI(t *testing.T) {
	zero := wilsonCI(0, 50)
	if zero[0] != 0 || zero[1] <= 0 || zero[1] >= 0.1 {
		t.Fatalf("0/50 ci = %v", zero)
	}
	full := wilsonCI(50, 50)
	if full[1] != 1 || full[0] <= 0.9 {
		t.Fatalf("50/50 ci = %v", full)
	}
	half := wilsonCI(25, 50)
	if half[0] >= 0.5 || half[1] <= 0.5 {
		t.Fatalf("25/50 ci = %v", half)
	}
	if wilsonCI(0, 0) != [2]float64{0, 0} {
		t.Fatal("empty sample ci")
	}
}

func TestMcNemarExactP(t *testing.T) {
	if p := mcnemarExactP(0, 0); p != 1 {
		t.Fatalf("empty p = %v", p)
	}
	if p := mcnemarExactP(10, 0); math.Abs(p-2.0/1024.0) > 1e-5 {
		t.Fatalf("10/0 p = %v", p)
	}
	if p := mcnemarExactP(6, 6); p < 0.9 {
		t.Fatalf("balanced p = %v", p)
	}
}

func TestComputeInferenceDeterministic(t *testing.T) {
	rw := []bool{true, false, true, false, true, true, false, true}
	randw := []bool{false, true, false, false, true, false, true, false}
	diffs := []float64{1, -1, 1, 0, 0, 2, -1, 1}
	a := ComputeInference(rw, randw, diffs, 12345)
	b := ComputeInference(rw, randw, diffs, 12345)
	if a != b {
		t.Fatal("inference not deterministic")
	}
	if a.McNemarB != 4 || a.McNemarC != 2 {
		t.Fatalf("mcnemar counts b=%d c=%d", a.McNemarB, a.McNemarC)
	}
	if a.BootstrapCI[0] > a.BootstrapCI[1] {
		t.Fatal("bootstrap ci inverted")
	}
	if a.Verdict == "" {
		t.Fatal("empty verdict")
	}
}

func TestVerifyInferencePopulated(t *testing.T) {
	draws := make([]model.Draw, 40)
	for i := range draws {
		draws[i] = model.Draw{
			LotteryCode: "ssq",
			Issue:       "2026001", // 同题号仅用于检验推断结构非空
			DrawDate:    "2026-02-02",
			Numbers:     "01,02,03,04,05,06|07",
		}
		draws[i].Issue = string(rune('A'+i%26)) + string(rune('0'+i/26))
	}
	balls := []model.BallSpec{{Min: 1, Max: 33, Count: 6}, {Min: 1, Max: 16, Count: 1}}
	res, err := VerifyWithConfig(draws, balls, StatsRequest{LotteryCode: "ssq"}, 20, "", strategy.Default())
	if err != nil {
		t.Fatal(err)
	}
	if res.Inference.WilsonRoundWinCI[1] <= 0 || res.Inference.Verdict == "" {
		t.Fatalf("inference missing: %+v", res.Inference)
	}
	if res.Inference.BootstrapCI[0] > res.Inference.BootstrapCI[1] {
		t.Fatal("bootstrap ci inverted")
	}
}

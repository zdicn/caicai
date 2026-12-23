package stats

import (
	"testing"

	"caipiao/internal/model"
)

var payoutBalls = map[string][]model.BallSpec{
	"ssq":  {{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}},
	"dlt":  {{Name: "前区", Count: 5, Min: 1, Max: 35}, {Name: "后区", Count: 2, Min: 1, Max: 12}},
	"qlc":  {{Name: "号码", Count: 7, Min: 1, Max: 30}, {Name: "特别号", Count: 1, Min: 1, Max: 30}},
	"fc3d": {{Name: "百位", Count: 1, Min: 0, Max: 9}, {Name: "十位", Count: 1, Min: 0, Max: 9}, {Name: "个位", Count: 1, Min: 0, Max: 9}},
}

func TestPayoutOddsExact(t *testing.T) {
	cases := []struct {
		code, name string
		fixedROI   float64
		refROI     float64
		anyProb    float64
	}{
		{"ssq", "双色球", 0.243155, 0.447714, 0.067095},
		{"dlt", "大乐透", 0.277480, 0.487508, 0.066705},
		{"qlc", "七乐彩", 0.150425, 0.440843, 0.033137},
		{"fc3d", "福彩3D", 0.520000, 0.520000, 0.001000},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			res, err := PayoutOdds(tc.code, tc.name, payoutBalls[tc.code])
			if err != nil {
				t.Fatal(err)
			}
			if !near(res.AnyPrizeProb, tc.anyProb, 1e-4) {
				t.Fatalf("anyProb=%v want %v", res.AnyPrizeProb, tc.anyProb)
			}
			if !near(res.FixedROI, tc.fixedROI, 1e-3) {
				t.Fatalf("fixedROI=%v want %v", res.FixedROI, tc.fixedROI)
			}
			if !near(res.ReferenceROI, tc.refROI, 1e-3) {
				t.Fatalf("referenceROI=%v want %v", res.ReferenceROI, tc.refROI)
			}
			if !near(res.ExpectedPayoutPerTicket, res.ReferenceROI*TicketPrice, 1e-3) {
				t.Fatalf("expected payout inconsistent with ROI")
			}
			sumProb, sumFixed, sumAll := 0.0, 0.0, 0.0
			for _, lv := range res.Levels {
				sumProb += lv.Prob
				sumAll += lv.Contribution
				if !lv.Floating {
					sumFixed += lv.Contribution
				}
			}
			if !near(sumProb, res.AnyPrizeProb, 1e-7) || !near(sumFixed, res.FixedROI, 1e-5) || !near(sumAll, res.ReferenceROI, 1e-5) {
				t.Fatalf("level sums inconsistent: prob=%v fixed=%v all=%v", sumProb, sumFixed, sumAll)
			}
		})
	}
}

func TestCompoundROIConsistency(t *testing.T) {
	for code, balls := range payoutBalls {
		name := map[string]string{"ssq": "双色球", "dlt": "大乐透", "qlc": "七乐彩", "fc3d": "福彩3D"}[code]
		odds, err := CompoundOdds(code, name, balls)
		if err != nil {
			t.Fatal(err)
		}
		if odds.Payout == nil {
			t.Fatalf("%s missing payout", code)
		}
		for _, tier := range odds.Tiers {
			if !near(tier.FixedROI, odds.Payout.FixedROI, 1e-9) ||
				!near(tier.ReferenceROI, odds.Payout.ReferenceROI, 1e-9) {
				t.Fatalf("%s %s ROI must stay constant across tiers", code, tier.Key)
			}
			want := float64(tier.Combos) * odds.Payout.ExpectedPayoutPerTicket
			if !near(tier.ExpectedPayout, want, 0.02) {
				t.Fatalf("%s %s expected payout=%v want %v", code, tier.Key, tier.ExpectedPayout, want)
			}
			if tier.BreakevenText == "" {
				t.Fatalf("%s %s missing breakeven text", code, tier.Key)
			}
		}
	}
}

func TestPayoutOddsEmpty(t *testing.T) {
	if _, err := PayoutOdds("ssq", "双色球", nil); err == nil {
		t.Fatal("expected error on empty balls")
	}
	if _, err := PayoutOdds("unknown", "未知", payoutBalls["ssq"]); err == nil {
		t.Fatal("expected error on unknown lottery")
	}
}

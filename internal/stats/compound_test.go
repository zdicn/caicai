package stats

import (
	"math"
	"testing"

	"caipiao/internal/model"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestCompoundOddsExact(t *testing.T) {
	cases := []struct {
		code, name string
		balls      []model.BallSpec
		total      int64
		singleAny  float64
		combos     [2]int64
		jackpot    [2]float64
		anyPrize   [2]float64
	}{
		{
			"ssq", "双色球",
			[]model.BallSpec{{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}},
			17721088, 0.06709, [2]int64{14, 84},
			[2]float64{14.0 / 17721088, 84.0 / 17721088},
			[2]float64{0.13442, 0.20395},
		},
		{
			"dlt", "大乐透",
			[]model.BallSpec{{Name: "前区", Count: 5, Min: 1, Max: 35}, {Name: "后区", Count: 2, Min: 1, Max: 12}},
			21425712, 0.06670, [2]int64{18, 126},
			[2]float64{18.0 / 21425712, 126.0 / 21425712},
			[2]float64{0.13970, 0.23351},
		},
		{
			"qlc", "七乐彩",
			[]model.BallSpec{{Name: "号码", Count: 7, Min: 1, Max: 30}, {Name: "特别号", Count: 1, Min: 1, Max: 30}},
			61074000, 0.03314, [2]int64{16, 108},
			[2]float64{16.0 / 61074000, 108.0 / 61074000},
			[2]float64{0.05961, 0.09620},
		},
		{
			"fc3d", "福彩3D",
			[]model.BallSpec{{Name: "百位", Count: 1, Min: 0, Max: 9}, {Name: "十位", Count: 1, Min: 0, Max: 9}, {Name: "个位", Count: 1, Min: 0, Max: 9}},
			1000, 0.001, [2]int64{8, 27},
			[2]float64{0.008, 0.027},
			[2]float64{0.008, 0.027},
		},
	}

	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			res, err := CompoundOdds(tc.code, tc.name, tc.balls)
			if err != nil {
				t.Fatal(err)
			}
			if res.TotalCombos != tc.total {
				t.Fatalf("total=%d want %d", res.TotalCombos, tc.total)
			}
			if !near(res.Tiers[0].SingleAnyPrizeProb, tc.singleAny, 1e-4) {
				t.Fatalf("singleAny=%v want %v", res.Tiers[0].SingleAnyPrizeProb, tc.singleAny)
			}
			for i, tier := range res.Tiers {
				if tier.Combos != tc.combos[i] {
					t.Fatalf("%s combos=%d want %d", tier.Key, tier.Combos, tc.combos[i])
				}
				if tier.Cost != tier.Combos*2 {
					t.Fatalf("%s cost mismatch", tier.Key)
				}
				if !near(tier.JackpotProb, tc.jackpot[i], 1e-9) {
					t.Fatalf("%s jackpot=%v want %v", tier.Key, tier.JackpotProb, tc.jackpot[i])
				}
				if !near(tier.AnyPrizeProb, tc.anyPrize[i], 2e-4) {
					t.Fatalf("%s anyPrize=%v want %v", tier.Key, tier.AnyPrizeProb, tc.anyPrize[i])
				}
				if tier.Lift <= 1 {
					t.Fatalf("%s lift must > 1", tier.Key)
				}
				if !near(tier.ExpectedWinTickets, float64(tier.Combos)*tier.SingleAnyPrizeProb, 1e-6) {
					t.Fatalf("%s expected tickets mismatch", tier.Key)
				}
			}
			if res.Tiers[1].AnyPrizeProb <= res.Tiers[0].AnyPrizeProb {
				t.Fatalf("large compound must have higher period win probability")
			}
			if res.Tiers[1].JackpotProb <= res.Tiers[0].JackpotProb {
				t.Fatalf("large compound must have higher jackpot probability")
			}
		})
	}
}

func TestVerifyCompoundConsistency(t *testing.T) {
	balls := []model.BallSpec{{Name: "红球", Count: 6, Min: 1, Max: 33}, {Name: "蓝球", Count: 1, Min: 1, Max: 16}}
	draws := verifyDraws(90, "ssq", balls)
	odds, err := CompoundOdds("ssq", "双色球", balls)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Verify(draws, balls, StatsRequest{LotteryCode: "ssq", Window: "effective"}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Compound) != 2 || len(res.Periods) != 50 {
		t.Fatalf("unexpected compound summary/periods: %d / %d", len(res.Compound), len(res.Periods))
	}
	for i, c := range res.Compound {
		wantCombos := odds.Tiers[i].Combos
		if c.Combos != wantCombos || c.TotalTickets != wantCombos*50 {
			t.Fatalf("%s combos/tickets mismatch", c.Key)
		}
		if !near(c.TheoreticalAnyProb, odds.Tiers[i].AnyPrizeProb, 1e-9) {
			t.Fatalf("%s theoretical prob mismatch", c.Key)
		}
		var tickets, won, jackpot int64
		for _, p := range res.Periods {
			if len(p.Compound) != 2 {
				t.Fatalf("period %d missing compound stats", p.Index)
			}
			rs := p.Compound[i]
			if rs.Combos != wantCombos || rs.Won != (rs.WinTickets > 0) {
				t.Fatalf("period %d %s inconsistent", p.Index, c.Key)
			}
			tickets += int64(rs.WinTickets)
			if rs.Won {
				won++
			}
			if rs.Jackpot {
				jackpot++
			}
		}
		if tickets != c.WinTickets || won != int64(c.WonRounds) || jackpot != int64(c.JackpotRounds) {
			t.Fatalf("%s summary mismatch", c.Key)
		}
		if !near(c.HitRate, float64(c.WinTickets)/float64(c.TotalTickets), 1e-4) ||
			!near(c.RoundWinRate, float64(c.WonRounds)/50, 1e-4) {
			t.Fatalf("%s rate fields not populated: hit=%v round=%v", c.Key, c.HitRate, c.RoundWinRate)
		}
		if c.TotalCost != wantCombos*50*2 {
			t.Fatalf("%s total cost mismatch: %d", c.Key, c.TotalCost)
		}
		var payout, floating float64
		for _, p := range res.Periods {
			rs := p.Compound[i]
			if rs.Cost != wantCombos*2 {
				t.Fatalf("%s period cost mismatch", c.Key)
			}
			payout += rs.Payout
			floating += rs.FloatingPayout
		}
		if !near(c.TotalPayout, payout, 0.01) || !near(c.FloatingPayout, floating, 0.01) ||
			!near(c.ActualROI, c.TotalPayout/float64(c.TotalCost), 1e-5) {
			t.Fatalf("%s payout/ROI summary mismatch", c.Key)
		}
		if !near(c.FixedROI, odds.Payout.FixedROI, 1e-9) || !near(c.ReferenceROI, odds.Payout.ReferenceROI, 1e-9) {
			t.Fatalf("%s theoretical ROI mismatch", c.Key)
		}
	}
	if res.Summary.TotalCost != 50*5*2 || !near(res.Summary.ActualROI, res.Summary.TotalPayout/float64(res.Summary.TotalCost), 1e-5) {
		t.Fatalf("single summary cost/ROI mismatch")
	}
	for _, p := range res.Periods {
		if p.Cost != 10 {
			t.Fatalf("period cost mismatch")
		}
		var sum float64
		for _, pick := range p.Picks {
			sum += pick.Payout
		}
		if !near(p.Payout, sum, 0.01) {
			t.Fatalf("period payout mismatch: %v vs %v", p.Payout, sum)
		}
	}
}

func TestCompoundOddsEmpty(t *testing.T) {
	if _, err := CompoundOdds("ssq", "双色球", nil); err == nil {
		t.Fatal("expected error on empty balls")
	}
}

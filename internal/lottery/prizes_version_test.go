package lottery

import "testing"

func TestDltPrizeVersioning(t *testing.T) {
	// 13 个中奖条件在新旧版本完全一致，奖级编号与奖金按日期切换
	cases := []struct {
		name, date, wantVer string
		m, e, wantRank      int
		wantAmount          float64
		wantApprox          bool
	}{
		{"2019 三等 5+0", "2025-06-01", "dlt-2019-9", 5, 0, 3, 10000, false},
		{"2019 四等 4+2", "2025-06-01", "dlt-2019-9", 4, 2, 4, 3000, false},
		{"2019 七等 4+0", "2025-06-01", "dlt-2019-9", 4, 0, 7, 100, false},
		{"2019 九等 0+2", "2025-06-01", "dlt-2019-9", 0, 2, 9, 5, false},
		{"2026 三等 5+0", "2026-01-31", "dlt-2026-7", 5, 0, 3, 5000, false},
		{"2026 三等 4+2", "2026-02-02", "dlt-2026-7", 4, 2, 3, 5000, false},
		{"2026 五等 4+0", "2026-02-02", "dlt-2026-7", 4, 0, 5, 150, false},
		{"2026 七等 0+2", "2026-12-23", "dlt-2026-7", 0, 2, 7, 5, false},
		{"早于建模区间回退", "2016-01-01", "dlt-2019-9+approx", 5, 0, 3, 10000, true},
	}
	for _, tc := range cases {
		_, rank, ver, approx := JudgeOn("dlt", tc.date, tc.m, tc.e)
		if rank != tc.wantRank || ver != tc.wantVer || approx != tc.wantApprox {
			t.Errorf("%s: got rank=%d ver=%s approx=%v, want %d %s %v",
				tc.name, rank, ver, approx, tc.wantRank, tc.wantVer, tc.wantApprox)
		}
		amt, _ := PayoutOn("dlt", tc.date, rank)
		if amt != tc.wantAmount {
			t.Errorf("%s: payout=%.0f want %.0f", tc.name, amt, tc.wantAmount)
		}
	}
	// 其他彩种不随日期变化，且与现行 Judge 一致
	for _, code := range []string{"ssq", "qlc", "fc3d", "pl3"} {
		for m := 0; m <= 7; m++ {
			for e := 0; e <= 2; e++ {
				n1, r1 := Judge(code, m, e)
				n2, r2, ver, approx := JudgeOn(code, "2020-01-01", m, e)
				if n1 != n2 || r1 != r2 || ver != "current" || approx {
					t.Errorf("%s (%d,%d) versioned mismatch", code, m, e)
				}
			}
		}
	}
	// 现行 PayoutOn(date="") 与 PayoutOfRank 一致
	for _, code := range []string{"ssq", "dlt", "qlc", "fc3d", "pl3"} {
		levels, _, _, _, _ := PayoutTable(code)
		for _, lv := range levels {
			a, f := PayoutOfRank(code, lv.Rank)
			b, g := PayoutOn(code, "", lv.Rank)
			if a != b || f != g {
				t.Errorf("%s rank %d payout mismatch", code, lv.Rank)
			}
		}
	}
}

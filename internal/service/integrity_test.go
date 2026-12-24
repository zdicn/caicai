package service

import (
	"testing"

	"caipiao/internal/lottery"
	"caipiao/internal/model"

	"github.com/stretchr/testify/require"
)

func TestValidateDrawBalls(t *testing.T) {
	ssq := []lottery.BallSpec{{Count: 6, Min: 1, Max: 33}, {Count: 1, Min: 1, Max: 16}}
	dlt := []lottery.BallSpec{{Count: 5, Min: 1, Max: 35}, {Count: 2, Min: 1, Max: 12}}
	qlc := []lottery.BallSpec{{Count: 7, Min: 1, Max: 30}, {Count: 1, Min: 1, Max: 30}}
	pos := []lottery.BallSpec{{Count: 1, Min: 0, Max: 9}, {Count: 1, Min: 0, Max: 9}, {Count: 1, Min: 0, Max: 9}}

	cases := []struct {
		name  string
		balls []lottery.BallSpec
		draw  model.Draw
		valid bool
	}{
		{"ssq ok", ssq, model.Draw{Issue: "1", Numbers: "01,09,10,17,29,33", Special: "12"}, true},
		{"ssq blue equals red ok", ssq, model.Draw{Issue: "1b", Numbers: "02,09,10,17,29,33", Special: "02"}, true},
		{"ssq out of range", ssq, model.Draw{Issue: "2", Numbers: "01,09,10,17,29,34", Special: "12"}, false},
		{"ssq blue out of range", ssq, model.Draw{Issue: "3", Numbers: "01,09,10,17,29,33", Special: "17"}, false},
		{"ssq main dup", ssq, model.Draw{Issue: "4", Numbers: "01,09,09,17,29,33", Special: "12"}, false},
		{"dlt ok", dlt, model.Draw{Issue: "5", Numbers: "02,17,18,23,32", Special: "05,12"}, true},
		{"dlt back dup", dlt, model.Draw{Issue: "6", Numbers: "02,17,18,23,32", Special: "05,05"}, false},
		{"qlc overlap", qlc, model.Draw{Issue: "7", Numbers: "01,15,16,18,19,26,27", Special: "15"}, false},
		{"fc3d repeated digits ok", pos, model.Draw{Issue: "8", Numbers: "07,07,02"}, true},
		{"fc3d digit out of range", pos, model.Draw{Issue: "9", Numbers: "07,10,02"}, false},
		{"fc3d unexpected special", pos, model.Draw{Issue: "10", Numbers: "07,07,02", Special: "1"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := validateDrawBalls(tc.draw, tc.balls)
			if tc.valid {
				require.Empty(t, msg)
			} else {
				require.NotEmpty(t, msg)
			}
		})
	}
}

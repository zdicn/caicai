package service

import (
	"encoding/json"
	"testing"

	"caipiao/internal/model"
	"caipiao/internal/repository"
	"caipiao/internal/stats"
	"caipiao/internal/strategy"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newTestLedgerService(t *testing.T) (*LedgerService, *repository.DrawRepo) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Draw{}, &model.LotteryConfig{}, &model.LedgerEntry{}))
	lr := repository.NewLotteryRepo(db)
	require.NoError(t, lr.EnsurePredefined())
	dr := repository.NewDrawRepo(db)
	return NewLedgerService(dr, lr, repository.NewLedgerRepo(db)), dr
}

func TestLedgerFreezeSettleAndIdempotency(t *testing.T) {
	svc, dr := newTestLedgerService(t)
	draws := []model.Draw{
		{LotteryCode: "ssq", Issue: "2026001", DrawDate: "2026-01-01", Numbers: "01,02,03,04,05,06", Special: "01"},
		{LotteryCode: "ssq", Issue: "2026002", DrawDate: "2026-01-03", Numbers: "07,08,09,10,11,12", Special: "02"},
		{LotteryCode: "ssq", Issue: "2026003", DrawDate: "2026-01-05", Numbers: "13,14,15,16,17,18", Special: "03"},
	}
	require.NoError(t, dr.Create(draws))

	cfg := strategy.Default()
	frozen, err := svc.Freeze("ssq", cfg)
	require.NoError(t, err)
	require.Len(t, frozen, 1)
	e := frozen[0]
	assert.Equal(t, "2026003", e.CutoffIssue)
	assert.Equal(t, "2026004", e.TargetIssue)
	assert.Equal(t, "pending", e.Status)
	assert.Equal(t, ConfigFingerprint(cfg), e.ConfigHash)
	assert.Greater(t, e.ExactWinProb, 0.0)
	assert.Equal(t, int64(cfg.PickCount*2), e.Cost)

	// 冻结方案必须与留样核验同源确定性算法一致
	lotteryCfg, err := svc.lotterys.Get("ssq")
	require.NoError(t, err)
	balls, err := parseBallSpec(lotteryCfg.BallSpec)
	require.NoError(t, err)
	wantPicks := stats.GeneratePicksForCutoff("ssq", balls, "2026003", cfg)
	assert.Equal(t, wantPicks, e.Picks)

	// 幂等：同一 cutoff 重复冻结返回同一条，不覆写
	again, err := svc.Freeze("ssq", cfg)
	require.NoError(t, err)
	assert.Equal(t, e.ID, again[0].ID)

	// 目标期未开奖，无法结算
	n, err := svc.Settle("ssq")
	require.NoError(t, err)
	assert.Equal(t, 0, n)

	// 新开奖入库 → 按冻结原方案结算
	next := model.Draw{LotteryCode: "ssq", Issue: "2026004", DrawDate: "2026-01-07", Numbers: "01,03,05,07,09,11", Special: "05"}
	require.NoError(t, dr.Create([]model.Draw{next}))
	n, err = svc.Settle("ssq")
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	entries, err := svc.List("ssq", 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	got := entries[0]
	assert.Equal(t, "settled", got.Status)
	assert.Equal(t, "2026004", got.SettledIssue)
	ev, err := stats.EvaluatePicks("ssq", next.DrawDate, balls, wantPicks, next)
	require.NoError(t, err)
	assert.Equal(t, ev.Won, got.Won)
	assert.Equal(t, ev.Payout, got.Payout)
	assert.Equal(t, ev.BestRank, got.BestRank)

	sum, err := svc.Summary("ssq")
	require.NoError(t, err)
	assert.Equal(t, 1, sum.SettledCount)
	assert.Equal(t, 0, sum.PendingCount)
	assert.Equal(t, int64(cfg.PickCount*2), sum.TotalCost)
	assert.InDelta(t, got.ExactWinProb, sum.ExactExpectedWins, 1e-4)
	assert.Greater(t, sum.ExactTheoryP, 0.0)
	assert.Equal(t, 1, sum.ConfigFingerprints[e.ConfigHash])

	// 参数改变后，新 cutoff 的冻结记录带新指纹，旧记录不变
	custom := cfg
	custom.PickCount = 8
	f2, err := svc.Freeze("ssq", custom)
	require.NoError(t, err)
	require.Len(t, f2, 1)
	assert.Equal(t, "2026004", f2[0].CutoffIssue)
	assert.Equal(t, ConfigFingerprint(custom), f2[0].ConfigHash)
	assert.Equal(t, 8, f2[0].PickCount)
	assert.NotEqual(t, e.ConfigHash, f2[0].ConfigHash)

	picksJSON, _ := json.Marshal(f2[0].Picks)
	assert.NotEmpty(t, picksJSON)
}

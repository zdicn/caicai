package service

import (
	"fmt"
	"sync"
	"testing"

	"caipiao/internal/model"
	"caipiao/internal/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newTestDrawService(t *testing.T) *DrawService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Draw{}))
	return NewDrawService(repository.NewDrawRepo(db), nil, nil, nil)
}

func TestCheckCrossYearIssues(t *testing.T) {
	svc := newTestDrawService(t)
	// pl3 旧 5 位期号 → 新 7 位期号，跨年格式切换不应误报断档
	draws := []model.Draw{
		{LotteryCode: "pl3", Issue: "26342", DrawDate: "2026-12-20", Numbers: "1,2,3"},
		{LotteryCode: "pl3", Issue: "26343", DrawDate: "2026-12-21", Numbers: "4,5,6"},
		{LotteryCode: "pl3", Issue: "2027001", DrawDate: "2026-12-22", Numbers: "7,8,9"},
	}
	require.NoError(t, svc.draws.Create(draws))
	res, err := svc.Check("pl3")
	require.NoError(t, err)
	assert.True(t, res.Ok, "跨年格式切换不应判为断档: %v", res.Gaps)
	assert.Empty(t, res.Gaps)

	// 同年真断档仍须检出
	require.NoError(t, svc.draws.Create([]model.Draw{
		{LotteryCode: "ssq", Issue: "2026001", DrawDate: "2026-01-01", Numbers: "01,02,03,04,05,06", Special: "12"},
		{LotteryCode: "ssq", Issue: "2026005", DrawDate: "2026-01-05", Numbers: "01,02,03,04,05,06", Special: "12"},
	}))
	res2, err := svc.Check("ssq")
	require.NoError(t, err)
	assert.False(t, res2.Ok)
	assert.Len(t, res2.Gaps, 1)
	assert.Contains(t, res2.Gaps[0], "缺失 3 期")
}

func TestSchedulerStatusConcurrentMap(t *testing.T) {
	s := NewScheduler(nil, nil, SchedulerConfig{})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func(n int) {
			defer wg.Done()
			s.setState(func(st *UpdateState) {
				st.Results[fmt.Sprintf("c%d", n)] = &FetchResult{Total: n, Inserted: 1}
			})
		}(i)
		go func() {
			defer wg.Done()
			st := s.Status()
			_ = st.Results
		}()
	}
	wg.Wait()
	assert.Len(t, s.Status().Results, 20)
}

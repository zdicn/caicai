package handler

import (
	"encoding/csv"
	"math"
	"strconv"
	"strings"
	"time"

	"caipiao/internal/service"
	"caipiao/internal/stats"
	"caipiao/internal/strategy"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

// StatsHandler 数据分析相关
type StatsHandler struct {
	svc   *service.StatsService
	store *strategy.Store
}

func NewStatsHandler(svc *service.StatsService, store *strategy.Store) *StatsHandler {
	return &StatsHandler{svc: svc, store: store}
}

func bindReq(c *gin.Context) (stats.StatsRequest, bool) {
	var req stats.StatsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		fail(c, 400, "参数错误: "+err.Error())
		return req, false
	}
	if req.LotteryCode == "" {
		fail(c, 400, "缺少 lottery_code")
		return req, false
	}
	return req, true
}

// Frequency GET /api/v1/stats/frequency
func (h *StatsHandler) Frequency(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Frequency(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Omission GET /api/v1/stats/omission
func (h *StatsHandler) Omission(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Omission(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Heat GET /api/v1/stats/heat
func (h *StatsHandler) Heat(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Heat(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Trend GET /api/v1/stats/trend
func (h *StatsHandler) Trend(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Trend(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// TimeTrend GET /api/v1/stats/trend/time 时间聚合走势（scope=year当年/month当月/day当日）
func (h *StatsHandler) TimeTrend(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.TimeTrend(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// State GET /api/v1/stats/state 真实逐期走线与当前状态（控制图）
func (h *StatsHandler) State(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.State(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Scope GET /api/v1/stats/scope 当前统计口径元信息
func (h *StatsHandler) Scope(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Scope(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Audit GET /api/v1/stats/audit 随机性与漂移体检（多因素检验）
func (h *StatsHandler) Audit(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Audit(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// CacheStats GET /api/v1/stats/cache 缓存命中率监控
func (h *StatsHandler) CacheStats(c *gin.Context) {
	hits, misses, size := h.svc.CacheStats()
	ok(c, gin.H{"hits": hits, "misses": misses, "size": size, "hit_rate": hitRate(hits, misses)})
}

func hitRate(hits, misses int64) float64 {
	total := hits + misses
	if total == 0 {
		return 0
	}
	return float64(hits) / float64(total)
}

// Shape GET /api/v1/stats/shape
func (h *StatsHandler) Shape(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Shape(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Combo GET /api/v1/stats/combo 组合分析（连号/重号/跨度）
func (h *StatsHandler) Combo(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Combo(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// ===== 科学概率计算 =====

// ChiSquare GET /api/v1/stats/chisq 卡方拟合优度检验
func (h *StatsHandler) ChiSquare(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.ChiSquare(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Deviation GET /api/v1/stats/deviation 号码偏离度
func (h *StatsHandler) Deviation(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Deviation(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Rolling GET /api/v1/stats/rolling 滚动窗口出现率
func (h *StatsHandler) Rolling(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.Rolling(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// SumDist GET /api/v1/stats/sumdist 和值/跨度分布
func (h *StatsHandler) SumDist(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	res, err := h.svc.SumDist(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Backtest GET /api/v1/stats/backtest 选号策略回测
func (h *StatsHandler) Backtest(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	train := atofDefault(c.Query("train"), 0.8)
	seed := int64(atofDefault(c.Query("seed"), 0))
	strategy := c.DefaultQuery("strategy", "hot")
	res, err := h.svc.Backtest(req, train, seed, strategy)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Simulate GET /api/v1/stats/simulate 蒙特卡洛模拟
func (h *StatsHandler) Simulate(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	sims := atoiDefault(c.Query("sims"), 10000)
	perDraw := atoiDefault(c.Query("per_draw"), 30)
	seed := int64(atofDefault(c.Query("seed"), 0))
	res, err := h.svc.Simulate(req, sims, perDraw, seed)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// ExportStats GET /api/v1/stats/export?lottery_code=ssq&format=csv|xlsx 导出统计
func (h *StatsHandler) ExportStats(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	format := c.DefaultQuery("format", "csv")
	res, err := h.svc.Frequency(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	if format == "xlsx" {
		writeStatsXLSX(c, req.LotteryCode, res)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename="+req.LotteryCode+"_frequency.csv")
	writeStatsCSV(c, res)
}

func writeStatsXLSX(c *gin.Context, code string, res *stats.StatsResult) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "频率统计"
	_ = f.SetSheetName(f.GetSheetName(0), sheet)
	header := []string{"号码", "出现次数", "频率", "当前遗漏", "最大遗漏", "平均遗漏", "冷热"}
	for i, hd := range header {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, hd)
	}
	for r, b := range res.Balls {
		_ = f.SetCellValue(sheet, cellName(1, r+2), b.Number)
		_ = f.SetCellValue(sheet, cellName(2, r+2), b.Count)
		_ = f.SetCellValue(sheet, cellName(3, r+2), round4(b.Frequency))
		_ = f.SetCellValue(sheet, cellName(4, r+2), b.CurrentOmit)
		_ = f.SetCellValue(sheet, cellName(5, r+2), b.MaxOmit)
		_ = f.SetCellValue(sheet, cellName(6, r+2), round4(b.AvgOmit))
		_ = f.SetCellValue(sheet, cellName(7, r+2), heatLabel(b.HeatLevel))
	}
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", "attachment; filename="+code+"_frequency.xlsx")
	if err := f.Write(c.Writer); err != nil {
		fail(c, 500, "生成 xlsx 失败: "+err.Error())
	}
}

// CompoundOdds GET /api/v1/stats/compound-odds 小复式/大复式精确概率对照
func (h *StatsHandler) CompoundOdds(c *gin.Context) {
	code := strings.TrimSpace(c.Query("lottery_code"))
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	res, err := h.svc.CompoundOdds(code)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Payout GET /api/v1/stats/payout 单注成本、官方奖级奖金与回报率
func (h *StatsHandler) Payout(c *gin.Context) {
	code := strings.TrimSpace(c.Query("lottery_code"))
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	res, err := h.svc.Payout(code)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Verify GET /api/v1/stats/verify 前向留样核验（连续 rounds 期 × 每期 5 注）
func (h *StatsHandler) Verify(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	rounds := 30
	if s := c.Query("rounds"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 || v > 500 {
			fail(c, 400, "rounds 需为 1~500 的整数")
			return
		}
		rounds = v
	}
	fromDate := strings.TrimSpace(c.Query("start_date"))
	if fromDate != "" {
		if _, err := time.Parse("2006-01-02", fromDate); err != nil {
			fail(c, 400, "start_date 需为 YYYY-MM-DD 格式")
			return
		}
	}
	sc, err := strategy.FromQuery(c.Request.URL.Query())
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	res, err := h.svc.Verify(req, rounds, fromDate, sc)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// CoverLab GET /api/v1/stats/cover-lab 旋转矩阵缩水覆盖同预算对照实验
func (h *StatsHandler) CoverLab(c *gin.Context) {
	code := strings.TrimSpace(c.Query("lottery_code"))
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	rounds := 100
	if v := c.Query("rounds"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			fail(c, 400, "rounds 需为 1~500 的整数")
			return
		}
		rounds = n
	}
	fromDate := strings.TrimSpace(c.Query("start_date"))
	if fromDate != "" {
		if _, err := time.Parse("2006-01-02", fromDate); err != nil {
			fail(c, 400, "start_date 需为 YYYY-MM-DD 格式")
			return
		}
	}
	req := stats.CoverLabRequest{
		LotteryCode:  code,
		Rounds:       rounds,
		FromDate:     fromDate,
		PoolSize:     atoiDefault(c.Query("pool_size"), 0),
		TicketBudget: atoiDefault(c.Query("ticket_budget"), 0),
		KeepMain:     atoiDefault(c.Query("keep_main"), 0),
		PoolMode:     c.DefaultQuery("pool_mode", "balanced"),
	}
	res, err := h.svc.CoverLab(req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// CoverExact GET /api/v1/stats/cover-exact 缩水票组的精确奖级分布与 ROI
func (h *StatsHandler) CoverExact(c *gin.Context) {
	code := strings.TrimSpace(c.Query("lottery_code"))
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	req := stats.CoverLabRequest{
		LotteryCode:  code,
		Rounds:       atoiDefault(c.Query("rounds"), 100),
		PoolSize:     atoiDefault(c.Query("pool_size"), 0),
		TicketBudget: atoiDefault(c.Query("ticket_budget"), 14),
		KeepMain:     atoiDefault(c.Query("keep_main"), 0),
		PoolMode:     c.DefaultQuery("pool_mode", "balanced"),
	}
	res, err := h.svc.CoverExact(code, req)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// ChaseLab GET /api/v1/stats/chase-lab 追号回本审计
func (h *StatsHandler) ChaseLab(c *gin.Context) {
	code := strings.TrimSpace(c.Query("lottery_code"))
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	tickets := atoiDefault(c.Query("tickets_per_step"), 1)
	mult := 2.0
	if v := c.Query("multiplier"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			mult = f
		}
	}
	steps := atoiDefault(c.Query("steps"), 6)
	res, err := h.svc.ChaseLab(code, tickets, mult, steps)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// CompoundExact GET /api/v1/stats/compound-exact 复式精确解码（pool_sizes=8,3）
func (h *StatsHandler) CompoundExact(c *gin.Context) {
	code := strings.TrimSpace(c.Query("lottery_code"))
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	var pools []int
	if v := strings.TrimSpace(c.Query("pool_sizes")); v != "" {
		for _, part := range strings.Split(v, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || n < 1 {
				fail(c, 400, "pool_sizes 需为逗号分隔的正整数")
				return
			}
			pools = append(pools, n)
		}
	}
	res, err := h.svc.CompoundExact(code, pools)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// SplitLab GET /api/v1/stats/split-lab 拆单结构优化（pool_sizes=10,2&budget=20）
func (h *StatsHandler) SplitLab(c *gin.Context) {
	code := strings.TrimSpace(c.Query("lottery_code"))
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	var pools []int
	if v := strings.TrimSpace(c.Query("pool_sizes")); v != "" {
		for _, part := range strings.Split(v, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || n < 1 {
				fail(c, 400, "pool_sizes 需为逗号分隔的正整数")
				return
			}
			pools = append(pools, n)
		}
	}
	budget := atoiDefault(c.Query("budget"), 0)
	res, err := h.svc.SplitLab(code, pools, budget)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// ParamLab GET /api/v1/stats/param-lab 策略参数精确理论敏感性实验
func (h *StatsHandler) ParamLab(c *gin.Context) {
	code := strings.TrimSpace(c.Query("lottery_code"))
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	cfg := strategy.Default()
	if h.store != nil {
		cfg = h.store.Get()
	}
	if c.Request.URL.Query().Has("config") {
		var err error
		cfg, err = strategy.ParseJSON(c.Query("config"))
		if err != nil {
			fail(c, 400, err.Error())
			return
		}
	}
	samples := atoiDefault(c.Query("samples"), 8)
	res, err := h.svc.ParamLab(code, cfg, samples)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// CommunityLab GET /api/v1/stats/community-lab
func (h *StatsHandler) CommunityLab(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	rounds := atoiDefault(c.Query("rounds"), 60)
	pickCount := atoiDefault(c.Query("pick_count"), 5)
	res, err := h.svc.CommunityLab(req, rounds, pickCount)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// DantuoLab GET /api/v1/stats/dantuo-lab
func (h *StatsHandler) DantuoLab(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	frontPool := stats.ParseIntPool(c.Query("front_pool"))
	backPool := stats.ParseIntPool(c.Query("back_pool"))
	budget := atoiDefault(c.Query("budget"), 1680)
	maxTickets := atoiDefault(c.Query("max_tickets"), 840)
	res, err := h.svc.DantuoLab(req, frontPool, backPool, budget, maxTickets)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// BettingLab GET /api/v1/stats/betting-lab
func (h *StatsHandler) BettingLab(c *gin.Context) {
	req, okReq := bindReq(c)
	if !okReq {
		return
	}
	baseTickets := atoiDefault(c.Query("base_tickets"), 1)
	multiplier := atoiDefault(c.Query("multiplier"), 2)
	maxSteps := atoiDefault(c.Query("max_steps"), 6)
	rounds := atoiDefault(c.Query("rounds"), 100)
	res, err := h.svc.BettingLab(req, baseTickets, multiplier, maxSteps, rounds)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

func heatLabel(level string) string {
	switch level {
	case "hot":
		return "热"
	case "cold":
		return "冷"
	default:
		return "温"
	}
}

func round4(f float64) float64 {
	return math.Round(f*10000) / 10000
}

func writeStatsCSV(c *gin.Context, res *stats.StatsResult) {
	w := csv.NewWriter(c.Writer)
	w.Write([]string{"号码", "出现次数", "频率", "当前遗漏", "最大遗漏", "平均遗漏", "冷热"})
	for _, b := range res.Balls {
		w.Write([]string{
			itoa(b.Number), itoa(b.Count), ftoa(b.Frequency),
			itoa(b.CurrentOmit), itoa(b.MaxOmit), ftoa(b.AvgOmit), b.HeatLevel,
		})
	}
	w.Flush()
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func ftoa(f float64) string {
	return strconv.FormatFloat(f, 'f', 4, 64)
}

func atofDefault(s string, def float64) float64 {
	if s == "" {
		return def
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f == 0 {
		return def
	}
	return f
}

package handler

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"

	"caipiao/internal/fetcher"
	"caipiao/internal/model"
	"caipiao/internal/repository"
	"caipiao/internal/service"
	"caipiao/internal/stats"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

// Response 统一响应
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func ok(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Response{Code: 0, Message: "ok", Data: data})
}

func fail(c *gin.Context, code int, msg string) {
	c.JSON(http.StatusOK, Response{Code: code, Message: msg})
}

// DrawHandler 数据获取相关
type DrawHandler struct {
	svc  *service.DrawService
	sch  *service.Scheduler // 自动更新调度器（可为 nil）
}

func NewDrawHandler(svc *service.DrawService, sch *service.Scheduler) *DrawHandler {
	return &DrawHandler{svc: svc, sch: sch}
}

// List GET /api/v1/draws
func (h *DrawHandler) List(c *gin.Context) {
	q := repository.DrawQuery{
		LotteryCode: c.Query("lottery_code"),
		From:        c.Query("from"),
		To:          c.Query("to"),
		Page:        atoiDefault(c.Query("page"), 1),
		PageSize:    atoiDefault(c.Query("page_size"), 50),
	}
	draws, total, err := h.svc.List(q)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	ok(c, gin.H{"list": draws, "total": total, "page": q.Page, "page_size": q.PageSize})
}

// Import POST /api/v1/draws/import
func (h *DrawHandler) Import(c *gin.Context) {
	code := c.PostForm("lottery_code")
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		fail(c, 400, "缺少文件: "+err.Error())
		return
	}
	f, err := file.Open()
	if err != nil {
		fail(c, 500, "读取文件失败")
		return
	}
	defer f.Close()
	res, err := h.svc.ImportCSV(f, code)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Delete DELETE /api/v1/draws/:id
func (h *DrawHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, 400, "非法 id")
		return
	}
	if err := h.svc.Delete(id); err != nil {
		fail(c, 500, err.Error())
		return
	}
	ok(c, nil)
}

// DeleteBatch DELETE /api/v1/draws/batch?lottery_code=ssq
func (h *DrawHandler) DeleteBatch(c *gin.Context) {
	code := c.Query("lottery_code")
	n, err := h.svc.DeleteBatch(code)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, gin.H{"deleted": n})
}

// Check GET /api/v1/draws/check?lottery_code=ssq
func (h *DrawHandler) Check(c *gin.Context) {
	code := c.Query("lottery_code")
	res, err := h.svc.Check(code)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Export GET /api/v1/draws/export?lottery_code=ssq&format=csv|xlsx 导出
func (h *DrawHandler) Export(c *gin.Context) {
	code := c.Query("lottery_code")
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	format := c.DefaultQuery("format", "csv")
	draws, err := h.svc.DrawListAll(code)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	if format == "xlsx" {
		writeDrawsXLSX(c, code, draws)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename="+code+"_draws.csv")
	w := csv.NewWriter(c.Writer)
	w.Write([]string{"期号", "日期", "号码", "特别号"})
	for _, d := range draws {
		w.Write([]string{d.Issue, d.DrawDate, d.Numbers, d.Special})
	}
	w.Flush()
}

// LotteryHandler 彩种列表
type LotteryHandler struct {
	repo *repository.LotteryRepo
}

func NewLotteryHandler(repo *repository.LotteryRepo) *LotteryHandler {
	return &LotteryHandler{repo: repo}
}

// List GET /api/v1/lotteries
func (h *LotteryHandler) List(c *gin.Context) {
	list, err := h.repo.List()
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	// 附带球位定义与有效统计起点
	for i := range list {
		balls, _ := parseBalls(list[i].BallSpec)
		list[i].Balls = balls
		list[i].EffectiveFrom = stats.EffectiveFrom(list[i].Code)
	}
	ok(c, list)
}

func parseBalls(spec string) ([]model.BallSpec, error) {
	var balls []model.BallSpec
	if err := json.Unmarshal([]byte(spec), &balls); err != nil {
		return nil, err
	}
	return balls, nil
}

// Recent GET /api/v1/draws/recent?lottery_code=ssq&limit=10
func (h *DrawHandler) Recent(c *gin.Context) {
	code := c.Query("lottery_code")
	limit := atoiDefault(c.Query("limit"), 10)
	draws, err := h.svc.RecentDraws(code, limit)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	ok(c, draws)
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

// writeDrawsXLSX 开奖数据导出 xlsx
func writeDrawsXLSX(c *gin.Context, code string, draws []model.Draw) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "开奖数据"
	_ = f.SetSheetName(f.GetSheetName(0), sheet)
	header := []interface{}{"期号", "日期", "号码", "特别号"}
	for i, h := range header {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for r, d := range draws {
		_ = f.SetCellValue(sheet, cellName(1, r+2), d.Issue)
		_ = f.SetCellValue(sheet, cellName(2, r+2), d.DrawDate)
		_ = f.SetCellValue(sheet, cellName(3, r+2), d.Numbers)
		_ = f.SetCellValue(sheet, cellName(4, r+2), d.Special)
	}
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", "attachment; filename="+code+"_draws.xlsx")
	if err := f.Write(c.Writer); err != nil {
		fail(c, 500, "生成 xlsx 失败: "+err.Error())
	}
}

func cellName(col, row int) string {
	name, _ := excelize.CoordinatesToCellName(col, row)
	return name
}

// Fetch POST /api/v1/draws/fetch 从官方数据源抓取最近开奖
func (h *DrawHandler) Fetch(c *gin.Context) {
	code := c.PostForm("lottery_code")
	if code == "" {
		code = c.Query("lottery_code")
	}
	if code == "" {
		fail(c, 400, "缺少 lottery_code")
		return
	}
	limit := atoiDefault(c.Query("limit"), 30)
	res, err := h.svc.Fetch(code, limit, "manual")
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Sources GET /api/v1/draws/sources 可抓取数据源列表
func (h *DrawHandler) Sources(c *gin.Context) {
	list := fetcher.SourceList()
	ok(c, list)
}

// FetchLogs GET /api/v1/draws/fetch/logs 最近抓取日志
func (h *DrawHandler) FetchLogs(c *gin.Context) {
	logs, err := h.svc.FetchLogs()
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	ok(c, logs)
}

// AutoStatus GET /api/v1/draws/auto/status 自动更新状态
func (h *DrawHandler) AutoStatus(c *gin.Context) {
	if h.sch == nil {
		fail(c, 500, "调度器未启用")
		return
	}
	ok(c, h.sch.Status())
}

// AutoUpdate POST /api/v1/draws/auto/update 手动触发全量更新（异步）
func (h *DrawHandler) AutoUpdate(c *gin.Context) {
	if h.sch == nil {
		fail(c, 500, "调度器未启用")
		return
	}
	ok(c, h.sch.TriggerNow())
}

// Backfill POST /api/v1/draws/auto/backfill 历史回补（同步，首次使用；
// 每彩种抓满全部可得历史并去重入库，body 可选 {"max": 5000}）
func (h *DrawHandler) Backfill(c *gin.Context) {
	if h.sch == nil {
		fail(c, 500, "调度器未启用")
		return
	}
	var body struct {
		Max int `json:"max"`
	}
	_ = c.ShouldBindJSON(&body) // 空 body 也允许
	results, err := h.sch.Backfill()
	if err != nil && len(results) == 0 {
		fail(c, 400, err.Error())
		return
	}
	ok(c, gin.H{"results": results, "error": errStr(err)})
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

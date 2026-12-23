package service

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"time"

	"caipiao/internal/fetcher"
	"caipiao/internal/importer"
	"caipiao/internal/model"
	"caipiao/internal/repository"
)

// DrawService 数据获取与管理的业务编排
type DrawService struct {
	draws    *repository.DrawRepo
	lotterys *repository.LotteryRepo
	stats    *StatsService     // 统计服务（数据变更后失效统计缓存；可为 nil）
	flog     *repository.FetchLogRepo // 抓取日志（可为 nil）
}

func NewDrawService(draws *repository.DrawRepo, lotterys *repository.LotteryRepo, stats *StatsService, flog *repository.FetchLogRepo) *DrawService {
	return &DrawService{draws: draws, lotterys: lotterys, stats: stats, flog: flog}
}

// setStats 注入统计服务（避免循环依赖：main 中先建 StatsService 再建 DrawService）
func (s *DrawService) setStats(stats *StatsService) { s.stats = stats }

// invalidateStats 数据变更后失效统计缓存
func (s *DrawService) invalidateStats(lotteryCode string) {
	if s.stats != nil {
		s.stats.InvalidateCache(lotteryCode)
	}
}

// ImportCSV 导入 CSV：解析 → 去重 → 入库
func (s *DrawService) ImportCSV(r io.Reader, lotteryCode string) (*importer.ParseResult, error) {
	cfg, err := s.lotterys.Get(lotteryCode)
	if err != nil {
		return nil, fmt.Errorf("彩种 %s 不存在", lotteryCode)
	}
	balls, err := parseBallSpec(cfg.BallSpec)
	if err != nil {
		return nil, err
	}
	cfg.Balls = balls

	res, err := importer.ParseCSV(r, cfg)
	if err != nil {
		return nil, err
	}

	// 去重：已存在的期号跳过
	var fresh []model.Draw
	skipped := 0
	for _, d := range res.Draws {
		ok, err := s.draws.Exists(d.LotteryCode, d.Issue)
		if err != nil {
			return nil, err
		}
		if ok {
			skipped++
			continue
		}
		fresh = append(fresh, d)
	}
	if err := s.draws.Create(fresh); err != nil {
		return nil, err
	}
	res.Inserted = len(fresh)
	res.Failed = append(res.Failed, fmt.Sprintf("去重跳过 %d 条（期号已存在）", skipped))
	s.invalidateStats(lotteryCode)
	return res, nil
}

func parseBallSpec(s string) ([]model.BallSpec, error) {
	var balls []model.BallSpec
	if err := json.Unmarshal([]byte(s), &balls); err != nil {
		return nil, fmt.Errorf("彩种配置解析失败: %w", err)
	}
	if len(balls) == 0 {
		return nil, fmt.Errorf("彩种配置为空")
	}
	return balls, nil
}

// List 查询
func (s *DrawService) List(q repository.DrawQuery) ([]model.Draw, int64, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 200 {
		q.PageSize = 50
	}
	return s.draws.List(q)
}

func (s *DrawService) Delete(id uint64) error {
	// 先取记录确认彩种，删除后精确失效对应缓存
	draw, err := s.draws.Get(id)
	if err != nil {
		return err
	}
	if err := s.draws.Delete(id); err != nil {
		return err
	}
	s.invalidateStats(draw.LotteryCode)
	return nil
}

func (s *DrawService) DeleteBatch(code string) (int64, error) {
	if code == "" {
		return 0, fmt.Errorf("缺少彩种代码")
	}
	n, err := s.draws.DeleteBatch(code)
	if err == nil {
		s.invalidateStats(code)
	}
	return n, err
}

// CheckResult 数据完整性检查结果
type CheckResult struct {
	Total      int      `json:"total"`
	Duplicates []string `json:"duplicates"` // 重复期号
	Gaps       []string `json:"gaps"`       // 缺期提示（期号断档）
	Ok         bool     `json:"ok"`
}

// Check 完整性检查：重复期号 + 期号断档
func (s *DrawService) Check(code string) (*CheckResult, error) {
	if code == "" {
		return nil, fmt.Errorf("缺少彩种代码")
	}
	draws, err := s.draws.ListAll(code)
	if err != nil {
		return nil, err
	}
	res := &CheckResult{Total: len(draws), Ok: true}
	seen := map[string]bool{}
	for _, d := range draws {
		if seen[d.Issue] {
			res.Duplicates = append(res.Duplicates, d.Issue)
			res.Ok = false
		}
		seen[d.Issue] = true
	}
	// 期号断档：仅在同位数、同年段内检查数字期号连续性（如 2026001..2026100）
	// 跨年或期号规则变更（如 pl3 26343 → 2027001）不判为断档
	type numIssue struct {
		n      int
		digits int
	}
	var issues []numIssue
	numeric := true
	for _, d := range draws {
		n := 0
		for _, c := range d.Issue {
			if c < '0' || c > '9' {
				numeric = false
				break
			}
			n = n*10 + int(c-'0')
		}
		if numeric {
			issues = append(issues, numIssue{n: n, digits: len(d.Issue)})
		}
	}
	if numeric && len(issues) > 1 {
		sort.Slice(issues, func(i, j int) bool { return issues[i].n < issues[j].n })
		for i := 1; i < len(issues); i++ {
			prev, cur := issues[i-1].n, issues[i].n
			if issues[i].digits != issues[i-1].digits || cur/1000 != prev/1000 {
				continue // 跨年或格式切换
			}
			if cur-prev > 1 {
				res.Gaps = append(res.Gaps, fmt.Sprintf("%d ~ %d 之间缺失 %d 期", prev, cur, cur-prev-1))
				res.Ok = false
			}
		}
	}
	return res, nil
}

// RecentDraws 最近开奖（总览用）
func (s *DrawService) RecentDraws(code string, limit int) ([]model.Draw, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	draws, _, err := s.draws.List(repository.DrawQuery{LotteryCode: code, Page: 1, PageSize: limit})
	return draws, err
}

// DrawListAll 全部数据（导出用）
func (s *DrawService) DrawListAll(code string) ([]model.Draw, error) {
	return s.draws.ListAll(code)
}

// 时间工具：避免 service 直接依赖 time（保留以便扩展）
var _ = time.Now

// ===== 自动抓取（数据源 → 校验 → 去重 → 入库）=====

// FetchResult 抓取结果（含日志字段，供 API 与调度器共用）
type FetchResult struct {
	Total       int      `json:"total"`       // 接口返回条数
	Inserted    int      `json:"inserted"`    // 实际入库条数
	Skipped     int      `json:"skipped"`     // 去重跳过条数
	Failed      []string `json:"failed"`      // 校验失败明细
	LatestIssue string   `json:"latest_issue"`
	LatestDate  string   `json:"latest_date"`
}

// Fetch 从官方数据源抓取最近 limit 期并入库（trigger: schedule / manual）
func (s *DrawService) Fetch(code string, limit int, trigger string) (*FetchResult, error) {
	log := &model.FetchLog{LotteryCode: code, Trigger: trigger, Status: "error"}

	cfg, err := s.lotterys.Get(code)
	if err != nil {
		return nil, fmt.Errorf("彩种 %s 不存在", code)
	}
	balls, err := parseBallSpec(cfg.BallSpec)
	if err != nil {
		return nil, err
	}
	cfg.Balls = balls

	draws, err := fetcher.Fetch(code, limit)
	if err != nil {
		log.Message = err.Error()
		s.writeFetchLog(log)
		return nil, err
	}
	log.Fetched = len(draws)

	// 复用导入管道的清洗/校验/去重逻辑
	res, err := importer.ParseDraws(draws, cfg)
	if err != nil {
		log.Message = err.Error()
		s.writeFetchLog(log)
		return nil, err
	}
	var fresh []model.Draw
	for _, d := range res.Draws {
		ok, err := s.draws.Exists(d.LotteryCode, d.Issue)
		if err != nil {
			return nil, err
		}
		if ok {
			log.Skipped++
			continue
		}
		fresh = append(fresh, d)
	}
	if len(fresh) > 0 {
		if err := s.draws.Create(fresh); err != nil {
			return nil, err
		}
	}
	log.Inserted = len(fresh)
	log.Invalid = len(res.Failed)
	s.invalidateStats(code)

	// 记录本次抓取到的最新期（接口按期号倒序返回）
	if len(draws) > 0 {
		log.LatestIssue = draws[0].Issue
		log.LatestDate = draws[0].DrawDate
	}
	log.Status = "ok"
	if len(res.Failed) > 0 {
		msg := fmt.Sprintf("%d 条无效", len(res.Failed))
		if len(msg) <= 256 {
			log.Message = msg
		}
	}
	s.writeFetchLog(log)

	return &FetchResult{
		Total:       log.Fetched,
		Inserted:    log.Inserted,
		Skipped:     log.Skipped,
		Failed:      res.Failed,
		LatestIssue: log.LatestIssue,
		LatestDate:  log.LatestDate,
	}, nil
}

// writeFetchLog 写入抓取日志并裁剪（每彩种保留 10 条）
func (s *DrawService) writeFetchLog(log *model.FetchLog) {
	if s.flog == nil {
		return
	}
	_ = s.flog.Create(log)
	s.flog.Trim(10)
}

// FetchLogs 最近抓取日志（自动更新状态用）
func (s *DrawService) FetchLogs() ([]model.FetchLog, error) {
	if s.flog == nil {
		return nil, nil
	}
	return s.flog.Recent(20)
}

// SupportedCodes 当前支持自动抓取的彩种代码
func (s *DrawService) SupportedCodes() []string {
	srcs := fetcher.SourceList()
	out := make([]string, 0, len(srcs))
	for _, src := range srcs {
		out = append(out, src.Code)
	}
	return out
}

// BackfillOne 历史回补单个彩种：分页抓满全部可得历史 → 去重入库
func (s *DrawService) BackfillOne(code string, maxTotal int) (*FetchResult, error) {
	cfg, err := s.lotterys.Get(code)
	if err != nil {
		return nil, fmt.Errorf("彩种 %s 不存在", code)
	}
	balls, err := parseBallSpec(cfg.BallSpec)
	if err != nil {
		return nil, err
	}
	cfg.Balls = balls

	draws, err := fetcher.Backfill(code, maxTotal)
	if err != nil {
		return nil, err
	}

	res, err := importer.ParseDraws(draws, cfg)
	if err != nil {
		return nil, err
	}
	var fresh []model.Draw
	skipped := 0
	// 分批去重查询（SQLite 单语句变量上限 ~999，批量 IN 需分块）
	const chunk = 500
	for i := 0; i < len(res.Draws); i += chunk {
		end := i + chunk
		if end > len(res.Draws) {
			end = len(res.Draws)
		}
		for _, d := range res.Draws[i:end] {
			ok, err := s.draws.Exists(d.LotteryCode, d.Issue)
			if err != nil {
				return nil, err
			}
			if ok {
				skipped++
				continue
			}
			fresh = append(fresh, d)
		}
	}
	if len(fresh) > 0 {
		if err := s.draws.Create(fresh); err != nil {
			return nil, err
		}
	}
	s.invalidateStats(code)

	out := &FetchResult{
		Total:    len(draws),
		Inserted: len(fresh),
		Skipped:  skipped,
		Failed:   res.Failed,
	}
	if len(draws) > 0 {
		out.LatestIssue = draws[0].Issue
		out.LatestDate = draws[0].DrawDate
	}
	return out, nil
}

// BackfillAll 全部可抓取彩种历史回补（串行，彩种间间隔防限流）
func (s *DrawService) BackfillAll(maxTotal int) (map[string]*FetchResult, error) {
	results := map[string]*FetchResult{}
	var lastErr error
	for i, code := range s.SupportedCodes() {
		if i > 0 {
			time.Sleep(800 * time.Millisecond)
		}
		res, err := s.BackfillOne(code, maxTotal)
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", code, err)
			continue
		}
		results[code] = res
	}
	return results, lastErr
}

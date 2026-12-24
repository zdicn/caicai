package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"caipiao/internal/cache"
	"caipiao/internal/model"
	"caipiao/internal/repository"
	"caipiao/internal/stats"
	"caipiao/internal/strategy"
)

// StatsService 数据分析业务编排（带统计结果缓存）
type StatsService struct {
	draws    *repository.DrawRepo
	lotterys *repository.LotteryRepo
	cache    *cache.StatsCache
}

func NewStatsService(draws *repository.DrawRepo, lotterys *repository.LotteryRepo, c *cache.StatsCache) *StatsService {
	if c == nil {
		c = cache.New(0) // 默认不过期，数据变更时显式失效
	}
	return &StatsService{draws: draws, lotterys: lotterys, cache: c}
}

// CacheStats 缓存命中率（监控用）
func (s *StatsService) CacheStats() (hits, misses int64, size int) {
	return s.cache.Stats()
}

// InvalidateCache 数据变更后失效指定彩种缓存
func (s *StatsService) InvalidateCache(lotteryCode string) {
	s.cache.InvalidateCode(lotteryCode)
}

// load 拉取彩种配置与数据（含日期过滤）
func (s *StatsService) load(req stats.StatsRequest) ([]model.Draw, *model.LotteryConfig, error) {
	cfg, err := s.lotterys.Get(req.LotteryCode)
	if err != nil {
		return nil, nil, fmt.Errorf("彩种 %s 不存在", req.LotteryCode)
	}
	balls, err := parseBallSpec(cfg.BallSpec)
	if err != nil {
		return nil, nil, err
	}
	cfg.Balls = balls

	draws, err := s.draws.ListAll(req.LotteryCode)
	if err != nil {
		return nil, nil, err
	}
	// 统计区间（window）：仅在没有显式 from/to 时生效，保持原有自定义区间兼容
	if req.Window != "" && req.From == "" && req.To == "" {
		switch req.Window {
		case "effective":
			req.From = stats.EffectiveFrom(req.LotteryCode)
		case "year":
			anchor := ""
			for _, d := range draws {
				if len(d.DrawDate) >= 10 && d.DrawDate[:10] > anchor {
					anchor = d.DrawDate[:10]
				}
			}
			if len(anchor) >= 4 {
				req.From = anchor[:4] + "-01-01"
			}
		case "recent200", "recent500":
			limit := 200
			if req.Window == "recent500" {
				limit = 500
			}
			if len(draws) > limit {
				draws = draws[len(draws)-limit:]
			}
		}
	}
	// 日期范围过滤
	if req.From != "" || req.To != "" {
		filtered := make([]model.Draw, 0, len(draws))
		for _, d := range draws {
			if req.From != "" && d.DrawDate < req.From {
				continue
			}
			if req.To != "" && d.DrawDate > req.To {
				continue
			}
			filtered = append(filtered, d)
		}
		draws = filtered
	}
	if len(draws) == 0 {
		return nil, nil, fmt.Errorf("无数据：请先导入开奖记录")
	}
	return draws, cfg, nil
}

// statsKey 缓存键：lottery:<code>:<kind>:<参数hash>
func statsKey(req stats.StatsRequest, kind string) string {
	return cache.MakeKey(req.LotteryCode, kind, map[string]string{
		"from":     req.From,
		"to":       req.To,
		"window":   req.Window,
		"position": fmt.Sprintf("%d", req.Position),
	})
}

// Frequency 频率统计（带缓存）
func (s *StatsService) Frequency(req stats.StatsRequest) (*stats.StatsResult, error) {
	key := statsKey(req, "freq")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.StatsResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Frequency(draws, cfg.Balls, req.Position)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	res.LotteryName = cfg.Name
	s.cache.Set(key, res)
	return res, nil
}

// Omission 遗漏统计（带缓存）
func (s *StatsService) Omission(req stats.StatsRequest) (*stats.StatsResult, error) {
	key := statsKey(req, "omit")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.StatsResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Omission(draws, cfg.Balls, req.Position)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	res.LotteryName = cfg.Name
	s.cache.Set(key, res)
	return res, nil
}

// Heat 冷热分布（基于频率，复用频率缓存）
func (s *StatsService) Heat(req stats.StatsRequest) (*stats.StatsResult, error) {
	return s.Frequency(req)
}

// Trend 走势数据（带缓存）
func (s *StatsService) Trend(req stats.StatsRequest) (*stats.TrendResult, error) {
	key := statsKey(req, "trend")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.TrendResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Trend(draws, cfg.Balls)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	res.LotteryName = cfg.Name
	s.cache.Set(key, res)
	return res, nil
}

// TimeTrend 时间聚合走势（当年/当月/当日，带缓存）
func (s *StatsService) TimeTrend(req stats.StatsRequest) (*stats.TimeTrendResult, error) {
	key := statsKey(req, "timetrend:"+req.Scope)
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.TimeTrendResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.TimeTrend(draws, cfg.Balls, req.Scope)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	res.LotteryName = cfg.Name
	s.cache.Set(key, res)
	return res, nil
}

// Shape 奇偶/大小形态（带缓存）
func (s *StatsService) Shape(req stats.StatsRequest) (*stats.ShapeResult, error) {
	key := statsKey(req, "shape")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.ShapeResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Shape(draws, cfg.Balls, req.Position)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	s.cache.Set(key, res)
	return res, nil
}

// Combo 组合分析（连号/重号/跨度，带缓存）
func (s *StatsService) Combo(req stats.StatsRequest) (*stats.ComboResult, error) {
	key := statsKey(req, "combo")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.ComboResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Combo(draws, cfg.Balls)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	s.cache.Set(key, res)
	return res, nil
}

// ===== 科学概率计算（带缓存）=====

// ChiSquare 卡方拟合优度检验（带缓存）
func (s *StatsService) ChiSquare(req stats.StatsRequest) (*stats.ChiSquareResult, error) {
	key := statsKey(req, "chisq")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.ChiSquareResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.ChiSquare(draws, cfg.Balls, req.Position)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	s.cache.Set(key, res)
	return res, nil
}

// Deviation 号码偏离度（带缓存）
func (s *StatsService) Deviation(req stats.StatsRequest) (*stats.DeviationResult, error) {
	key := statsKey(req, "deviation")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.DeviationResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Deviation(draws, cfg.Balls, req.Position)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	s.cache.Set(key, res)
	return res, nil
}

// Rolling 滚动窗口出现率（带缓存）
func (s *StatsService) Rolling(req stats.StatsRequest) (*stats.RollingResult, error) {
	key := statsKey(req, "rolling")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.RollingResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Rolling(draws, cfg.Balls, 10, req.Position)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	s.cache.Set(key, res)
	return res, nil
}

// SumDist 和值/跨度分布（带缓存）
func (s *StatsService) SumDist(req stats.StatsRequest) (*stats.SumDistResult, error) {
	key := statsKey(req, "sumdist")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.SumDistResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.SumDist(draws, cfg.Balls)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	s.cache.Set(key, res)
	return res, nil
}

// ===== 回测与模拟（带缓存）=====

// Backtest 历史回测（带缓存，参数含 train/seed/strategy）
func (s *StatsService) Backtest(req stats.StatsRequest, train float64, seed int64, strategy string) (*stats.BacktestResult, error) {
	key := cache.MakeKey(req.LotteryCode, "backtest", map[string]string{
		"from": req.From, "to": req.To, "window": req.Window,
		"train": fmt.Sprintf("%.2f", train), "seed": fmt.Sprintf("%d", seed),
		"strategy": strategy,
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.BacktestResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Backtest(draws, cfg.Balls, train, seed, strategy)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	s.cache.Set(key, res)
	return res, nil
}

// Simulate 蒙特卡洛模拟（带缓存，参数含 sims/perDraw/seed）
func (s *StatsService) Simulate(req stats.StatsRequest, sims, perDraw int, seed int64) (*stats.SimulateResult, error) {
	key := cache.MakeKey(req.LotteryCode, "simulate", map[string]string{
		"from": req.From, "to": req.To, "window": req.Window,
		"sims": fmt.Sprintf("%d", sims), "per_draw": fmt.Sprintf("%d", perDraw), "seed": fmt.Sprintf("%d", seed),
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.SimulateResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Simulate(draws, cfg.Balls, sims, perDraw, seed)
	if err != nil {
		return nil, err
	}
	res.LotteryCode = cfg.Code
	s.cache.Set(key, res)
	return res, nil
}

// State 真实逐期走线与当前状态（带缓存）
func (s *StatsService) State(req stats.StatsRequest) (*stats.StateResult, error) {
	key := cache.MakeKey(req.LotteryCode, "state", map[string]string{
		"window": req.Window,
		"limit":  fmt.Sprintf("%d", req.Limit),
		"from":   req.From,
		"to":     req.To,
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.StateResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.State(draws, cfg.Balls, req)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// Audit 随机性与漂移体检（带缓存）
func (s *StatsService) Audit(req stats.StatsRequest) (*stats.AuditResult, error) {
	key := statsKey(req, "audit")
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.AuditResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.Audit(draws, cfg.Balls, req)
	if err != nil {
		return nil, err
	}
	res.LotteryName = cfg.Name
	s.cache.Set(key, res)
	return res, nil
}

// ScopeResult 当前统计口径元信息（供全站口径条统一展示）
type ScopeResult struct {
	LotteryCode   string `json:"lottery_code"`
	Window        string `json:"window"`
	TotalDraws    int    `json:"total_draws"`
	From          string `json:"from"`
	To            string `json:"to"`
	LatestIssue   string `json:"latest_issue"`
	LatestDate    string `json:"latest_date"`
	EffectiveFrom string `json:"effective_from"`
}

// Scope 按当前统计区间返回样本量、起止日期与最新期号（带缓存）
func (s *StatsService) Scope(req stats.StatsRequest) (*ScopeResult, error) {
	key := cache.MakeKey(req.LotteryCode, "scope", map[string]string{
		"from": req.From, "to": req.To, "window": req.Window,
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*ScopeResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	from, to := draws[0].DrawDate, draws[0].DrawDate
	latestIssue, latestDate := draws[0].Issue, draws[0].DrawDate
	for _, d := range draws {
		if d.DrawDate != "" && d.DrawDate < from {
			from = d.DrawDate
		}
		if d.DrawDate != "" && d.DrawDate > to {
			to = d.DrawDate
		}
		if d.DrawDate >= latestDate {
			latestDate, latestIssue = d.DrawDate, d.Issue
		}
	}
	res := &ScopeResult{
		LotteryCode:   cfg.Code,
		Window:        req.Window,
		TotalDraws:    len(draws),
		From:          from,
		To:            to,
		LatestIssue:   latestIssue,
		LatestDate:    latestDate,
		EffectiveFrom: stats.EffectiveFrom(cfg.Code),
	}
	s.cache.Set(key, res)
	return res, nil
}

// CompoundOdds 小复式/大复式精确概率对照（只依赖球位规格，带缓存）
func (s *StatsService) CompoundOdds(lotteryCode string) (*stats.CompoundOddsResult, error) {
	key := cache.MakeKey(lotteryCode, "compound-odds", nil)
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.CompoundOddsResult), nil
	}
	cfg, err := s.lotterys.Get(lotteryCode)
	if err != nil {
		return nil, fmt.Errorf("彩种 %s 不存在", lotteryCode)
	}
	balls, err := parseBallSpec(cfg.BallSpec)
	if err != nil {
		return nil, err
	}
	res, err := stats.CompoundOdds(cfg.Code, cfg.Name, balls)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// Payout 单注成本、官方奖级奖金与回报率（只依赖球位规格，带缓存）
func (s *StatsService) Payout(lotteryCode string) (*stats.PayoutResult, error) {
	key := cache.MakeKey(lotteryCode, "payout", nil)
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.PayoutResult), nil
	}
	cfg, err := s.lotterys.Get(lotteryCode)
	if err != nil {
		return nil, fmt.Errorf("彩种 %s 不存在", lotteryCode)
	}
	balls, err := parseBallSpec(cfg.BallSpec)
	if err != nil {
		return nil, err
	}
	res, err := stats.PayoutOdds(cfg.Code, cfg.Name, balls)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// Verify 前向留样核验（按策略参数生成每期单式，带缓存）
func (s *StatsService) Verify(req stats.StatsRequest, rounds int, fromDate string, sc strategy.Config) (*stats.VerifyResult, error) {
	sc = sc.Normalize()
	cfgJSON, _ := json.Marshal(sc)
	key := cache.MakeKey(req.LotteryCode, "verify", map[string]string{
		"from": req.From, "to": req.To, "window": req.Window,
		"start": fromDate, "rounds": fmt.Sprintf("%d", rounds),
		"cfg": string(cfgJSON),
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.VerifyResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.VerifyWithConfig(draws, cfg.Balls, req, rounds, fromDate, sc)
	if err != nil {
		return nil, err
	}
	res.LotteryName = cfg.Name
	s.cache.Set(key, res)
	return res, nil
}

// CoverLab 旋转矩阵缩水覆盖对照实验（带缓存）
func (s *StatsService) CoverLab(req stats.CoverLabRequest) (*stats.CoverLabResult, error) {
	key := cache.MakeKey(req.LotteryCode, "cover-lab", map[string]string{
		"rounds": fmt.Sprintf("%d", req.Rounds), "start": req.FromDate,
		"pool": fmt.Sprintf("%d", req.PoolSize), "budget": fmt.Sprintf("%d", req.TicketBudget),
		"keep": fmt.Sprintf("%d", req.KeepMain), "mode": req.PoolMode,
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.CoverLabResult), nil
	}
	draws, cfg, err := s.load(stats.StatsRequest{LotteryCode: req.LotteryCode})
	if err != nil {
		return nil, err
	}
	res, err := stats.CoverLab(draws, cfg.Balls, req)
	if err != nil {
		return nil, err
	}
	res.LotteryName = cfg.Name
	s.cache.Set(key, res)
	return res, nil
}

// CoverExact GET /api/v1/stats/cover-exact 缩水票组的精确奖级分布与 ROI
func (s *StatsService) CoverExact(code string, req stats.CoverLabRequest) (*stats.CoverExactResult, error) {
	key := cache.MakeKey(code, "cover-exact", map[string]string{
		"rounds": fmt.Sprintf("%d", req.Rounds), "start": req.FromDate,
		"pool": fmt.Sprintf("%d", req.PoolSize), "budget": fmt.Sprintf("%d", req.TicketBudget),
		"keep": fmt.Sprintf("%d", req.KeepMain), "mode": req.PoolMode,
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.CoverExactResult), nil
	}
	draws, cfg, err := s.load(stats.StatsRequest{LotteryCode: code})
	if err != nil {
		return nil, err
	}
	res, err := stats.CoverExactFromDraws(code, draws, cfg.Balls, req)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// ChaseLab GET /api/v1/stats/chase-lab 追号回本审计
func (s *StatsService) ChaseLab(code string, ticketsPerStep int, multiplier float64, steps int) (*stats.ChaseLabResult, error) {
	if ticketsPerStep < 1 {
		ticketsPerStep = 1
	}
	if multiplier < 1 {
		multiplier = 2
	}
	if steps < 1 {
		steps = 6
	}
	key := cache.MakeKey(code, "chase-lab", map[string]string{
		"tickets": fmt.Sprintf("%d", ticketsPerStep), "mult": fmt.Sprintf("%.2f", multiplier), "steps": fmt.Sprintf("%d", steps),
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.ChaseLabResult), nil
	}
	draws, cfg, err := s.load(stats.StatsRequest{LotteryCode: code})
	if err != nil {
		return nil, err
	}
	res, err := stats.ChaseLab(draws, cfg.Balls, stats.StatsRequest{LotteryCode: code}, ticketsPerStep, multiplier, steps)
	if err != nil {
		return nil, err
	}
	res.LotteryName = cfg.Name
	s.cache.Set(key, res)
	return res, nil
}

// ParamLab 策略参数精确理论敏感性实验：取最近 samples 期真实期号作为截止点，
// 用生产同源算法与精确组合理论评估各参数对期级覆盖的影响。
func (s *StatsService) ParamLab(code string, cfg strategy.Config, samples int) (*stats.ParamLabResult, error) {
	if samples < 1 {
		samples = 8
	}
	if samples > 30 {
		samples = 30
	}
	cfg = cfg.Normalize()
	key := cache.MakeKey(code, "param-lab", map[string]string{
		"samples": fmt.Sprintf("%d", samples), "cfg": ConfigFingerprint(cfg),
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.ParamLabResult), nil
	}
	draws, lcfg, err := s.load(stats.StatsRequest{LotteryCode: code})
	if err != nil {
		return nil, err
	}
	sort.Slice(draws, func(i, j int) bool {
		if draws[i].DrawDate != draws[j].DrawDate {
			return draws[i].DrawDate < draws[j].DrawDate
		}
		return draws[i].Issue < draws[j].Issue
	})
	if len(draws) == 0 {
		return nil, fmt.Errorf("彩种 %s 无开奖数据", code)
	}
	if len(draws) > samples {
		draws = draws[len(draws)-samples:]
	}
	cutoffs := make([]string, 0, len(draws))
	for _, d := range draws {
		cutoffs = append(cutoffs, d.Issue)
	}
	res, err := stats.ParamLab(code, lcfg.Name, lcfg.Balls, cutoffs, cfg)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// CommunityLab 社区策略对撞实验（严格前向留样 + 精确理论 + BH-FDR）
func (s *StatsService) CommunityLab(req stats.StatsRequest, rounds, pickCount int) (*stats.CommunityLabResult, error) {
	if rounds < 1 {
		rounds = 60
	}
	if rounds > 150 {
		rounds = 150
	}
	if pickCount < 1 {
		pickCount = 5
	}
	if pickCount > 16 {
		pickCount = 16
	}
	key := cache.MakeKey(req.LotteryCode, "community-lab", map[string]string{
		"window": req.Window, "from": req.From, "to": req.To,
		"rounds": fmt.Sprintf("%d", rounds), "pick_count": fmt.Sprintf("%d", pickCount),
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.CommunityLabResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.CommunityLab(draws, cfg.Balls, req, rounds, req.From, pickCount)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// DantuoLab 胆拖结构精确分析与预算优化
func (s *StatsService) DantuoLab(req stats.StatsRequest, frontPool, backPool []int, budget, maxTickets int) (*stats.DantuoLabResult, error) {
	if budget < 0 {
		budget = 0
	}
	if maxTickets < 0 {
		maxTickets = 0
	}
	key := cache.MakeKey(req.LotteryCode, "dantuo-lab", map[string]string{
		"front": fmt.Sprintf("%v", frontPool), "back": fmt.Sprintf("%v", backPool),
		"budget": fmt.Sprintf("%d", budget), "max_tickets": fmt.Sprintf("%d", maxTickets),
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.DantuoLabResult), nil
	}
	draws, cfg, err := s.load(stats.StatsRequest{LotteryCode: req.LotteryCode})
	if err != nil {
		return nil, err
	}
	res, err := stats.DantuoLab(draws, cfg.Balls, req, frontPool, backPool, budget, maxTickets)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// BettingLab 倍投/追号资金曲线审计与分奖稀释
func (s *StatsService) BettingLab(req stats.StatsRequest, baseTickets, multiplier, maxSteps, rounds int) (*stats.BettingLabResult, error) {
	if baseTickets < 1 {
		baseTickets = 1
	}
	if multiplier < 1 {
		multiplier = 2
	}
	if maxSteps < 1 {
		maxSteps = 6
	}
	if rounds < 1 {
		rounds = 100
	}
	key := cache.MakeKey(req.LotteryCode, "betting-lab", map[string]string{
		"base": fmt.Sprintf("%d", baseTickets), "mult": fmt.Sprintf("%d", multiplier),
		"steps": fmt.Sprintf("%d", maxSteps), "rounds": fmt.Sprintf("%d", rounds),
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.BettingLabResult), nil
	}
	draws, cfg, err := s.load(req)
	if err != nil {
		return nil, err
	}
	res, err := stats.BettingLab(draws, cfg.Balls, req, baseTickets, multiplier, maxSteps, rounds)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// CompoundExact GET /api/v1/stats/compound-exact 复式精确解码
func (s *StatsService) CompoundExact(code string, poolSizes []int) (*stats.CompoundDecodeResult, error) {
	key := cache.MakeKey(code, "compound-exact", map[string]string{"pool": fmt.Sprintf("%v", poolSizes)})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.CompoundDecodeResult), nil
	}
	draws, cfg, err := s.load(stats.StatsRequest{LotteryCode: code})
	if err != nil {
		return nil, err
	}
	date := ""
	if len(draws) > 0 {
		sorted := append([]model.Draw(nil), draws...)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].DrawDate != sorted[j].DrawDate {
				return sorted[i].DrawDate < sorted[j].DrawDate
			}
			return sorted[i].Issue < sorted[j].Issue
		})
		date = sorted[len(sorted)-1].DrawDate
	}
	if len(poolSizes) == 0 {
		// 默认小复式档位：各球位 +1 码
		poolSizes = make([]int, len(cfg.Balls))
		for i, b := range cfg.Balls {
			poolSizes[i] = b.Count + 1
		}
	}
	res, err := stats.CompoundExactDecode(code, date, cfg.Name, cfg.Balls, poolSizes)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// SplitLab GET /api/v1/stats/split-lab 拆单结构优化
func (s *StatsService) SplitLab(code string, poolSizes []int, budget int) (*stats.SplitLabResult, error) {
	key := cache.MakeKey(code, "split-lab", map[string]string{
		"pool": fmt.Sprintf("%v", poolSizes), "budget": fmt.Sprintf("%d", budget),
	})
	if v, ok := s.cache.Get(key); ok {
		return v.(*stats.SplitLabResult), nil
	}
	draws, cfg, err := s.load(stats.StatsRequest{LotteryCode: code})
	if err != nil {
		return nil, err
	}
	date := ""
	if len(draws) > 0 {
		sorted := append([]model.Draw(nil), draws...)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].DrawDate != sorted[j].DrawDate {
				return sorted[i].DrawDate < sorted[j].DrawDate
			}
			return sorted[i].Issue < sorted[j].Issue
		})
		date = sorted[len(sorted)-1].DrawDate
	}
	if len(poolSizes) == 0 {
		poolSizes = make([]int, len(cfg.Balls))
		for i, b := range cfg.Balls {
			poolSizes[i] = b.Count + 1
		}
	}
	res, err := stats.SplitLab(code, date, cfg.Balls, poolSizes, budget)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, res)
	return res, nil
}

// 时间工具：避免 service 直接依赖 time（保留以便扩展）
var _ = time.Now

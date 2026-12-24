package service

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"caipiao/internal/repository"
	"caipiao/internal/strategy"
)

// Scheduler 数据自动更新调度器
//
// 策略：
//   - 每日定时（默认 21:00，可配 auto_update_time / auto_update_enabled）
//   - 启动补抓：距上次成功抓取超过阈值（默认 6 小时）才补抓，避免频繁重启重复请求
//   - 单飞锁：同一时刻只允许一轮抓取，手动/定时/启动补抓互斥
//   - 彩种间串行 + 间隔，避免触发官网限流
type Scheduler struct {
	draws     *DrawService
	flog      *repository.FetchLogRepo
	cfg       SchedulerConfig
	ledger       *LedgerService          // 前瞻台账（可为 nil）
	ledgerConfig func() strategy.Config // 冻结方案使用的实时策略配置

	mu   sync.Mutex
	once bool // 单飞：是否有抓取在进行

	stateMu sync.RWMutex
	state   UpdateState
}

// SchedulerConfig 调度配置
type SchedulerConfig struct {
	Enabled     bool   // 是否启用定时自动更新
	DailyTime   string // 每日抓取时刻 HH:MM（本地时区）
	Limit       int    // 每次抓取期数（增量更新：官网只返回最近 N 期）
	CatchUpGap  time.Duration
	MaxBackfill int // 历史回补上限（每彩种最多入库期数）
}

// UpdateState 最近一轮自动更新的状态（内存态）
type UpdateState struct {
	Running   bool                    `json:"running"`     // 是否正在抓取
	LastRunAt string                  `json:"last_run_at"` // 最近一轮开始时间（RFC3339）
	LastError string                  `json:"last_error"`  // 最近一轮错误（空为正常）
	Results   map[string]*FetchResult `json:"results"`     // 彩种 → 最近一轮结果
}

// NewScheduler 创建调度器（不自动启动）
func NewScheduler(draws *DrawService, flog *repository.FetchLogRepo, cfg SchedulerConfig) *Scheduler {
	if cfg.Limit <= 0 || cfg.Limit > 1000 {
		cfg.Limit = 30
	}
	if cfg.CatchUpGap <= 0 {
		cfg.CatchUpGap = 6 * time.Hour
	}
	if cfg.MaxBackfill <= 0 {
		cfg.MaxBackfill = 5000
	}
	return &Scheduler{draws: draws, flog: flog, cfg: cfg, state: UpdateState{Results: map[string]*FetchResult{}}}
}

// SetLedger 注入前瞻台账钩子：每轮抓取结束后自动结算旧方案并冻结当前 cutoff 的下一期。
// cfgProvider 每次冻结时读取当前生效策略配置，使前端调参无需重启即可生效。
func (s *Scheduler) SetLedger(l *LedgerService, cfgProvider func() strategy.Config) {
	s.ledger = l
	s.ledgerConfig = cfgProvider
}

// Start 启动后台调度循环（非阻塞）
func (s *Scheduler) Start() {
	go s.loop()
	// 启动补抓（异步，不阻塞服务启动）
	go s.CatchUp()
}

func (s *Scheduler) loop() {
	for {
		next := s.nextRunTime()
		wait := time.Until(next)
		if wait < time.Minute {
			wait = time.Minute
		}
		time.Sleep(wait)
		if s.cfg.Enabled {
			s.runAll("schedule")
		}
	}
}

// nextRunTime 计算下一个每日抓取时刻
func (s *Scheduler) nextRunTime() time.Time {
	h, m, err := parseHHMM(s.cfg.DailyTime)
	if err != nil {
		h, m = 21, 0
	}
	now := time.Now()
	next := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

func parseHHMM(v string) (int, int, error) {
	var h, m int
	if n, err := fmt.Sscanf(v, "%d:%d", &h, &m); err != nil || n != 2 {
		return 0, 0, errors.New("非法时间格式")
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, errors.New("时间超出范围")
	}
	return h, m, nil
}

// CatchUp 启动补抓：距上次成功抓取超过阈值才执行
func (s *Scheduler) CatchUp() {
	last, err := s.lastSuccessTime()
	if err != nil {
		log.Printf("[auto-update] 读取抓取历史失败: %v", err)
		return
	}
	if !last.IsZero() && time.Since(last) < s.cfg.CatchUpGap {
		return
	}
	s.runAll("startup")
}

func (s *Scheduler) lastSuccessTime() (time.Time, error) {
	if s.flog == nil {
		return time.Time{}, nil
	}
	logs, err := s.flog.Recent(50)
	if err != nil {
		return time.Time{}, err
	}
	for _, l := range logs {
		if l.Status == "ok" {
			return l.CreatedAt, nil
		}
	}
	return time.Time{}, nil
}

// runAll 抓取全部可抓取彩种（串行 + 间隔；单飞锁互斥）
func (s *Scheduler) runAll(trigger string) {
	if !s.acquire() {
		return
	}
	defer s.release()

	s.setState(func(st *UpdateState) {
		st.Running = true
		st.LastRunAt = time.Now().Format(time.RFC3339)
		st.LastError = ""
		st.Results = map[string]*FetchResult{}
	})

	codes := s.draws.SupportedCodes()
	for i, code := range codes {
		if i > 0 {
			time.Sleep(800 * time.Millisecond) // 官网限流保护
		}
		res, err := s.draws.Fetch(code, s.cfg.Limit, trigger)
		if err != nil {
			s.setState(func(st *UpdateState) { st.LastError = code + ": " + err.Error() })
			continue
		}
		s.setState(func(st *UpdateState) { st.Results[code] = res })
	}
	if s.ledger != nil {
		cfg := strategy.Default()
		if s.ledgerConfig != nil {
			cfg = s.ledgerConfig()
		}
		if err := s.ledger.SettleAndFreeze(cfg); err != nil {
			log.Printf("[ledger] 自动结算/冻结失败: %v", err)
		}
	}
	log.Printf("[auto-update] %s 轮完成：%d 个彩种", trigger, len(codes))
}

// Status 当前状态（供 API）
// Results map 必须深拷贝：runAll 在锁内写 map，HTTP JSON 序列化在锁外遍历 map，
// 共享同一 map 会触发 concurrent map iteration and map write 崩溃。
func (s *Scheduler) Status() UpdateState {
	s.stateMu.RLock()
	st := s.state
	if st.Results != nil {
		cp := make(map[string]*FetchResult, len(st.Results))
		for k, v := range st.Results {
			if v != nil {
				clone := *v
				cp[k] = &clone
			}
		}
		st.Results = cp
	}
	s.stateMu.RUnlock()
	s.mu.Lock()
	st.Running = s.once
	s.mu.Unlock()
	return st
}

func (s *Scheduler) setState(fn func(*UpdateState)) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	fn(&s.state)
}

func (s *Scheduler) acquire() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.once {
		return false
	}
	s.once = true
	return true
}

func (s *Scheduler) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.once = false
}

// TriggerNow 手动触发一轮全量更新（异步执行；返回当前状态快照。
// 若已有轮次在进行则直接返回，不重复触发）
func (s *Scheduler) TriggerNow() UpdateState {
	s.mu.Lock()
	busy := s.once
	s.mu.Unlock()
	if !busy {
		go s.runAll("manual")
	}
	return s.Status()
}

// Backfill 历史回补：每彩种抓满全部可得历史并去重入库（同步执行，首次使用）
func (s *Scheduler) Backfill() (map[string]*FetchResult, error) {
	if !s.acquire() {
		return nil, errors.New("已有更新在进行，请稍后再试")
	}
	defer s.release()

	results, err := s.draws.BackfillAll(s.cfg.MaxBackfill)
	s.setState(func(st *UpdateState) {
		if err != nil {
			st.LastError = err.Error()
		}
		for code, res := range results {
			st.Results[code] = res
		}
	})
	log.Printf("[auto-update] 历史回补完成：%d 个彩种", len(results))
	return results, err
}

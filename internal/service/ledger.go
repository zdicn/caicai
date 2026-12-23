package service

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"time"

	"caipiao/internal/model"
	"caipiao/internal/repository"
	"caipiao/internal/stats"
	"caipiao/internal/strategy"
)

// LedgerService 前瞻留样审计台账：开奖前冻结组号与参数指纹，开奖后按原记录结算。
// 与 /stats/verify 的区别：verify 是按日期回溯复算（可重复），ledger 是真实前瞻留痕
// （冻结后不可修改），用于积累无事后选择偏差的独立样本。
type LedgerService struct {
	draws    *repository.DrawRepo
	lotterys *repository.LotteryRepo
	ledger   *repository.LedgerRepo
}

func NewLedgerService(draws *repository.DrawRepo, lotterys *repository.LotteryRepo, ledger *repository.LedgerRepo) *LedgerService {
	return &LedgerService{draws: draws, lotterys: lotterys, ledger: ledger}
}

type LedgerSummary struct {
	LotteryCode        string         `json:"lottery_code,omitempty"`
	PendingCount       int            `json:"pending_count"`
	SettledCount       int            `json:"settled_count"`
	WonRounds          int            `json:"won_rounds"`
	RoundWinRate       float64        `json:"round_win_rate"`
	WilsonCI           [2]float64     `json:"wilson_ci"`
	ExactExpectedWins  float64        `json:"exact_expected_wins"` // 冻结时理论期望中奖期数之和
	ExactTheoryP       float64        `json:"exact_theory_p"`      // 相对精确理论零假设的泊松二项双侧 p
	TotalPicks         int            `json:"total_picks"`
	WinTickets         int            `json:"win_tickets"`
	HitRate            float64        `json:"hit_rate"`
	TotalCost          int64          `json:"total_cost"`
	TotalPayout        float64        `json:"total_payout"`
	ROI                float64        `json:"roi"`
	ConfigFingerprints map[string]int `json:"config_fingerprints"` // 各策略参数版本贡献的结算期数
}

// ConfigFingerprint 策略配置指纹（规范化 JSON 的 FNV-1a 32 位）
func ConfigFingerprint(cfg strategy.Config) string {
	b, _ := json.Marshal(cfg.Normalize())
	h := fnv.New32a()
	_, _ = h.Write(b)
	return fmt.Sprintf("%08x", h.Sum32())
}

// freezeOne 对单个彩种冻结「当前库中最新已开奖期号之后」的一期方案（幂等）。
func (s *LedgerService) freezeOne(code string, cfg strategy.Config) (*model.LedgerEntry, error) {
	lcfg, err := s.lotterys.Get(code)
	if err != nil {
		return nil, fmt.Errorf("彩种 %s 不存在", code)
	}
	balls, err := parseBallSpec(lcfg.BallSpec)
	if err != nil {
		return nil, err
	}
	draws, err := s.draws.ListAll(code)
	if err != nil {
		return nil, err
	}
	if len(draws) == 0 {
		return nil, fmt.Errorf("彩种 %s 无开奖数据，无法冻结", code)
	}
	sort.Slice(draws, func(i, j int) bool {
		if draws[i].DrawDate != draws[j].DrawDate {
			return draws[i].DrawDate < draws[j].DrawDate
		}
		return draws[i].Issue < draws[j].Issue
	})
	last := draws[len(draws)-1]
	cutoff := last.Issue

	ok, err := s.ledger.HasCutoff(code, cutoff)
	if err != nil {
		return nil, err
	}
	if ok {
		return s.ledger.GetByCutoff(code, cutoff)
	}

	cfg = cfg.Normalize()
	cfgJSON, _ := json.Marshal(cfg)
	picks := stats.GeneratePicksForCutoff(code, balls, cutoff, cfg)
	picksJSON, _ := json.Marshal(picks)
	theory, err := stats.ExactTheoryOf(code, "", balls, picks, nil)
	if err != nil {
		return nil, err
	}
	entry := &model.LedgerEntry{
		LotteryCode:  code,
		CutoffIssue:  cutoff,
		TargetIssue:  nextIssue(cutoff),
		CutoffDraws:  len(draws),
		Strategy:     cfg.Strategy,
		ConfigJSON:   string(cfgJSON),
		ConfigHash:   ConfigFingerprint(cfg),
		PicksJSON:    string(picksJSON),
		Picks:        picks,
		PickCount:    len(picks),
		ExactWinProb: theory.ExactRoundWinProb,
		Status:       "pending",
		Cost:         int64(len(picks)) * int64(stats.TicketPrice),
		CreatedAt:    time.Now(),
	}
	if err := s.ledger.Create(entry); err != nil {
		return nil, err
	}
	return entry, nil
}

// nextIssue 由当前期号推测下一期期号（仅作界面展示；结算严格按 cutoff 之后的首条新开奖）
func nextIssue(issue string) string {
	for i := len(issue) - 1; i >= 0; i-- {
		if issue[i] >= '0' && issue[i] <= '9' {
			continue
		}
		prefix, tail := issue[:i+1], issue[i+1:]
		n, err := strconv.Atoi(tail)
		if err != nil {
			return ""
		}
		return fmt.Sprintf("%s%0*d", prefix, len(tail), n+1)
	}
	n, err := strconv.Atoi(issue)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%0*d", len(issue), n+1)
}

// Freeze 冻结下一期方案；code 为空时冻结全部 5 个彩种。已冻结的 cutoff 不重复生成。
func (s *LedgerService) Freeze(code string, cfg strategy.Config) ([]model.LedgerEntry, error) {
	codes := []string{"ssq", "dlt", "fc3d", "pl3", "qlc"}
	if code != "" {
		codes = []string{code}
	}
	cfg = cfg.Normalize()
	out := make([]model.LedgerEntry, 0, len(codes))
	for _, c := range codes {
		e, err := s.freezeOne(c, cfg)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, nil
}

// Settle 结算全部待核验记录：按冻结时的 cutoff 找到之后的首期开奖，按原组号核算。
func (s *LedgerService) Settle(code string) (int, error) {
	pending, err := s.ledger.Pending(code)
	if err != nil {
		return 0, err
	}
	done := 0
	now := time.Now()
	for _, e := range pending {
		lcfg, err := s.lotterys.Get(e.LotteryCode)
		if err != nil {
			continue
		}
		balls, err := parseBallSpec(lcfg.BallSpec)
		if err != nil {
			continue
		}
		var picks [][][]int
		if err := json.Unmarshal([]byte(e.PicksJSON), &picks); err != nil {
			continue
		}
		draws, err := s.draws.ListAll(e.LotteryCode)
		if err != nil {
			continue
		}
		idx := -1
		for i, d := range draws {
			if d.Issue == e.CutoffIssue {
				idx = i
				break
			}
		}
		if idx < 0 || idx+1 >= len(draws) {
			continue // 目标期尚未开奖
		}
		target := draws[idx+1]
		ev, err := stats.EvaluatePicks(e.LotteryCode, target.DrawDate, balls, picks, target)
		if err != nil {
			continue
		}
		e.Status = "settled"
		e.Won = ev.Won
		e.BestRank = ev.BestRank
		e.BestPrize = ev.BestPrize
		e.WinTickets = ev.WinTickets
		e.Payout = ev.Payout
		e.FloatingPayout = ev.FloatingPayout
		e.SettledIssue = target.Issue
		e.ActualNumbers = target.Numbers
		if target.Special != "" {
			e.ActualNumbers += "|" + target.Special
		}
		e.SettledAt = &now
		if err := s.ledger.Save(&e); err != nil {
			return done, err
		}
		done++
	}
	return done, nil
}

// SettleAndFreeze 抓取完成后的自动钩子：先结算已开奖的旧冻结，再冻结当前 cutoff 的下一期。
func (s *LedgerService) SettleAndFreeze(cfg strategy.Config) error {
	if _, err := s.Settle(""); err != nil {
		return err
	}
	_, err := s.Freeze("", cfg)
	return err
}

// List 台账明细（附带解析后的冻结组号）
func (s *LedgerService) List(code string, limit int) ([]model.LedgerEntry, error) {
	out, err := s.ledger.List(code, limit)
	if err != nil {
		return nil, err
	}
	for i := range out {
		_ = json.Unmarshal([]byte(out[i].PicksJSON), &out[i].Picks)
	}
	return out, nil
}

// Summary 前瞻样本的汇总统计与精确理论对比
func (s *LedgerService) Summary(code string) (*LedgerSummary, error) {
	entries, err := s.ledger.List(code, 500)
	if err != nil {
		return nil, err
	}
	res := &LedgerSummary{LotteryCode: code, ConfigFingerprints: map[string]int{}}
	ps := []float64{}
	for _, e := range entries {
		if e.Status == "pending" {
			res.PendingCount++
			continue
		}
		res.SettledCount++
		res.TotalPicks += e.PickCount
		res.WinTickets += e.WinTickets
		res.TotalCost += e.Cost
		res.TotalPayout += e.Payout
		if e.Won {
			res.WonRounds++
		}
		ps = append(ps, e.ExactWinProb)
		res.ExactExpectedWins += e.ExactWinProb
		res.ConfigFingerprints[e.ConfigHash]++
	}
	if res.SettledCount > 0 {
		res.RoundWinRate = round4(float64(res.WonRounds) / float64(res.SettledCount))
		res.WilsonCI = stats.RoundWinWilsonCI(res.WonRounds, res.SettledCount)
		res.ExactTheoryP = stats.ExactTheoryPValue(ps, res.WonRounds)
		res.ExactExpectedWins = round4(res.ExactExpectedWins)
	}
	if res.TotalPicks > 0 {
		res.HitRate = round4(float64(res.WinTickets) / float64(res.TotalPicks))
	}
	if res.TotalCost > 0 {
		res.ROI = round6(res.TotalPayout / float64(res.TotalCost))
	}
	return res, nil
}

func round4(v float64) float64 { return float64(int(v*10000+0.5)) / 10000 }
func round6(v float64) float64 { return float64(int(v*1000000+0.5)) / 1000000 }

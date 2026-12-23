package model

import "time"

// LedgerEntry 前瞻留样审计台账：开奖前冻结组号与策略指纹，开奖后按原记录结算。
// 唯一键 (lottery_code, cutoff_issue) 保证同一数据截止期号只冻结一次，
// 重复调用 Freeze 不会覆写已冻结的方案（杜绝事后挑方案）。
type LedgerEntry struct {
	ID             uint64     `gorm:"primaryKey" json:"id"`
	LotteryCode    string     `gorm:"size:16;not null;uniqueIndex:idx_ledger_cutoff" json:"lottery_code"`
	CutoffIssue    string     `gorm:"size:16;not null;uniqueIndex:idx_ledger_cutoff" json:"cutoff_issue"` // 冻结时库内最新已开奖期号
	TargetIssue    string     `gorm:"size:16" json:"target_issue"`                                        // 预计下一期期号（仅展示，结算按 cutoff 之后首条新记录）
	TargetDate     string     `gorm:"size:10" json:"target_date"`
	CutoffDraws    int        `json:"cutoff_draws"`
	Strategy       string     `gorm:"size:32" json:"strategy"`
	ConfigJSON     string     `gorm:"type:text" json:"-"`
	ConfigHash     string     `gorm:"size:16" json:"config_hash"` // 策略参数指纹
	PicksJSON      string     `gorm:"type:text" json:"-"`
	Picks          [][][]int  `gorm:"-" json:"picks"`
	PickCount      int        `json:"pick_count"`
	ExactWinProb   float64    `json:"exact_win_prob"`              // 冻结时算出的精确理论期级中奖概率
	Status         string     `gorm:"size:16;index" json:"status"` // pending / settled
	Won            bool       `json:"won"`
	BestRank       int        `json:"best_rank"`
	BestPrize      string     `gorm:"size:32" json:"best_prize"`
	WinTickets     int        `json:"win_tickets"`
	Cost           int64      `json:"cost"`
	Payout         float64    `json:"payout"`
	FloatingPayout float64    `json:"floating_payout"`
	SettledIssue   string     `gorm:"size:16" json:"settled_issue"`
	ActualNumbers  string     `gorm:"size:64" json:"actual_numbers"`
	SettledAt      *time.Time `json:"settled_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (LedgerEntry) TableName() string { return "audit_ledger" }

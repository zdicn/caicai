package model

import "time"

// FetchLog 自动抓取运行记录（每个彩种保留最近 N 条）
type FetchLog struct {
	ID         uint64    `gorm:"primaryKey" json:"id"`
	LotteryCode string   `gorm:"size:16;not null;index" json:"lottery_code"` // 彩种代码
	Trigger    string    `gorm:"size:16" json:"trigger"`                     // schedule / manual
	Status     string    `gorm:"size:16;not null" json:"status"`             // ok / error
	Fetched    int       `json:"fetched"`                                    // 接口返回条数
	Inserted   int       `json:"inserted"`                                   // 实际入库条数
	Skipped    int       `json:"skipped"`                                    // 去重跳过条数
	Invalid    int       `json:"invalid"`                                    // 无效/失败条数
	LatestIssue string   `gorm:"size:16" json:"latest_issue"`                // 抓取到的最新期号
	LatestDate string    `gorm:"size:10" json:"latest_date"`                 // 最新期开奖日期
	Message    string    `gorm:"size:256" json:"message"`                    // 错误信息或摘要
	CreatedAt  time.Time `json:"created_at"`
}

func (FetchLog) TableName() string { return "fetch_logs" }
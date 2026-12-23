package model

import (
	"encoding/json"
	"time"

	"caipiao/internal/lottery"
)

// Draw 开奖记录
type Draw struct {
	ID          uint64    `gorm:"primaryKey" json:"id"`
	LotteryCode string    `gorm:"size:16;not null;uniqueIndex:idx_code_issue" json:"lottery_code"` // 彩种代码
	Issue       string    `gorm:"size:16;not null;uniqueIndex:idx_code_issue" json:"issue"`        // 期号
	DrawDate    string    `gorm:"size:10;index" json:"draw_date"`                                  // 开奖日期 YYYY-MM-DD
	Numbers     string    `gorm:"size:64;not null" json:"numbers"`                                 // 主号码，逗号分隔
	Special     string    `gorm:"size:32" json:"special"`                                          // 特别号/蓝球，逗号分隔
	Raw         string    `gorm:"type:text" json:"raw"`                                            // 原始数据快照
	CreatedAt   time.Time `json:"created_at"`
}

func (Draw) TableName() string { return "draws" }

// BallSpec 球位定义
type BallSpec struct {
	Name  string `json:"name"`  // 红球/前区/百位...
	Count int    `json:"count"` // 每期开出个数
	Max   int    `json:"max"`   // 号码上限
	Min   int    `json:"min"`   // 号码下限（数字型为 0）
}

// LotteryConfig 彩种配置
type LotteryConfig struct {
	Code     string     `gorm:"size:16;primaryKey" json:"code"`
	Name     string     `gorm:"size:32;not null" json:"name"`
	BallSpec string     `gorm:"type:text;not null" json:"-"` // JSON 序列化的 []BallSpec
	Source   string     `gorm:"size:128" json:"source"`
	Sort     int        `json:"sort"`
	Balls        []BallSpec `gorm:"-" json:"balls"`                 // 解析后的球位定义
	EffectiveFrom string    `gorm:"-" json:"effective_from"`        // 经验证的有效统计起点（动态推导）
}

func (LotteryConfig) TableName() string { return "lottery_configs" }

// PredefinedLotteries 预置国内热门彩种：规则唯一事实源在 internal/lottery，
// 此处只做持久化结构转换，不再重复维护球位规格。
func PredefinedLotteries() []LotteryConfig {
	specs := lottery.All()
	out := make([]LotteryConfig, 0, len(specs))
	for _, s := range specs {
		balls := make([]BallSpec, len(s.Balls))
		for i, b := range s.Balls {
			balls[i] = BallSpec{Name: b.Name, Count: b.Count, Max: b.Max, Min: b.Min}
		}
		raw, _ := json.Marshal(balls)
		out = append(out, LotteryConfig{
			Code: s.Code, Name: s.Name, Sort: s.Sort, Source: s.Source,
			BallSpec: string(raw), Balls: balls,
		})
	}
	return out
}

// BallSpecFor 取彩种指定球位（越界返回零值）
func (l *LotteryConfig) BallSpecFor(i int) (BallSpec, bool) {
	if i < 0 || i >= len(l.Balls) {
		return BallSpec{}, false
	}
	return l.Balls[i], true
}

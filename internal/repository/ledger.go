package repository

import (
	"caipiao/internal/model"

	"gorm.io/gorm"
)

// LedgerRepo 前瞻留样台账存储
type LedgerRepo struct{ db *gorm.DB }

func NewLedgerRepo(db *gorm.DB) *LedgerRepo { return &LedgerRepo{db: db} }

func (r *LedgerRepo) Create(e *model.LedgerEntry) error {
	return r.db.Create(e).Error
}

func (r *LedgerRepo) Get(id uint64) (*model.LedgerEntry, error) {
	var e model.LedgerEntry
	err := r.db.Where("id = ?", id).First(&e).Error
	return &e, err
}

// GetByCutoff 按彩种 + 数据截止期号查询（冻结幂等性依据）
func (r *LedgerRepo) GetByCutoff(code, cutoff string) (*model.LedgerEntry, error) {
	var e model.LedgerEntry
	err := r.db.Where("lottery_code = ? AND cutoff_issue = ?", code, cutoff).First(&e).Error
	return &e, err
}

// List 按冻结时间倒序列出；code 为空返回全部彩种
func (r *LedgerRepo) List(code string, limit int) ([]model.LedgerEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	db := r.db.Model(&model.LedgerEntry{})
	if code != "" {
		db = db.Where("lottery_code = ?", code)
	}
	var out []model.LedgerEntry
	err := db.Order("created_at desc, id desc").Limit(limit).Find(&out).Error
	return out, err
}

// Pending 待结算记录
func (r *LedgerRepo) Pending(code string) ([]model.LedgerEntry, error) {
	db := r.db.Model(&model.LedgerEntry{}).Where("status = ?", "pending")
	if code != "" {
		db = db.Where("lottery_code = ?", code)
	}
	var out []model.LedgerEntry
	err := db.Order("created_at asc, id asc").Find(&out).Error
	return out, err
}

func (r *LedgerRepo) Save(e *model.LedgerEntry) error {
	return r.db.Save(e).Error
}

// HasCutoff 该数据截止期号是否已冻结（不读取完整 JSON）
func (r *LedgerRepo) HasCutoff(code, cutoff string) (bool, error) {
	var cnt int64
	err := r.db.Model(&model.LedgerEntry{}).
		Where("lottery_code = ? AND cutoff_issue = ?", code, cutoff).Count(&cnt).Error
	return cnt > 0, err
}

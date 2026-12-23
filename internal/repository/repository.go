package repository

import (
	"caipiao/internal/model"

	"gorm.io/gorm"
)

// DrawRepo 开奖记录存储
type DrawRepo struct{ db *gorm.DB }

func NewDrawRepo(db *gorm.DB) *DrawRepo { return &DrawRepo{db: db} }

type DrawQuery struct {
	LotteryCode string
	From        string // YYYY-MM-DD
	To          string
	Page        int
	PageSize    int
}

func (r *DrawRepo) List(q DrawQuery) ([]model.Draw, int64, error) {
	var (
		draws []model.Draw
		total int64
	)
	db := r.db.Model(&model.Draw{})
	if q.LotteryCode != "" {
		db = db.Where("lottery_code = ?", q.LotteryCode)
	}
	if q.From != "" {
		db = db.Where("draw_date >= ?", q.From)
	}
	if q.To != "" {
		db = db.Where("draw_date <= ?", q.To)
	}
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := (q.Page - 1) * q.PageSize
	if err := db.Order("draw_date desc, issue desc").Offset(offset).Limit(q.PageSize).Find(&draws).Error; err != nil {
		return nil, 0, err
	}
	return draws, total, nil
}

// ListAll 拉取全部（统计用，按日期升序）
func (r *DrawRepo) ListAll(lotteryCode string) ([]model.Draw, error) {
	var draws []model.Draw
	err := r.db.Where("lottery_code = ?", lotteryCode).Order("draw_date asc, issue asc").Find(&draws).Error
	return draws, err
}

func (r *DrawRepo) Exists(lotteryCode, issue string) (bool, error) {
	var cnt int64
	err := r.db.Model(&model.Draw{}).Where("lottery_code = ? AND issue = ?", lotteryCode, issue).Count(&cnt).Error
	return cnt > 0, err
}

func (r *DrawRepo) Create(draws []model.Draw) error {
	if len(draws) == 0 {
		return nil
	}
	// 分批插入：SQLite 单语句绑定变量上限 ~999，每行 ~7 列 → 每批 ≤100 行
	const chunk = 100
	for i := 0; i < len(draws); i += chunk {
		end := i + chunk
		if end > len(draws) {
			end = len(draws)
		}
		batch := draws[i:end]
		if err := r.db.Create(&batch).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *DrawRepo) Get(id uint64) (*model.Draw, error) {
	var d model.Draw
	err := r.db.Where("id = ?", id).First(&d).Error
	return &d, err
}

func (r *DrawRepo) Delete(id uint64) error {
	return r.db.Delete(&model.Draw{}, id).Error
}

func (r *DrawRepo) DeleteBatch(lotteryCode string) (int64, error) {
	res := r.db.Where("lottery_code = ?", lotteryCode).Delete(&model.Draw{})
	return res.RowsAffected, res.Error
}

// LotteryRepo 彩种配置存储
type LotteryRepo struct{ db *gorm.DB }

func NewLotteryRepo(db *gorm.DB) *LotteryRepo { return &LotteryRepo{db: db} }

func (r *LotteryRepo) List() ([]model.LotteryConfig, error) {
	var list []model.LotteryConfig
	err := r.db.Order("sort asc").Find(&list).Error
	return list, err
}

func (r *LotteryRepo) Get(code string) (*model.LotteryConfig, error) {
	var cfg model.LotteryConfig
	err := r.db.Where("code = ?", code).First(&cfg).Error
	return &cfg, err
}

// EnsurePredefined 初始化预置彩种（存在则更新配置）
func (r *LotteryRepo) EnsurePredefined() error {
	for _, cfg := range model.PredefinedLotteries() {
		var existing model.LotteryConfig
		res := r.db.Where("code = ?", cfg.Code).First(&existing)
		if res.Error != nil {
			if err := r.db.Create(&cfg).Error; err != nil {
				return err
			}
			continue
		}
		// 已存在：更新名称与球位定义
		r.db.Model(&existing).Updates(map[string]any{
			"name":      cfg.Name,
			"ball_spec": cfg.BallSpec,
			"source":    cfg.Source,
		})
	}
	return nil
}

// ===== 抓取日志仓库（自动更新调度用）=====

type FetchLogRepo struct{ db *gorm.DB }

func NewFetchLogRepo(db *gorm.DB) *FetchLogRepo { return &FetchLogRepo{db: db} }

// Create 写入抓取日志
func (r *FetchLogRepo) Create(log *model.FetchLog) error { return r.db.Create(log).Error }

// LatestPerCode 每个彩种最近一条抓取日志
func (r *FetchLogRepo) LatestPerCode() ([]model.FetchLog, error) {
	var logs []model.FetchLog
	err := r.db.Where("id IN (?)",
		r.db.Model(&model.FetchLog{}).Select("MAX(id)").Group("lottery_code"),
	).Order("created_at desc").Find(&logs).Error
	return logs, err
}

// Recent 最近 limit 条抓取日志
func (r *FetchLogRepo) Recent(limit int) ([]model.FetchLog, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var logs []model.FetchLog
	err := r.db.Order("id desc").Limit(limit).Find(&logs).Error
	return logs, err
}

// Trim 每个彩种只保留最近 keep 条日志（子查询删除，避免大 IN 列表超 SQLite 变量上限）
func (r *FetchLogRepo) Trim(keep int) {
	if keep <= 0 {
		keep = 10
	}
	for _, code := range []string{"ssq", "dlt", "fc3d", "qlc", "pl3"} {
		r.db.Exec(
			"DELETE FROM fetch_logs WHERE lottery_code = ? AND id NOT IN (SELECT id FROM fetch_logs WHERE lottery_code = ? ORDER BY id DESC LIMIT ?)",
			code, code, keep,
		)
	}
}

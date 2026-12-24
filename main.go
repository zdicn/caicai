package main

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"caipiao/internal/cache"
	"caipiao/internal/config"
	"caipiao/internal/handler"
	"caipiao/internal/model"
	"caipiao/internal/repository"
	"caipiao/internal/router"
	"caipiao/internal/service"
	"caipiao/internal/strategy"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func main() {
	cfg := config.Load()

	// 数据目录
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}
	dbPath := filepath.Join(cfg.DataDir, "caipiao.db")

	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	if err := db.AutoMigrate(&model.Draw{}, &model.LotteryConfig{}, &model.FetchLog{}, &model.LedgerEntry{}); err != nil {
		log.Fatalf("迁移失败: %v", err)
	}

	drawRepo := repository.NewDrawRepo(db)
	lotteryRepo := repository.NewLotteryRepo(db)
	flogRepo := repository.NewFetchLogRepo(db)
	if err := lotteryRepo.EnsurePredefined(); err != nil {
		log.Fatalf("初始化彩种配置失败: %v", err)
	}
	strategyStore, err := strategy.NewStore(filepath.Join(cfg.DataDir, "strategy.json"))
	if err != nil {
		log.Fatalf("加载策略配置失败: %v", err)
	}

	statsSvc := service.NewStatsService(drawRepo, lotteryRepo, cache.New(0))
	drawSvc := service.NewDrawService(drawRepo, lotteryRepo, statsSvc, flogRepo)
	ledgerRepo := repository.NewLedgerRepo(db)
	ledgerSvc := service.NewLedgerService(drawRepo, lotteryRepo, ledgerRepo)
	scheduler := service.NewScheduler(drawSvc, flogRepo, service.SchedulerConfig{
		Enabled:     cfg.AutoUpdateEnabled,
		DailyTime:   cfg.AutoUpdateTime,
		Limit:       cfg.AutoUpdateLimit,
		MaxBackfill: cfg.AutoMaxBackfill,
	})
	scheduler.SetLedger(ledgerSvc, strategyStore.Get)
	scheduler.Start() // 每日定时 + 启动补抓

	drawH := handler.NewDrawHandler(drawSvc, scheduler)
	statsH := handler.NewStatsHandler(statsSvc, strategyStore)
	lotteryH := handler.NewLotteryHandler(lotteryRepo)
	ledgerH := handler.NewLedgerHandler(ledgerSvc)
	strategyH := handler.NewStrategyHandler(strategyStore)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(zapMiddleware())

	// 内嵌前端
	var webFS fs.FS
	if sub, err := fs.Sub(WebDist, "web/dist"); err == nil {
		webFS = sub
	}

	router.Setup(r, drawH, statsH, lotteryH, ledgerH, strategyH, webFS)

	log.Printf("彩票概率统计工具启动: http://localhost:%s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}

func zapMiddleware() gin.HandlerFunc {
	logger, _ := zap.NewProduction()
	return func(c *gin.Context) {
		c.Next()
		logger.Info("request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
		)
	}
}

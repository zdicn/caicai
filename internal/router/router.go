package router

import (
	"io/fs"
	"net/http"

	"caipiao/internal/handler"

	"github.com/gin-gonic/gin"
)

// Setup 注册全部路由
func Setup(r *gin.Engine, drawH *handler.DrawHandler, statsH *handler.StatsHandler, lotteryH *handler.LotteryHandler, ledgerH *handler.LedgerHandler, strategyH *handler.StrategyHandler, webFS fs.FS) {
	// API
	api := r.Group("/api/v1")
	{
		api.GET("/lotteries", lotteryH.List)
		api.GET("/strategy/config", strategyH.Config)
		api.PUT("/strategy/config", strategyH.Update)
		api.GET("/draws", drawH.List)
		api.GET("/draws/recent", drawH.Recent)
		api.GET("/draws/export", drawH.Export)
		api.GET("/draws/check", drawH.Check)
		api.POST("/draws/import", drawH.Import)
		api.POST("/draws/fetch", drawH.Fetch)
		api.GET("/draws/sources", drawH.Sources)
		api.GET("/draws/fetch/logs", drawH.FetchLogs)
		api.GET("/draws/auto/status", drawH.AutoStatus)
		api.POST("/draws/auto/update", drawH.AutoUpdate)
		api.POST("/draws/auto/backfill", drawH.Backfill)
		api.DELETE("/draws/batch", drawH.DeleteBatch)
		api.DELETE("/draws/:id", drawH.Delete)

		api.GET("/stats/frequency", statsH.Frequency)
		api.GET("/stats/omission", statsH.Omission)
		api.GET("/stats/heat", statsH.Heat)
		api.GET("/stats/trend", statsH.Trend)
		api.GET("/stats/trend/time", statsH.TimeTrend)
		api.GET("/stats/shape", statsH.Shape)
		api.GET("/stats/combo", statsH.Combo)
		api.GET("/stats/chisq", statsH.ChiSquare)
		api.GET("/stats/deviation", statsH.Deviation)
		api.GET("/stats/rolling", statsH.Rolling)
		api.GET("/stats/sumdist", statsH.SumDist)
		api.GET("/stats/backtest", statsH.Backtest)
		api.GET("/stats/verify", statsH.Verify)
		api.GET("/stats/simulate", statsH.Simulate)
		api.GET("/stats/state", statsH.State)
		api.GET("/stats/audit", statsH.Audit)
		api.GET("/stats/scope", statsH.Scope)
		api.GET("/stats/cover-lab", statsH.CoverLab)
		api.GET("/stats/cover-exact", statsH.CoverExact)
		api.GET("/stats/compound-exact", statsH.CompoundExact)
		api.GET("/stats/chase-lab", statsH.ChaseLab)
		api.GET("/stats/split-lab", statsH.SplitLab)
		api.GET("/stats/param-lab", statsH.ParamLab)
		api.GET("/stats/community-lab", statsH.CommunityLab)
		api.GET("/stats/dantuo-lab", statsH.DantuoLab)
		api.GET("/stats/betting-lab", statsH.BettingLab)
		api.GET("/stats/compound-odds", statsH.CompoundOdds)
		api.GET("/stats/payout", statsH.Payout)
		api.GET("/stats/export", statsH.ExportStats)
		api.GET("/stats/cache", statsH.CacheStats)

		api.GET("/ledger/summary", ledgerH.Summary)
		api.GET("/ledger/entries", ledgerH.Entries)
		api.POST("/ledger/freeze", ledgerH.Freeze)
		api.POST("/ledger/settle", ledgerH.Settle)
	}

	// 前端静态资源（go:embed 内嵌）
	if webFS != nil {
		fileServer := http.FileServer(http.FS(webFS))
		r.NoRoute(func(c *gin.Context) {
			path := c.Request.URL.Path
			if path == "/" {
				path = "/index.html"
			}
			// 尝试直接命中文件
			if f, err := webFS.Open(path[1:]); err == nil {
				f.Close()
				fileServer.ServeHTTP(c.Writer, c.Request)
				return
			}
			// SPA 回退到 index.html
			c.Request.URL.Path = "/"
			fileServer.ServeHTTP(c.Writer, c.Request)
		})
	}
}

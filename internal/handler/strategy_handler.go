package handler

import (
	"caipiao/internal/strategy"

	"github.com/gin-gonic/gin"
)

// StrategyHandler 可变策略参数元信息（默认/预设/字段）
type StrategyHandler struct{}

func NewStrategyHandler() *StrategyHandler { return &StrategyHandler{} }

// Config GET /api/v1/strategy/config
func (h *StrategyHandler) Config(c *gin.Context) {
	ok(c, strategy.Info())
}

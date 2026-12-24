package handler

import (
	"encoding/json"

	"caipiao/internal/strategy"

	"github.com/gin-gonic/gin"
)

// StrategyHandler 可变策略参数元信息与当前生效配置。
type StrategyHandler struct {
	store *strategy.Store
}

func NewStrategyHandler(store *strategy.Store) *StrategyHandler {
	return &StrategyHandler{store: store}
}

// Config GET /api/v1/strategy/config
func (h *StrategyHandler) Config(c *gin.Context) {
	ok(c, strategy.Info(h.store.Get()))
}

// Update PUT /api/v1/strategy/config：支持传入完整或部分字段，未传字段保持当前值。
func (h *StrategyHandler) Update(c *gin.Context) {
	var req struct {
		Config map[string]json.RawMessage `json:"config"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, 400, "参数错误: "+err.Error())
		return
	}
	cfg := h.store.Get()
	if len(req.Config) > 0 {
		b, err := json.Marshal(req.Config)
		if err != nil {
			fail(c, 400, err.Error())
			return
		}
		if err := json.Unmarshal(b, &cfg); err != nil {
			fail(c, 400, "参数错误: "+err.Error())
			return
		}
	}
	cfg, err := h.store.Set(cfg)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	ok(c, strategy.Info(cfg))
}

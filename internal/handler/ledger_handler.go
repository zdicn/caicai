package handler

import (
	"strconv"

	"caipiao/internal/service"
	"caipiao/internal/strategy"

	"github.com/gin-gonic/gin"
)

// LedgerHandler 前瞻留样审计台账
type LedgerHandler struct {
	svc *service.LedgerService
}

func NewLedgerHandler(svc *service.LedgerService) *LedgerHandler {
	return &LedgerHandler{svc: svc}
}

// Summary GET /api/v1/ledger/summary
func (h *LedgerHandler) Summary(c *gin.Context) {
	res, err := h.svc.Summary(c.Query("lottery_code"))
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

// Entries GET /api/v1/ledger/entries
func (h *LedgerHandler) Entries(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	res, err := h.svc.List(c.Query("lottery_code"), limit)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, res)
}

type freezeRequest struct {
	LotteryCode string           `json:"lottery_code"`
	Config      *strategy.Config `json:"config"`
}

// Freeze POST /api/v1/ledger/freeze
func (h *LedgerHandler) Freeze(c *gin.Context) {
	var req freezeRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, 400, "参数错误: "+err.Error())
			return
		}
	}
	cfg := strategy.Default()
	if req.Config != nil {
		cfg = *req.Config
	}
	res, err := h.svc.Freeze(req.LotteryCode, cfg)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, gin.H{"frozen": len(res), "entries": res})
}

// Settle POST /api/v1/ledger/settle
func (h *LedgerHandler) Settle(c *gin.Context) {
	n, err := h.svc.Settle(c.Query("lottery_code"))
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	ok(c, gin.H{"settled": n})
}

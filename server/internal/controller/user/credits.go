package user

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"msfv/internal/controller/httpx"
	"msfv/internal/controller/middleware"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

// CreditController 处理积分与消费接口。
type CreditController struct {
	httpx.Base
	Svc *service.Service
}

// NewCreditController 构造 controller。
func NewCreditController(b httpx.Base, svc *service.Service) *CreditController {
	return &CreditController{Base: b, Svc: svc}
}

func (h *CreditController) actor(c *gin.Context, jwtOnly bool) (service.Actor, bool) {
	cred := middleware.FromContext(c)
	c2 := service.Credential{Bearer: cred.Bearer, APIKey: cred.APIKey}
	var (
		actor service.Actor
		err   error
	)
	if jwtOnly {
		actor, err = h.Svc.VerifyJWT(c.Request.Context(), c2)
	} else {
		actor, err = h.Svc.Verify(c.Request.Context(), c2, false)
	}
	if err != nil {
		h.WriteErr(c, err)
		return service.Actor{}, false
	}
	return actor, true
}

func parseDate(c *gin.Context, name string) (*time.Time, error) {
	v := strings.TrimSpace(c.Query(name))
	if v == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02", v, time.UTC)
	if err != nil {
		return nil, msvcErrors.New(msvcErrors.EValidation).WithField(name, "日期格式应为 YYYY-MM-DD")
	}
	return &t, nil
}

// Balance GET /credits/balance。
func (h *CreditController) Balance(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	out, err := h.Svc.Balance(c.Request.Context(), actor)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Ledger GET /credits/ledger。
func (h *CreditController) Ledger(c *gin.Context) {
	actor, ok := h.actor(c, true)
	if !ok {
		return
	}
	cursor, _ := strconv.ParseInt(c.Query("cursor"), 10, 64)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	var types []string
	if raw := strings.TrimSpace(c.Query("type")); raw != "" {
		types = strings.Split(raw, ",")
	}
	from, err := parseDate(c, "from")
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	to, err := parseDate(c, "to")
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	out, err := h.Svc.Ledger(c.Request.Context(), actor, cursor, limit, types, from, to)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Consume GET /credits/consume。
func (h *CreditController) Consume(c *gin.Context) {
	actor, ok := h.actor(c, true)
	if !ok {
		return
	}
	cursor, _ := strconv.ParseInt(c.Query("cursor"), 10, 64)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	from, err := parseDate(c, "from")
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	to, err := parseDate(c, "to")
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	out, err := h.Svc.Consume(c.Request.Context(), actor, cursor, limit, c.Query("key_id"), c.Query("batch_id"), from, to)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Recharge POST /credits/recharge。
func (h *CreditController) Recharge(c *gin.Context) {
	actor, ok := h.actor(c, true)
	if !ok {
		return
	}
	var in dto.RechargeRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("amount_yuan", "必填"))
		return
	}
	if err := h.Svc.Recharge(c.Request.Context(), actor, in.AmountYuan, in.Channel); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusCreated, "订单已创建", nil)
}

// Order GET /orders/{order_id}。
func (h *CreditController) Order(c *gin.Context) {
	actor, ok := h.actor(c, true)
	if !ok {
		return
	}
	out, err := h.Svc.Order(c.Request.Context(), actor, c.Param("order_id"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

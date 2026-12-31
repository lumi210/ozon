package httpapi

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
)

func (s *Server) registerCommerce() {
	for _, path := range []string{"/api.order.ozon/export_fields", "/api.order.ozon_fbp/export_fields"} {
		s.add("GET", path, false, false, constant(service.ExportFields["order"]))
	}
	for path, resource := range map[string]Resource{"/api.order.ozon/export": {Table: "order", Mode: "fbs"}, "/api.order.ozon_fbp/export": {Table: "order", Mode: "fbp"}, "/api.product.favorite/export": {Table: "favorite_item"}, "/api.product.online/export": {Table: "product"}} {
		s.add("POST", path, false, false, s.export(resource))
	}
	s.add("POST", "/api.pay/create", false, true, s.payCreate)
	s.add("GET", "/api.pay/query", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var order model.PayOrder
		q := service.Owned(db, "pay_order", p.UserID)
		if in.String("pay_id") != "" {
			q = q.Where("pay_no = ?", in.String("pay_id"))
		} else {
			q = q.Where("id = ?", in.Uint("id"))
		}
		if err := q.Take(&order).Error; err != nil {
			return nil, apperr.Missing()
		}
		return order, nil
	})
}
func (s *Server) export(r Resource) Handler {
	return func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if filters, ok := in["filters"].(map[string]any); ok {
			for key, value := range filters {
				if in[key] == nil {
					in[key] = value
				}
			}
		}
		q, err := s.query(db, p, r, in, false)
		if err != nil {
			return nil, err
		}
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		if len(ids) > 0 {
			if err := service.CheckIDsForExport(db, r.Table, p.UserID, ids); err != nil {
				return nil, err
			}
			q = q.Where("id IN ?", ids)
		}
		var selected []uint64
		if err := q.Order("id ASC").Limit(100001).Pluck("id", &selected).Error; err != nil {
			return nil, err
		}
		if len(selected) > 100000 {
			return nil, apperr.Bad("单次导出最多 100000 行")
		}
		fields := in.Strings("export_fields")
		if len(selected) > 5000 {
			var result any
			err := db.Transaction(func(tx *gorm.DB) error {
				var err error
				result, err = s.App.NewExport(tx, p.UserID, r.Table, selected, fields, c.GetString("trace_id"))
				return err
			})
			return result, err
		}
		data, err := s.App.ExportXLSX(db, p.UserID, r.Table, selected, fields)
		if err != nil {
			return nil, err
		}
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s_%s.xlsx", r.Table, time.Now().Format("20060102150405")))
		c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
		return nil, nil
	}
}
func (s *Server) payCreate(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	if p.Delegated() {
		return nil, apperr.Forbidden()
	}
	if s.App.Config.PaymentURL == "" || s.App.Config.PaymentWebhookSecret == "" {
		return nil, apperr.Integration("支付网关")
	}
	if !contains([]string{"wechat", "alipay"}, in.String("channel")) {
		return nil, apperr.Bad("支付方式须为 wechat 或 alipay")
	}
	amount, err := decimal.NewFromString(in.String("amount"))
	if err != nil || !amount.IsPositive() || amount.GreaterThan(decimal.NewFromInt(100000)) || !amount.Equal(amount.Round(2)) {
		return nil, apperr.Bad("充值金额应为 0.01～100000 元且最多两位小数")
	}
	raw, err := service.ConfigValue(db, "bean_per_cny")
	if err != nil {
		return nil, err
	}
	var rate decimal.Decimal
	if err := json.Unmarshal(raw, &rate); err != nil || !rate.IsPositive() {
		return nil, apperr.Integration("毛豆兑换比例")
	}
	beans := amount.Mul(rate)
	if !beans.Equal(beans.Truncate(0)) {
		return nil, apperr.Bad("当前金额不能兑换整数毛豆")
	}
	expires := time.Now().UTC().Add(30 * time.Minute)
	order := model.PayOrder{UserID: p.UserID, PayNo: "PAY-" + cryptox.Random(16), Channel: in.String("channel"), Amount: amount, BeanAmount: beans.IntPart(), ExpireAt: &expires}
	if err := db.Create(&order).Error; err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(map[string]any{"pay_no": order.PayNo, "amount": amount.StringFixed(2), "currency": "CNY", "channel": order.Channel, "notify_url": s.App.Config.PublicURL + "/notify/pay", "expire_at": expires})
	req, err := http.NewRequestWithContext(c.Request.Context(), "POST", s.App.Config.PaymentURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.App.Config.PaymentToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", order.PayNo)
	response, err := s.App.HTTP.Do(req)
	if err != nil {
		return nil, apperr.Integration("支付网关")
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return nil, apperr.Integration("支付网关")
	}
	var result struct {
		QRURL string `json:"qr_url"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil || result.QRURL == "" {
		return nil, apperr.Integration("支付二维码")
	}
	return map[string]any{"pay_id": order.PayNo, "qr_url": result.QRURL, "expire_at": expires, "bean_amount": order.BeanAmount}, nil
}
func (s *Server) payNotify(c *gin.Context) {
	secret := s.App.Config.PaymentWebhookSecret
	if secret == "" {
		writeError(c, apperr.Integration("支付回调"))
		return
	}
	timestamp := c.GetHeader("X-Pay-Timestamp")
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || time.Since(time.Unix(seconds, 0)) > 5*time.Minute || time.Until(time.Unix(seconds, 0)) > time.Minute {
		writeError(c, apperr.Forbidden())
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		writeError(c, apperr.Bad("支付回调内容错误"))
		return
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(c.GetHeader("X-Pay-Signature"))) {
		writeError(c, apperr.Forbidden())
		return
	}
	var input struct {
		PayNo    string          `json:"pay_no"`
		TradeNo  string          `json:"trade_no"`
		Amount   decimal.Decimal `json:"amount"`
		Currency string          `json:"currency"`
		Status   string          `json:"status"`
	}
	if json.Unmarshal(body, &input) != nil || input.Status != "paid" || input.Currency != "CNY" || input.TradeNo == "" {
		writeError(c, apperr.Bad("支付回调字段错误"))
		return
	}
	err = s.App.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var order model.PayOrder
		if err := service.Locked(tx).Where("pay_no = ?", input.PayNo).Take(&order).Error; err != nil {
			return apperr.Missing()
		}
		if !order.Amount.Equal(input.Amount) {
			return apperr.Conflict("支付金额不匹配")
		}
		if order.Status == 1 {
			if order.ThirdTradeNo != input.TradeNo {
				return apperr.Conflict("渠道流水号不匹配")
			}
			return nil
		}
		if order.Status != 0 {
			return apperr.Conflict("支付订单状态不允许入账")
		}
		if err := tx.Create(&model.PaymentReceipt{TradeNo: input.TradeNo, PayNo: input.PayNo}).Error; err != nil {
			return apperr.Conflict("渠道流水已使用")
		}
		var user model.User
		if err := service.Locked(tx).First(&user, order.UserID).Error; err != nil {
			return err
		}
		if user.Bean > 9223372036854775807-order.BeanAmount {
			return apperr.Conflict("毛豆余额超过上限")
		}
		user.Bean += order.BeanAmount
		if err := tx.Model(&user).Update("bean", user.Bean).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.ScoreLog{UserID: user.ID, ChangeAmount: order.BeanAmount, Balance: user.Bean, BizType: "pay", BizID: order.PayNo, Remark: "充值到账"}).Error; err != nil {
			return err
		}
		return tx.Model(&order).Updates(map[string]any{"status": 1, "third_trade_no": input.TradeNo, "paid_at": service.Now()}).Error
	})
	if err != nil {
		writeError(c, err)
		return
	}
	success(c, map[string]any{"received": true})
}

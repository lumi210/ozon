package service

import (
	"encoding/json"
	"strings"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
)

type LogisticsRule struct {
	Code    string          `json:"code"`
	Name    string          `json:"name"`
	PerKG   decimal.Decimal `json:"price_per_kg"`
	Base    decimal.Decimal `json:"base_fee"`
	Minimum decimal.Decimal `json:"min_fee"`
	Divisor decimal.Decimal `json:"volume_divisor"`
	ETADays int             `json:"eta_days"`
}

func ConfigValue(db *gorm.DB, key string) (model.JSON, error) {
	var c model.ConfigItem
	if err := db.Where(map[string]any{"key": key}).Take(&c).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.Integration("配置 " + key)
		}
		return nil, err
	}
	return c.Value, nil
}
func (a *App) Calculate(db *gorm.DB, params map[string]any, reverse, logisticsOnly bool) (any, error) {
	// Decimal arithmetic is used for every monetary operation, including division.
	get := func(key string, fallback string) (decimal.Decimal, error) {
		if v, ok := params[key]; ok {
			return number(v)
		}
		return decimal.NewFromString(fallback)
	}
	purchase, err := get("purchase_price", "0")
	if err != nil || purchase.IsNegative() {
		return nil, apperr.Bad("采购成本不能为负数")
	}
	weight, err := get("package_weight", "0")
	if err != nil || !weight.IsPositive() {
		return nil, apperr.Bad("包裹重量必须大于零")
	}
	length, e1 := get("package_length", "0")
	width, e2 := get("package_width", "0")
	height, e3 := get("package_height", "0")
	if e1 != nil || e2 != nil || e3 != nil || length.IsNegative() || width.IsNegative() || height.IsNegative() {
		return nil, apperr.Bad("包裹尺寸无效")
	}
	var rules []LogisticsRule
	raw, err := ConfigValue(db, "logistics")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &rules); err != nil {
		return nil, err
	}
	var tariffs []Tariff
	var tariffConfig model.ConfigItem
	if e := db.Where(map[string]any{"key": "logistics_tariff"}).Take(&tariffConfig).Error; e == nil {
		if e := Decode(tariffConfig.Value, &tariffs); e != nil {
			return nil, e
		}
		if e := ValidateTariffs(tariffs); e != nil {
			return nil, e
		}
	} else if e != gorm.ErrRecordNotFound {
		return nil, e
	}
	var chosen *LogisticsRule
	for i := range rules {
		if rules[i].Code == Str(params["logistics"]) {
			chosen = &rules[i]
			break
		}
	}
	if chosen == nil {
		return nil, apperr.Bad("请选择已配置的物流渠道")
	}
	var fx model.ExchangeRate
	needsFX := !logisticsOnly || (reverse && strings.EqualFold(Str(params["sell_price_currency"]), "CNY"))
	if needsFX {
		if err := db.Where("pair = ?", "RUBCNY").Take(&fx).Error; err != nil || !fx.Value.IsPositive() {
			return nil, apperr.Integration("RUBCNY 汇率")
		}
	}
	initialPrice, _ := get("sell_price", "0")
	if reverse && strings.EqualFold(Str(params["sell_price_currency"]), "CNY") {
		initialPrice = initialPrice.Div(fx.Value)
	}
	shipping, pickup, door, err := ShippingFee(*chosen, tariffs, initialPrice, weight, length, width, height)
	if err != nil && !logisticsOnly {
		shipping = decimal.Zero
	} else if err != nil {
		return nil, apperr.Bad(err.Error())
	}
	options := []any{}
	if logisticsOnly {
		return map[string]any{"logistics_fee": shipping, "pickup_fee": pickup, "door_fee": door, "currency": "RUB"}, nil
	}
	china, err := get("china_fee", "0")
	if err != nil || china.IsNegative() {
		return nil, apperr.Bad("国内运费无效")
	}
	ad, err := get("ad_rate", "0")
	if err != nil {
		return nil, err
	}
	other, err := get("other_rate", "0")
	if err != nil {
		return nil, err
	}
	commission, err := get("commission_rate", "0")
	if err != nil {
		return nil, err
	}
	if cate := strings.Split(Str(params["cate"]), ","); len(cate) == 2 {
		commission, err = number(cate[1])
		if err != nil {
			return nil, err
		}
	}
	hundred := decimal.NewFromInt(100)
	commission = commission.Div(hundred)
	ad = ad.Div(hundred)
	other = other.Div(hundred)
	rate := commission.Add(ad).Add(other)
	if commission.IsNegative() || ad.IsNegative() || other.IsNegative() || !rate.LessThan(decimal.NewFromInt(1)) {
		return nil, apperr.Bad("佣金、广告与其他费率之和必须小于 100%")
	}
	baseCost := purchase.Add(china).Div(fx.Value)
	var bands []CommissionBand
	if category := Str(params["category_id"]); category != "" {
		raw, e := ConfigValue(db, "commission_bands")
		if e != nil {
			return nil, e
		}
		var byCategory map[string][]CommissionBand
		if e := Decode(raw, &byCategory); e != nil {
			return nil, e
		}
		bands = byCategory[category]
		if len(bands) == 0 {
			return nil, apperr.Bad("类目没有配置佣金档位")
		}
	}
	commissionAt := func(price decimal.Decimal) (decimal.Decimal, error) {
		if len(bands) == 0 {
			return commission, nil
		}
		for _, b := range bands {
			if inBand(price, b.Min, b.Max) {
				if b.Rate.IsNegative() || !b.Rate.LessThan(hundred) {
					return decimal.Zero, apperr.Bad("佣金配置无效")
				}
				return b.Rate.Div(hundred), nil
			}
		}
		return decimal.Zero, apperr.Bad("售价没有匹配的佣金档位")
	}
	profitValue, e := get("profit_value", "0")
	if e != nil || profitValue.IsNegative() {
		return nil, apperr.Bad("目标利润无效")
	}
	solve := func(cost, comm decimal.Decimal) (decimal.Decimal, error) {
		denominator := decimal.NewFromInt(1).Sub(comm).Sub(ad).Sub(other)
		if Str(params["profit_type"]) == "percentage" {
			denominator = denominator.Sub(profitValue.Div(hundred))
		}
		if !denominator.IsPositive() {
			return decimal.Zero, apperr.Bad("目标利润率与费率之和须小于 100%")
		}
		if Str(params["profit_type"]) != "percentage" {
			cost = cost.Add(profitValue)
		}
		return cost.Div(denominator).Round(2), nil
	}
	price := initialPrice
	warning := ""
	if reverse {
		if !price.IsPositive() {
			return nil, apperr.Bad("售价必须大于零")
		}
	} else {
		price, err = solve(baseCost.Add(shipping).Add(pickup).Add(door), commission)
		if err != nil {
			return nil, err
		}
		converged := false
		for iteration := 0; iteration < 5; iteration++ {
			comm, e := commissionAt(price)
			if e != nil {
				return nil, e
			}
			fee, pu, dr, e := ShippingFee(*chosen, tariffs, price, weight, length, width, height)
			if e != nil {
				return nil, apperr.Bad(e.Error())
			}
			next, e := solve(baseCost.Add(fee).Add(pu).Add(dr), comm)
			if e != nil {
				return nil, e
			}
			if next.Sub(price).Abs().LessThan(decimal.RequireFromString("0.005")) {
				price = next
				converged = true
				break
			}
			price = next
		}
		if !converged {
			warning = "售价与佣金/物流档位在五次迭代内未收敛，请核对档位后确认售价"
		}
	}
	if !price.IsPositive() {
		return nil, apperr.Bad("计算出的售价必须大于零")
	}
	commission, err = commissionAt(price)
	if err != nil {
		return nil, err
	}
	shipping, pickup, door, err = ShippingFee(*chosen, tariffs, price, weight, length, width, height)
	if err != nil {
		return nil, apperr.Bad(err.Error())
	}
	rate = commission.Add(ad).Add(other)
	if !rate.LessThan(decimal.NewFromInt(1)) {
		return nil, apperr.Bad("费率之和须小于 100%")
	}
	for _, rule := range rules {
		fee, _, _, e := ShippingFee(rule, tariffs, price, weight, length, width, height)
		if e == nil {
			options = append(options, map[string]any{"code": rule.Code, "name": rule.Name, "price": fee, "eta_days": rule.ETADays})
		}
	}
	if cate := strings.Split(Str(params["cate"]), ","); len(cate) == 2 && len(bands) == 0 {
		outside := cate[0] == "1" && price.GreaterThan(amount(1500)) || cate[0] == "2" && (!price.GreaterThan(amount(1500)) || price.GreaterThan(amount(5000))) || cate[0] == "3" && !price.GreaterThan(amount(5000))
		if outside {
			warning = "该物品计算出来的售价不符合类目佣金规则"
		}
	}
	cost := baseCost.Add(shipping).Add(pickup).Add(door)
	fee := price.Mul(commission).Round(4)
	profit := price.Sub(cost).Sub(price.Mul(rate)).Round(4)
	discount, err := get("old_price_rate", "0")
	if err != nil || discount.IsNegative() || !discount.LessThan(hundred) {
		return nil, apperr.Bad("划线折扣必须在 0～100% 之间")
	}
	oldPrice := price
	if discount.IsPositive() {
		oldPrice = price.Div(decimal.NewFromInt(1).Sub(discount.Div(hundred))).Round(2)
	}
	margin := decimal.Zero
	if price.IsPositive() {
		margin = profit.Div(price).Round(6)
	}
	return map[string]any{"sell_price": price, "old_price": oldPrice, "commission": fee, "logistics_fee": shipping, "pickup_fee": pickup, "door_fee": door, "profit": profit, "profit_rate": margin, "logistics_options": options, "warning": warning, "fx_rate": fx.Value, "fx_updated_at": fx.UpdatedAt, "currency": "RUB"}, nil
}

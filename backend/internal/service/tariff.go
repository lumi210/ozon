package service

import (
	"fmt"

	"github.com/shopspring/decimal"
)

// Weight is kg, dimensions are cm, fees are RUB. Upper bounds are inclusive;
// lower bounds are exclusive except zero. Zero upper bound means unbounded.
type Tariff struct {
	Code     string          `json:"code"`
	Name     string          `json:"name"`
	MinPrice decimal.Decimal `json:"min_price"`
	MaxPrice decimal.Decimal `json:"max_price"`
	MinKG    decimal.Decimal `json:"min_kg"`
	MaxKG    decimal.Decimal `json:"max_kg"`
	FirstKG  decimal.Decimal `json:"first_kg"`
	FirstFee decimal.Decimal `json:"first_fee"`
	StepKG   decimal.Decimal `json:"step_kg"`
	StepFee  decimal.Decimal `json:"step_fee"`
	Pickup   decimal.Decimal `json:"pickup_fee"`
	Door     decimal.Decimal `json:"door_fee"`
}
type CommissionBand struct {
	Min  decimal.Decimal `json:"min_price"`
	Max  decimal.Decimal `json:"max_price"`
	Rate decimal.Decimal `json:"rate"`
}

func inBand(value, minimum, maximum decimal.Decimal) bool {
	return (minimum.IsZero() || value.GreaterThan(minimum)) && (maximum.IsZero() || !value.GreaterThan(maximum))
}
func ValidateTariffs(rows []Tariff) error {
	for _, r := range rows {
		if r.Code == "" || !r.FirstKG.IsPositive() || !r.StepKG.IsPositive() || r.FirstFee.IsNegative() || r.StepFee.IsNegative() || r.Pickup.IsNegative() || r.Door.IsNegative() || r.MinKG.IsNegative() || r.MinPrice.IsNegative() || (r.MaxKG.IsPositive() && !r.MaxKG.GreaterThan(r.MinKG)) || (r.MaxPrice.IsPositive() && !r.MaxPrice.GreaterThan(r.MinPrice)) {
			return fmt.Errorf("物流档位的渠道、区间、首重/续重单位及费用无效")
		}
	}
	return nil
}
func ShippingFee(rule LogisticsRule, rows []Tariff, price, weight, length, width, height decimal.Decimal) (decimal.Decimal, decimal.Decimal, decimal.Decimal, error) {
	billable := weight.Div(decimal.NewFromInt(1000))
	if rule.Divisor.IsPositive() {
		billable = decimal.Max(billable, length.Mul(width).Mul(height).Div(rule.Divisor))
	}
	var chosen *Tariff
	configured := false
	for i := range rows {
		r := &rows[i]
		if r.Code != rule.Code {
			continue
		}
		configured = true
		if inBand(price, r.MinPrice, r.MaxPrice) && inBand(billable, r.MinKG, r.MaxKG) {
			if chosen != nil {
				return decimal.Zero, decimal.Zero, decimal.Zero, fmt.Errorf("物流档位重叠，请联系运营修正配置")
			}
			chosen = r
		}
	}
	if chosen == nil {
		if configured {
			return decimal.Zero, decimal.Zero, decimal.Zero, fmt.Errorf("该价格和计费重量没有匹配的物流档位")
		}
		return decimal.Max(rule.Minimum, rule.Base.Add(billable.Mul(rule.PerKG))).Round(4), decimal.Zero, decimal.Zero, nil
	}
	if !chosen.StepKG.IsPositive() {
		return decimal.Zero, decimal.Zero, decimal.Zero, fmt.Errorf("续重单位必须大于零")
	}
	steps := decimal.Max(decimal.Zero, billable.Sub(chosen.FirstKG)).Div(chosen.StepKG).Ceil()
	fee := chosen.FirstFee.Add(steps.Mul(chosen.StepFee))
	return fee.Round(4), chosen.Pickup, chosen.Door, nil
}

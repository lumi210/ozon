package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"ozon-erp/backend/internal/model"
)

func TestSKUFormatsPreserveIdentifiers(t *testing.T) {
	rows, invalid := ParseSKUs("9007199254740993,10.25,code,#,#,#,#\n9007199254740993,12\n123,1,code,10,1,#,3", "", decimal.Zero)
	if len(rows) != 1 || len(invalid) != 2 || rows[0].SKU != 9007199254740993 {
		t.Fatalf("rows=%v invalid=%v", rows, invalid)
	}
	rows, invalid = ParseSKUs("123,10.25,20,offer-1\n456", "stitch", decimal.NewFromInt(5))
	if len(rows) != 2 || len(invalid) != 0 || rows[0].OldPrice.String() != "20" || rows[0].OfferID != "offer-1" {
		t.Fatal(rows, invalid)
	}
	rows, invalid = ParseSKUs("123,,offer", "stitch", decimal.NewFromInt(5))
	if len(rows) != 1 || len(invalid) != 0 || rows[0].Price.String() != "5" {
		t.Fatal("blank price must use default", rows, invalid)
	}
	var job Job
	if err := Decode(model.Encode(map[string]any{"params": map[string]any{"sku": json.Number("9007199254740993")}}), &job); err != nil || Uint(job.Params["sku"]) != 9007199254740993 {
		t.Fatal("queued ID lost precision")
	}
}
func TestPriceArithmeticAndRanges(t *testing.T) {
	product := model.Product{Price: amount("0.1"), OldPrice: amount("1")}
	price, old, min, err := CalculatePrices(product, map[string]any{"mode": "diff", "price": "0.2"})
	if err != nil || price.String() != "0.3" || old.String() != "1" || min.String() != "0.27" {
		t.Fatal(price, old, min, err)
	}
	if _, _, _, err := CalculatePrices(product, map[string]any{"price": "1", "min_price": "1"}); err == nil {
		t.Fatal("minimum not checked")
	}
}
func TestFirstAndContinuedWeight(t *testing.T) {
	rule := LogisticsRule{Code: "test", Divisor: amount(6000)}
	tariffs := []Tariff{{Code: "test", FirstKG: amount("0.5"), FirstFee: amount(10), StepKG: amount("0.1"), StepFee: amount(2)}}
	fee, _, _, err := ShippingFee(rule, tariffs, amount(100), amount(501), decimal.Zero, decimal.Zero, decimal.Zero)
	if err != nil || fee.String() != "12" {
		t.Fatal(fee, err)
	}
	fee, _, _, err = ShippingFee(rule, tariffs, amount(100), amount(100), amount(30), amount(20), amount(10))
	if err != nil || fee.String() != "20" {
		t.Fatal("volumetric fee", fee, err)
	}
	if err := ValidateTariffs([]Tariff{{Code: "test"}}); err == nil {
		t.Fatal("zero weight step accepted")
	}
}
func TestCrossMidnightAndOverlaps(t *testing.T) {
	slots := []Slot{{From: "23:00", To: "02:00", Factor: amount("0.7")}}
	if err := ValidateSlots(slots); err != nil {
		t.Fatal(err)
	}
	if index, _ := MatchSlot(slots, time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)); index != 0 {
		t.Fatal("cross midnight did not match")
	}
	if index, _ := MatchSlot(slots, time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)); index != -1 {
		t.Fatal("end must be exclusive")
	}
	slots = append(slots, Slot{From: "01:30", To: "03:00", Factor: amount(1)})
	if ValidateSlots(slots) == nil {
		t.Fatal("overlap accepted")
	}
}
func TestSplitConservesQuantities(t *testing.T) {
	items := []model.OrderItem{{OzonSKU: 123, Quantity: 3}, {OzonSKU: 456, Quantity: 1}}
	valid := []any{map[string]any{"products": []any{map[string]any{"product_id": 123, "quantity": 1}}}, map[string]any{"products": []any{map[string]any{"product_id": 123, "quantity": 2}, map[string]any{"product_id": 456, "quantity": 1}}}}
	if _, err := SplitPackages(items, valid); err != nil {
		t.Fatal(err)
	}
	invalid := []any{map[string]any{"products": []any{map[string]any{"product_id": 123, "quantity": 1}}}, map[string]any{"products": []any{map[string]any{"product_id": 456, "quantity": 1}}}}
	if _, err := SplitPackages(items, invalid); err == nil {
		t.Fatal("lost quantity accepted")
	}
}

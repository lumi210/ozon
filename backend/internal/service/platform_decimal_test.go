package service

import (
	"encoding/json"
	"testing"
)

func TestOptionalPlatformPrices(t *testing.T) {
	for _, value := range []string{`""`, `null`, `0`, `"0"`, `"123.45"`, `123.45`} {
		var product platformProduct
		if err := json.Unmarshal([]byte(`{"price":"156.00","old_price":`+value+`,"min_price":`+value+`}`), &product); err != nil {
			t.Fatal(value, err)
		}
		if product.Price.String() != "156" {
			t.Fatal(product)
		}
	}
	for _, body := range []string{`{"price":""}`, `{"price":"156","min_price":"invalid"}`, `{"price":"156","old_price":{}}`} {
		var product platformProduct
		if json.Unmarshal([]byte(body), &product) == nil {
			t.Fatal("malformed or required amounts accepted", body)
		}
	}
}

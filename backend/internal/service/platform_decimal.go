package service

import (
	"bytes"
	"github.com/shopspring/decimal"
)

// Ozon optional prices use both null and "" for an unset amount. Keep strict
// decimal validation for non-empty values and for required sale prices.
type optionalPlatformPrice struct{ decimal.Decimal }

func (p *optionalPlatformPrice) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte(`""`)) || bytes.Equal(data, []byte("null")) {
		p.Decimal = decimal.Zero
		return nil
	}
	return p.Decimal.UnmarshalJSON(data)
}

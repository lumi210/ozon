package model

import "time"

type PaymentReceipt struct {
	ID        uint64 `gorm:"primaryKey"`
	TradeNo   string `gorm:"size:80;uniqueIndex"`
	PayNo     string `gorm:"size:40;uniqueIndex"`
	CreatedAt time.Time
}

func (PaymentReceipt) TableName() string { return "payment_receipt" }

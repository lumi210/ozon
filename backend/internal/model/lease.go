package model

import "time"

type ShopLease struct {
	ShopID    uint64    `gorm:"primaryKey;autoIncrement:false"`
	Owner     string    `gorm:"size:64"`
	ExpiresAt time.Time `gorm:"index"`
}

func (ShopLease) TableName() string { return "shop_lease" }

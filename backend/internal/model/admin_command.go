package model

import "time"

type AdminCommand struct {
	ID          string `gorm:"size:80;primaryKey"`
	PayloadHash string `gorm:"size:64"`
	CreatedAt   time.Time
}

func (AdminCommand) TableName() string { return "admin_command" }

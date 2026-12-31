package model

import "time"

type PortalFeedback struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	Content   string    `gorm:"size:1000;not null" json:"content"`
	Contact   string    `gorm:"size:120;not null" json:"contact"`
	CreatedAt time.Time `gorm:"not null" json:"created_at"`
}

func (PortalFeedback) TableName() string { return "portal_feedback" }

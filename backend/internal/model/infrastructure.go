package model

import "time"

type SyncCursor struct {
	ID        uint64 `gorm:"primaryKey"`
	ShopID    uint64 `gorm:"uniqueIndex:sync_cursor_resource"`
	Resource  string `gorm:"size:64;uniqueIndex:sync_cursor_resource"`
	Cursor    string `gorm:"type:text"`
	UpdatedAt time.Time
}

func (SyncCursor) TableName() string { return "sync_cursor" }

type ScheduledRun struct {
	ID        uint64 `gorm:"primaryKey"`
	Key       string `gorm:"size:160;uniqueIndex"`
	CreatedAt time.Time
}

func (ScheduledRun) TableName() string { return "scheduled_run" }

type BeanHold struct {
	ID        uint64 `gorm:"primaryKey"`
	UserID    uint64 `gorm:"index"`
	BizID     string `gorm:"size:64;uniqueIndex"`
	Amount    int64
	State     string `gorm:"size:24"`
	CreatedAt time.Time
}

func (BeanHold) TableName() string { return "bean_hold" }

type RefreshHistory struct {
	ID        uint64    `gorm:"primaryKey"`
	SessionID string    `gorm:"size:32;index"`
	TokenHash string    `gorm:"size:64;uniqueIndex"`
	ExpiresAt time.Time `gorm:"index"`
}

func (RefreshHistory) TableName() string { return "refresh_history" }

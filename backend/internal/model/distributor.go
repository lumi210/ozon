package model

import "time"

// DiscountPercent is the percentage of the list price paid: 80 means 八折.
type DistributorLevel struct {
	ID              uint64    `json:"id" gorm:"primaryKey"`
	Name            string    `json:"name" gorm:"size:60;uniqueIndex"`
	DiscountPercent int       `json:"discount_percent"`
	Sort            int       `json:"sort"`
	Status          int       `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (DistributorLevel) TableName() string { return "distributor_level" }

type Distributor struct {
	ID        uint64    `json:"id" gorm:"primaryKey"`
	Name      string    `json:"name" gorm:"size:100"`
	Code      string    `json:"code" gorm:"size:32;uniqueIndex"`
	LevelID   uint64    `json:"level_id" gorm:"index"`
	Contact   string    `json:"contact" gorm:"size:120"`
	Remark    string    `json:"remark" gorm:"size:500"`
	Status    int       `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Distributor) TableName() string { return "distributor" }

// One current distributor per user; reassignment is recorded in the admin audit.
type DistributorMember struct {
	UserID        uint64    `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	DistributorID uint64    `json:"distributor_id" gorm:"index"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (DistributorMember) TableName() string { return "distributor_member" }

// A hashed one-use handoff also identifies the resulting read-only session.
type AdminViewTicket struct {
	ID         uint64 `gorm:"primaryKey"`
	TicketHash string `gorm:"size:64;uniqueIndex"`
	AdminID    uint64
	UserID     uint64
	ExpiresAt  time.Time
	UsedAt     *time.Time
	SessionID  string `gorm:"size:32;index"`
	CreatedAt  time.Time
}

func (AdminViewTicket) TableName() string { return "admin_view_ticket" }

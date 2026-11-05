package entity

import (
	"time"

	"gorm.io/gorm"
)

// AppCopilotSession represents a conversation session/thread between a user and Copilot
type AppCopilotSession struct {
	ID        string         `gorm:"column:id;primaryKey;size:64" json:"id"`
	AppUserID uint           `gorm:"column:app_user_id;index;not null" json:"app_user_id"`
	User      *AppUser       `gorm:"foreignKey:AppUserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
	Title     string         `gorm:"column:title;size:255;not null;default:'บทสนทนาใหม่'" json:"title"`
	CreatedAt time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index" json:"-"`

	Messages []AppCopilotMessage `gorm:"foreignKey:SessionID;constraint:OnDelete:CASCADE" json:"messages,omitempty"`
}

// AppCopilotMessage represents a single chat message (user or assistant) in a session
type AppCopilotMessage struct {
	ID        string    `gorm:"column:id;primaryKey;size:64" json:"id"`
	SessionID string    `gorm:"column:session_id;index;size:64;not null" json:"session_id"`
	Role      string    `gorm:"column:role;size:32;not null" json:"role"` // "user", "assistant"
	Content   string    `gorm:"column:content;type:text;not null" json:"content"`
	CardType  string    `gorm:"column:card_type;size:64" json:"card_type,omitempty"`
	CardData  string    `gorm:"column:card_data;type:text" json:"card_data,omitempty"` // JSON string of ActionCard
	Timestamp int64     `gorm:"column:timestamp" json:"timestamp"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

package copilot

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tawunchai/openvas/config"
	"github.com/Tawunchai/openvas/entity"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// generateID creates a collision-resistant unique ID with timestamp and cryptorand bytes
func generateID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%d-%x", prefix, time.Now().Unix(), b)
}

// SessionSummaryDTO represents summary of a session in session list
type SessionSummaryDTO struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	MessageCount int64     `json:"message_count"`
	LastMessage  string    `json:"last_message"`
}

// ListSessionsHandler returns all chat sessions for the authenticated user
func ListSessionsHandler(c *gin.Context) {
	userID := c.GetUint("user_id")
	db := config.DB()
	if db == nil {
		c.JSON(http.StatusOK, gin.H{"data": []SessionSummaryDTO{}})
		return
	}

	var sessions []entity.AppCopilotSession
	if err := db.Where("app_user_id = ?", userID).
		Order("updated_at DESC").
		Find(&sessions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list sessions: " + err.Error()})
		return
	}

	result := make([]SessionSummaryDTO, 0, len(sessions))
	for _, s := range sessions {
		var count int64
		_ = db.Model(&entity.AppCopilotMessage{}).Where("session_id = ?", s.ID).Count(&count).Error

		var lastMsg entity.AppCopilotMessage
		_ = db.Where("session_id = ?", s.ID).Order("created_at DESC").First(&lastMsg).Error

		lastContent := lastMsg.Content
		if utf8.RuneCountInString(lastContent) > 60 {
			runes := []rune(lastContent)
			lastContent = string(runes[:60]) + "..."
		}

		result = append(result, SessionSummaryDTO{
			ID:           s.ID,
			Title:        s.Title,
			CreatedAt:    s.CreatedAt,
			UpdatedAt:    s.UpdatedAt,
			MessageCount: count,
			LastMessage:  lastContent,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// CreateSessionHandler creates a new chat session for the authenticated user
func CreateSessionHandler(c *gin.Context) {
	userID := c.GetUint("user_id")
	db := config.DB()
	if db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database unavailable"})
		return
	}

	var body struct {
		Title string `json:"title"`
	}
	_ = c.ShouldBindJSON(&body)

	title := strings.TrimSpace(body.Title)
	if title == "" {
		title = "บทสนทนาใหม่"
	}

	session := entity.AppCopilotSession{
		ID:        generateID("session"),
		AppUserID: userID,
		Title:     title,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := db.Create(&session).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create session: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": session})
}

// GetSessionMessagesHandler returns all messages in a specific session
func GetSessionMessagesHandler(c *gin.Context) {
	userID := c.GetUint("user_id")
	sessionID := strings.TrimSpace(c.Param("id"))
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session id is required"})
		return
	}

	db := config.DB()
	if db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database unavailable"})
		return
	}

	var session entity.AppCopilotSession
	if err := db.Where("id = ? AND app_user_id = ?", sessionID, userID).First(&session).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var dbMsgs []entity.AppCopilotMessage
	if err := db.Where("session_id = ?", sessionID).Order("created_at ASC").Find(&dbMsgs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	messages := make([]ChatMessage, 0, len(dbMsgs))
	for _, m := range dbMsgs {
		msg := ChatMessage{
			ID:        m.ID,
			Role:      ChatRole(m.Role),
			Content:   m.Content,
			Timestamp: m.Timestamp,
		}
		if msg.Timestamp == 0 {
			msg.Timestamp = m.CreatedAt.UnixMilli()
		}
		if m.CardData != "" {
			var card ActionCard
			if err := json.Unmarshal([]byte(m.CardData), &card); err == nil {
				msg.Card = &card
			}
		}
		messages = append(messages, msg)
	}

	c.JSON(http.StatusOK, gin.H{
		"session":  session,
		"messages": messages,
		"data":     messages,
	})
}

// UpdateSessionHandler allows renaming a session title
func UpdateSessionHandler(c *gin.Context) {
	userID := c.GetUint("user_id")
	sessionID := strings.TrimSpace(c.Param("id"))

	var body struct {
		Title string `json:"title"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Title) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid title is required"})
		return
	}

	db := config.DB()
	if db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database unavailable"})
		return
	}

	var session entity.AppCopilotSession
	if err := db.Where("id = ? AND app_user_id = ?", sessionID, userID).First(&session).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	session.Title = strings.TrimSpace(body.Title)
	session.UpdatedAt = time.Now()
	if err := db.Save(&session).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": session})
}

// DeleteSessionHandler deletes a session and all its messages
func DeleteSessionHandler(c *gin.Context) {
	userID := c.GetUint("user_id")
	sessionID := strings.TrimSpace(c.Param("id"))

	db := config.DB()
	if db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database unavailable"})
		return
	}

	var session entity.AppCopilotSession
	if err := db.Where("id = ? AND app_user_id = ?", sessionID, userID).First(&session).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	_ = db.Where("session_id = ?", sessionID).Delete(&entity.AppCopilotMessage{}).Error
	if err := db.Delete(&session).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deleted", "id": sessionID})
}

// SaveChatMessage saves a message into database under sessionID
func SaveChatMessage(db *gorm.DB, sessionID string, msg ChatMessage) error {
	if db == nil || strings.TrimSpace(sessionID) == "" {
		return nil
	}

	id := msg.ID
	if id == "" {
		id = generateID("msg")
	}

	var cardType, cardData string
	if msg.Card != nil {
		cardType = string(msg.Card.Type)
		if bytes, err := json.Marshal(msg.Card); err == nil {
			cardData = string(bytes)
		}
	}

	ts := msg.Timestamp
	if ts == 0 {
		ts = time.Now().UnixMilli()
	}

	record := entity.AppCopilotMessage{
		ID:        id,
		SessionID: sessionID,
		Role:      string(msg.Role),
		Content:   msg.Content,
		CardType:  cardType,
		CardData:  cardData,
		Timestamp: ts,
		CreatedAt: time.Now(),
	}

	return db.Create(&record).Error
}

// EnsureSession finds or creates a session for user, and sets smart title if first message
func EnsureSession(db *gorm.DB, userID uint, sessionID string, firstPrompt string) (*entity.AppCopilotSession, error) {
	if db == nil {
		return nil, nil
	}

	var session entity.AppCopilotSession
	if strings.TrimSpace(sessionID) != "" {
		err := db.Where("id = ? AND app_user_id = ?", sessionID, userID).First(&session).Error
		if err == nil {
			return &session, nil
		}
	}

	title := generateTitleFromPrompt(firstPrompt)

	session = entity.AppCopilotSession{
		ID:        generateID("session"),
		AppUserID: userID,
		Title:     title,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := db.Create(&session).Error; err != nil {
		return nil, err
	}
	return &session, nil
}

// generateTitleFromPrompt creates a clean, friendly title for a session
func generateTitleFromPrompt(prompt string) string {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "บทสนทนาใหม่"
	}
	lines := strings.Split(prompt, "\n")
	firstLine := strings.TrimSpace(lines[0])
	runes := []rune(firstLine)
	if len(runes) > 35 {
		return string(runes[:35]) + "..."
	}
	return firstLine
}

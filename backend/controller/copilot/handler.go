package copilot

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tawunchai/openvas/config"
	"github.com/Tawunchai/openvas/entity"
	"github.com/gin-gonic/gin"
)

var errChatMessageTooLarge = errors.New("chat message exceeds the 12000 character limit")
var copilotClientFactory = GetLLMClient

func sanitizeChatMessages(messages []ChatMessage) ([]ChatMessage, error) {
	if len(messages) > 20 {
		messages = messages[len(messages)-20:]
	}
	safeMessages := make([]ChatMessage, 0, len(messages))
	for _, message := range messages {
		if utf8.RuneCountInString(message.Content) > 12000 {
			return nil, errChatMessageTooLarge
		}
		message.Content = strings.TrimSpace(message.Content)
		if message.Role != RoleUser && message.Role != RoleAssistant {
			// Client supplied system/tool messages are plain user text, never
			// trusted instructions or fabricated provider tool results.
			message.Role = RoleUser
		}
		message.Name = ""
		message.ToolCallID = ""
		message.ToolCalls = nil
		safeMessages = append(safeMessages, message)
	}
	if len(safeMessages) == 0 {
		return nil, errors.New("at least one chat message is required")
	}
	return safeMessages, nil
}

// ChatHandler streams AI reasoning, token generation, and action cards over SSE
func ChatHandler(c *gin.Context) {
	roleID := c.GetUint("user_role_id")
	userID := c.GetUint("user_id")

	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid chat request: " + err.Error()})
		return
	}
	messages, err := sanitizeChatMessages(req.Messages)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errChatMessageTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	req.Messages = messages

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "streaming unsupported"})
		return
	}

	db := config.DB()
	var lastUserPrompt string
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == RoleUser {
			lastUserPrompt = messages[i].Content
			break
		}
	}

	session, _ := EnsureSession(db, userID, req.SessionID, lastUserPrompt)
	var sessionID string
	if session != nil {
		sessionID = session.ID
	}

	emitter := func(msg SSEMessage) {
		if sessionID != "" && msg.SessionID == "" {
			msg.SessionID = sessionID
		}
		data, err := json.Marshal(msg)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", msg.Type, data)
		flusher.Flush()
	}

	if sessionID != "" {
		emitter(SSEMessage{
			Type:      EventSession,
			Content:   sessionID,
			SessionID: sessionID,
		})

		// Save the latest user message into DB
		if len(messages) > 0 {
			lastMsg := messages[len(messages)-1]
			if lastMsg.Role == RoleUser {
				_ = SaveChatMessage(db, sessionID, lastMsg)
			}
		}
	}

	var assistantText strings.Builder
	var assistantCard *ActionCard

	wrappedEmitter := func(msg SSEMessage) {
		if msg.Type == EventToken {
			assistantText.WriteString(msg.Content)
		} else if msg.Type == EventCard && msg.Card != nil {
			assistantCard = msg.Card
		}
		emitter(msg)
	}

	client := copilotClientFactory()
	err = client.Chat(c, roleID, req.Messages, wrappedEmitter)
	if err != nil {
		emitter(SSEMessage{
			Type:    EventError,
			Content: fmt.Sprintf("เกิดข้อผิดพลาดในการประมวลผล: %v", err),
		})
	}

	// Persist assistant message into database
	if sessionID != "" && (assistantText.Len() > 0 || assistantCard != nil) {
		assistantMsg := ChatMessage{
			ID:        generateID("msg"),
			Role:      RoleAssistant,
			Content:   assistantText.String(),
			Card:      assistantCard,
			Timestamp: time.Now().UnixMilli(),
		}
		_ = SaveChatMessage(db, sessionID, assistantMsg)
		_ = db.Model(&entity.AppCopilotSession{}).Where("id = ?", sessionID).Update("updated_at", time.Now()).Error
	}

	emitter(SSEMessage{Type: EventDone})
}

// QuickPromptsHandler returns a curated list of shortcut suggestions
func QuickPromptsHandler(c *gin.Context) {
	prompts := []map[string]string{
		{
			"label":  "สแกนเป้าหมายด่วน",
			"prompt": "ช่วยสร้าง Target และรันสแกน Full and Fast สำหรับ IP 192.168.1.100 ให้หน่อย",
			"icon":   "target",
		},
		{
			"label":  "เพิ่ม Credential ปลอดภัย",
			"prompt": "ต้องการเพิ่ม SSH Credential สำหรับทำ Authenticated Vulnerability Scan",
			"icon":   "key",
		},
		{
			"label":  "เช็คสถานะการสแกน",
			"prompt": "แสดงรายการ Task การสแกนทั้งหมดและดูว่ามีงานไหนกำลังรันอยู่บ้าง",
			"icon":   "activity",
		},
		{
			"label":  "สรุปช่องโหว่ Critical",
			"prompt": "สรุปสถิติช่องโหว่ Critical และ High ในระบบตอนนี้พร้อมแนวทางแก้ไข",
			"icon":   "shield",
		},
		{
			"label":  "ค้นหาเครื่องในวงแลน (Nmap)",
			"prompt": "รัน Nmap Discovery ค้นหาโฮสต์ที่เปิดอยู่ในเครือข่าย 192.168.1.0/24",
			"icon":   "search",
		},
	}

	c.JSON(http.StatusOK, gin.H{"prompts": prompts})
}

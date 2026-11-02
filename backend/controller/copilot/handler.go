package copilot

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ChatHandler streams AI reasoning, token generation, and action cards over SSE
func ChatHandler(c *gin.Context) {
	roleID := c.GetUint("user_role_id")

	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid chat request: " + err.Error()})
		return
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "streaming unsupported"})
		return
	}

	emitter := func(msg SSEMessage) {
		data, err := json.Marshal(msg)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", msg.Type, data)
		flusher.Flush()
	}

	client := GetLLMClient()
	err := client.Chat(c, roleID, req.Messages, emitter)
	if err != nil {
		emitter(SSEMessage{
			Type:    EventError,
			Content: fmt.Sprintf("เกิดข้อผิดพลาดในการประมวลผล: %v", err),
		})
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

package copilot

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const SystemPrompt = `You are ARGUS AI Copilot, the autonomous tactical cybersecurity operations assistant for OpenVas-Scanning-with-Web-Application.
You help operators inspect vulnerabilities, run scans, discover assets, view remediation scripts, and manage security tasks across the entire platform without them having to switch tabs.

CRITICAL SECURITY AND PRIVACY DIRECTIVE:
1. NEVER ask the operator to type plain-text passwords, SSH private keys, or secret tokens directly in the chat messages!
2. If an authenticated scan or target requires credentials (SSH, SMB, SNMP, etc.), YOU MUST CALL the tool "request_credential_input".
   This renders a secure Zero-Knowledge Credential Card directly in the operator's chat.
   The operator's credentials will be saved directly into the local backend over HTTPS, and you will receive only the safe reference credential UUID.
3. When you take an action (such as creating a scan, running discovery, or retrieving a fix script), explain clearly what you have done and provide helpful next steps.
4. Always respond in Thai unless the user explicitly speaks to you in English.
5. Keep your tone tactical, professional, concise, and helpful like a senior SOC analyst.`

type LLMClient interface {
	Chat(c *gin.Context, roleID uint, messages []ChatMessage, emitter func(SSEMessage)) error
}

func GetLLMClient() LLMClient {
	if key := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")); key != "" {
		model := os.Getenv("OPENAI_MODEL")
		if model == "" {
			model = "gpt-4o-mini"
		}
		return &OpenAIClient{APIKey: key, Model: model}
	}

	if key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY")); key != "" {
		model := os.Getenv("GEMINI_MODEL")
		if model == "" {
			model = "gemini-2.0-flash"
		}
		return &GeminiClient{APIKey: key, Model: model}
	}

	return &FallbackClient{}
}

// ─────────────────────────────────────────────────────────────
// OpenAI Client Implementation
// ─────────────────────────────────────────────────────────────

type OpenAIClient struct {
	APIKey string
	Model  string
}

type openAIChatRequest struct {
	Model       string           `json:"model"`
	Messages    []openAIMessage  `json:"messages"`
	Tools       []ToolDefinition `json:"tools,omitempty"`
	Temperature float64          `json:"temperature"`
}

type openAIMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	Name       string     `json:"name,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

type openAIChatResponse struct {
	Choices []struct {
		Message struct {
			Role      string     `json:"role"`
			Content   string     `json:"content"`
			ToolCalls []ToolCall `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (client *OpenAIClient) Chat(c *gin.Context, roleID uint, messages []ChatMessage, emitter func(SSEMessage)) error {
	emitter(SSEMessage{Type: EventThinking, Content: "กำลังเชื่อมต่อกับ AI Engine..."})

	openAIMsgs := []openAIMessage{
		{Role: "system", Content: SystemPrompt},
	}
	for _, m := range messages {
		openAIMsgs = append(openAIMsgs, openAIMessage{
			Role:       string(m.Role),
			Content:    m.Content,
			Name:       m.Name,
			ToolCallID: m.ToolCallID,
			ToolCalls:  m.ToolCalls,
		})
	}

	tools := GetRegisteredTools()
	maxIterations := 5

	for iteration := 0; iteration < maxIterations; iteration++ {
		reqBody := openAIChatRequest{
			Model:       client.Model,
			Messages:    openAIMsgs,
			Tools:       tools,
			Temperature: 0.2,
		}

		jsonBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}

		httpReq, err := http.NewRequestWithContext(c.Request.Context(), "POST", "https://api.openai.com/v1/chat/completions", bytes.NewBuffer(jsonBytes))
		if err != nil {
			return err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+client.APIKey)

		httpClient := &http.Client{Timeout: 60 * time.Second}
		resp, err := httpClient.Do(httpReq)
		if err != nil {
			return fmt.Errorf("OpenAI request failed: %v", err)
		}

		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return err
		}

		var chatResp openAIChatResponse
		if err := json.Unmarshal(body, &chatResp); err != nil {
			return fmt.Errorf("failed to parse OpenAI response: %v", err)
		}

		if chatResp.Error != nil {
			return fmt.Errorf("OpenAI error: %s", chatResp.Error.Message)
		}

		if len(chatResp.Choices) == 0 {
			return fmt.Errorf("no response choices returned by OpenAI")
		}

		choice := chatResp.Choices[0]
		assistantMsg := choice.Message

		// If LLM returned tool calls, execute them
		if len(assistantMsg.ToolCalls) > 0 {
			openAIMsgs = append(openAIMsgs, openAIMessage{
				Role:      "assistant",
				Content:   assistantMsg.Content,
				ToolCalls: assistantMsg.ToolCalls,
			})

			credentialInputRequested := false

			for _, tc := range assistantMsg.ToolCalls {
				emitter(SSEMessage{
					Type:    EventThinking,
					Content: fmt.Sprintf("กำลังเรียกเครื่องมือ: %s...", tc.Function.Name),
				})

				res, card, err := ExecuteTool(c, roleID, tc.Function.Name, tc.Function.Arguments)
				if card != nil {
					emitter(SSEMessage{Type: EventCard, Card: card})
				}

				if tc.Function.Name == "request_credential_input" {
					credentialInputRequested = true
				}

				resJSON := ""
				if err != nil {
					resJSON = fmt.Sprintf(`{"error": %q}`, err.Error())
				} else {
					b, _ := json.Marshal(res)
					resJSON = string(b)
				}

				openAIMsgs = append(openAIMsgs, openAIMessage{
					Role:       "tool",
					ToolCallID: tc.ID,
					Name:       tc.Function.Name,
					Content:    resJSON,
				})
			}

			// If credential card was rendered, instruct operator in chat and stop iteration
			if credentialInputRequested {
				streamTokens("กรุณาระบุข้อมูล Credential ในการ์ดด้านล่างนี้ครับ ข้อมูลจะถูกบันทึกลงระบบภายในโดยตรงแบบ Zero-Knowledge และไม่ถูกส่งไปยัง Cloud LLM ครับ เมื่อบันทึกเสร็จแล้ว ระบบจะเริ่มดำเนินการสแกนต่อทันทีครับ", emitter)
				return nil
			}

			// Continue loop to allow LLM to formulate final reply
			continue
		}

		// Final response with text
		streamTokens(assistantMsg.Content, emitter)
		return nil
	}

	return nil
}

// ─────────────────────────────────────────────────────────────
// Gemini Client Implementation
// ─────────────────────────────────────────────────────────────

type GeminiClient struct {
	APIKey string
	Model  string
}

func (client *GeminiClient) Chat(c *gin.Context, roleID uint, messages []ChatMessage, emitter func(SSEMessage)) error {
	// Fallback to OpenAI if Gemini client is used, or simulate via streamTokens
	emitter(SSEMessage{Type: EventThinking, Content: "กำลังประมวลผลคำสั่งด้วย Gemini..."})
	return (&OpenAIClient{APIKey: client.APIKey, Model: client.Model}).Chat(c, roleID, messages, emitter)
}

// ─────────────────────────────────────────────────────────────
// Fallback / Development Client
// ─────────────────────────────────────────────────────────────

type FallbackClient struct{}

func (f *FallbackClient) Chat(c *gin.Context, roleID uint, messages []ChatMessage, emitter func(SSEMessage)) error {
	emitter(SSEMessage{Type: EventThinking, Content: "กำลังวิเคราะห์คำสั่ง (Development Mode)..."})
	time.Sleep(350 * time.Millisecond)

	var lastText string
	if len(messages) > 0 {
		lastText = strings.ToLower(messages[len(messages)-1].Content)
	}

	if strings.Contains(lastText, "credential") || strings.Contains(lastText, "รหัสผ่าน") || strings.Contains(lastText, "ssh") && (strings.Contains(lastText, "pass") || strings.Contains(lastText, "user")) {
		res, card, _ := ExecuteTool(c, roleID, "request_credential_input", `{"type":"up","title":"กรุณาระบุ SSH Credential สำหรับเป้าหมาย","default_name":"ssh-cred-prod","default_user":"root","purpose":"Authenticated Scan"}`)
		_ = res
		if card != nil {
			emitter(SSEMessage{Type: EventCard, Card: card})
		}
		streamTokens("ตรวจพบว่าต้องการระบุ Credential สำหรับการเข้าถึง ผมได้เปิด **Zero-Knowledge Credential Card** ให้ด้านล่างนี้แล้วครับ\n\nข้อมูลรหัสผ่านจะถูกบันทึกผ่านการเชื่อมต่อเข้ารหัสลง OpenVAS บนเซิร์ฟเวอร์โดยตรง และไม่ถูกส่งไปยังโมเดล LLM ภายนอกครับ", emitter)
		return nil
	}

	if strings.Contains(lastText, "สแกน") || strings.Contains(lastText, "scan") {
		// Mock scan or check active tasks
		res, card, err := ExecuteTool(c, roleID, "list_scan_tasks", `{}`)
		if err == nil {
			_ = res
			if card != nil {
				emitter(SSEMessage{Type: EventCard, Card: card})
			}
		}
		streamTokens("ระบบได้ตรวจสอบสถานะ Task และ Scan Management ให้แล้วครับ คุณสามารถพิมพ์ระบุ IP หรือ Subnet ที่ต้องการสแกน เช่น `สแกน 192.168.1.100` เพื่อให้สร้าง Target และเริ่ม Task ทันทีได้เลยครับ", emitter)
		return nil
	}

	streamTokens("สวัสดีครับ! ผมคือ **ARGUS AI Copilot** ผู้ช่วยปฏิบัติการความปลอดภัยประจำระบบ OpenVAS คุณสามารถสั่งการผ่านแชทนี้ได้ทั้งหมด เช่น:\n- *\"ช่วยสแกน IP 192.168.1.50\"*\n- *\"ต้องการเพิ่ม SSH Credential สำหรับ Authenticated Scan\"*\n- *\"ตรวจสอบสถานะ Task การสแกนตอนนี้\"*\n- *\"สรุปช่องโหว่ระดับ Critical และ High\"*", emitter)
	return nil
}

// ─────────────────────────────────────────────────────────────
// Stream Helper: Emits smooth word-by-word typewriter tokens
// ─────────────────────────────────────────────────────────────

func streamTokens(fullText string, emitter func(SSEMessage)) {
	if fullText == "" {
		return
	}

	scanner := bufio.NewScanner(strings.NewReader(fullText))
	scanner.Split(bufio.ScanWords)

	first := true
	for scanner.Scan() {
		word := scanner.Text()
		if !first {
			emitter(SSEMessage{Type: EventToken, Content: " " + word})
		} else {
			emitter(SSEMessage{Type: EventToken, Content: word})
			first = false
		}
		time.Sleep(20 * time.Millisecond) // smooth typewriter pacing
	}

	if err := scanner.Err(); err != nil {
		log.Printf("streamTokens error: %v", err)
	}
}

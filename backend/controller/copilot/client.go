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
	"regexp"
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
	// 1. If OLLAMA_API_URL is configured, prioritize local Ollama
	if ollamaURL := strings.TrimSpace(os.Getenv("OLLAMA_API_URL")); ollamaURL != "" {
		model := os.Getenv("OLLAMA_MODEL")
		if model == "" {
			model = "qwen2.5:7b"
		}
		return &OpenAIClient{
			APIKey:  "ollama",
			Model:   model,
			BaseURL: strings.TrimRight(ollamaURL, "/"),
		}
	}

	// 2. If GEMINI_API_KEY is present and not empty, use Gemini
	if key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY")); key != "" {
		model := os.Getenv("GEMINI_MODEL")
		if model == "" {
			model = "gemini-flash-latest"
		}
		return &GeminiClient{APIKey: key, Model: model}
	}

	// 3. If OPENAI_API_KEY is present and not empty, use OpenAI
	if key := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")); key != "" {
		model := os.Getenv("OPENAI_MODEL")
		if model == "" {
			model = "gpt-4o-mini"
		}
		return &OpenAIClient{APIKey: key, Model: model}
	}

	return &SmartLocalAgent{}
}

// ─────────────────────────────────────────────────────────────
// Gemini Client Implementation (Native Google Gemini REST API)
// ─────────────────────────────────────────────────────────────

type GeminiClient struct {
	APIKey string
	Model  string
}

type geminiPart struct {
	Text         string            `json:"text,omitempty"`
	FunctionCall *geminiFuncCall   `json:"functionCall,omitempty"`
	FunctionResp *geminiFuncResp   `json:"functionResponse,omitempty"`
}

type geminiFuncCall struct {
	Name string                 `json:"name"`
	Args map[string]interface{} `json:"args"`
}

type geminiFuncResp struct {
	Name     string                 `json:"name"`
	Response map[string]interface{} `json:"response"`
}

type geminiContent struct {
	Role  string       `json:"role"`
	Parts []geminiPart `json:"parts"`
}

type geminiRequest struct {
	SystemInstruction *geminiContent      `json:"systemInstruction,omitempty"`
	Contents          []geminiContent     `json:"contents"`
	Tools             []geminiToolWrapper `json:"tools,omitempty"`
}

type geminiToolWrapper struct {
	FunctionDeclarations []FunctionSpec `json:"functionDeclarations"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Role  string       `json:"role"`
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

func (client *GeminiClient) Chat(c *gin.Context, roleID uint, messages []ChatMessage, emitter func(SSEMessage)) error {
	emitter(SSEMessage{Type: EventThinking, Content: "กำลังเชื่อมต่อกับ Google Gemini..."})

	// Prepare Gemini Tools
	rawTools := GetRegisteredTools()
	funcDecls := make([]FunctionSpec, 0, len(rawTools))
	for _, t := range rawTools {
		funcDecls = append(funcDecls, t.Function)
	}

	contents := make([]geminiContent, 0)
	for _, m := range messages {
		role := "user"
		if m.Role == RoleAssistant {
			role = "model"
		}
		contents = append(contents, geminiContent{
			Role:  role,
			Parts: []geminiPart{{Text: m.Content}},
		})
	}

	sysInstruction := &geminiContent{
		Parts: []geminiPart{{Text: SystemPrompt}},
	}

	maxIterations := 5
	for iteration := 0; iteration < maxIterations; iteration++ {
		reqBody := geminiRequest{
			SystemInstruction: sysInstruction,
			Contents:          contents,
			Tools: []geminiToolWrapper{
				{FunctionDeclarations: funcDecls},
			},
		}

		jsonBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}

		url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", client.Model, client.APIKey)
		httpReq, err := http.NewRequestWithContext(c.Request.Context(), "POST", url, bytes.NewBuffer(jsonBytes))
		if err != nil {
			return err
		}
		httpReq.Header.Set("Content-Type", "application/json")

		httpClient := &http.Client{Timeout: 30 * time.Second}
		resp, err := httpClient.Do(httpReq)
		if err != nil {
			// On network error or timeout, seamlessly fallback to Smart Local Agent
			log.Printf("Gemini network error: %v, falling back to local agent", err)
			return (&SmartLocalAgent{}).Chat(c, roleID, messages, emitter)
		}

		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return err
		}

		var geminiResp geminiResponse
		if err := json.Unmarshal(body, &geminiResp); err != nil {
			return fmt.Errorf("failed to parse Gemini response: %v", err)
		}

		// Check for quota exhaustion / depleted credits
		if geminiResp.Error != nil {
			log.Printf("Gemini API error [%d]: %s", geminiResp.Error.Code, geminiResp.Error.Message)
			if geminiResp.Error.Code == 402 || geminiResp.Error.Code == 429 || strings.Contains(geminiResp.Error.Message, "credits are depleted") || strings.Contains(geminiResp.Error.Message, "RESOURCE_EXHAUSTED") {
				// Transparently fallback to Smart Local Agent
				return (&SmartLocalAgent{Notice: "⚠️ หมายเหตุ: บัญชีคลาวด์แจ้งเตือนเครดิตหมด — ระบบสลับมาประมวลผลผ่าน Smart Engine ภายในเพื่อความต่อเนื่องให้ทันทีครับ"}).Chat(c, roleID, messages, emitter)
			}
			return fmt.Errorf("Gemini error: %s", geminiResp.Error.Message)
		}

		if len(geminiResp.Candidates) == 0 {
			return fmt.Errorf("no response candidates returned from Gemini")
		}

		candidate := geminiResp.Candidates[0]
		hasToolCall := false
		credentialRequested := false

		for _, part := range candidate.Content.Parts {
			if part.FunctionCall != nil {
				hasToolCall = true
				fc := part.FunctionCall
				emitter(SSEMessage{
					Type:    EventThinking,
					Content: fmt.Sprintf("กำลังเรียกเครื่องมือ: %s...", fc.Name),
				})

				argsJSON, _ := json.Marshal(fc.Args)
				res, card, _ := ExecuteTool(c, roleID, fc.Name, string(argsJSON))
				if card != nil {
					emitter(SSEMessage{Type: EventCard, Card: card})
				}

				if fc.Name == "request_credential_input" {
					credentialRequested = true
				}

				// Append function response back to contents
				resMap := map[string]interface{}{}
				if res != nil {
					b, _ := json.Marshal(res)
					_ = json.Unmarshal(b, &resMap)
				}

				contents = append(contents, geminiContent{
					Role:  "model",
					Parts: []geminiPart{{FunctionCall: fc}},
				})
				contents = append(contents, geminiContent{
					Role: "function",
					Parts: []geminiPart{
						{
							FunctionResp: &geminiFuncResp{
								Name:     fc.Name,
								Response: resMap,
							},
						},
					},
				})
			} else if part.Text != "" && !hasToolCall {
				streamTokens(part.Text, emitter)
			}
		}

		if credentialRequested {
			streamTokens("กรุณาระบุข้อมูล Credential ในการ์ดด้านล่างนี้ครับ ข้อมูลจะถูกบันทึกลงระบบภายในโดยตรงแบบ Zero-Knowledge และไม่ถูกส่งไปยังโมเดลภายนอกครับ เมื่อบันทึกเสร็จระบบจะดำเนินการต่อทันทีครับ", emitter)
			return nil
		}

		if !hasToolCall {
			return nil
		}
	}

	return nil
}

// ─────────────────────────────────────────────────────────────
// OpenAI Client Implementation
// ─────────────────────────────────────────────────────────────

type OpenAIClient struct {
	APIKey  string
	Model   string
	BaseURL string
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
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

func (client *OpenAIClient) Chat(c *gin.Context, roleID uint, messages []ChatMessage, emitter func(SSEMessage)) error {
	thinkingMsg := "กำลังเชื่อมต่อกับ AI Engine..."
	endpoint := "https://api.openai.com/v1/chat/completions"
	if client.BaseURL != "" {
		endpoint = client.BaseURL + "/chat/completions"
		thinkingMsg = fmt.Sprintf("กำลังคิดผ่าน Ollama (%s)...", client.Model)
	}
	emitter(SSEMessage{Type: EventThinking, Content: thinkingMsg})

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

		httpReq, err := http.NewRequestWithContext(c.Request.Context(), "POST", endpoint, bytes.NewBuffer(jsonBytes))
		if err != nil {
			return err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if client.APIKey != "" && client.APIKey != "ollama" {
			httpReq.Header.Set("Authorization", "Bearer "+client.APIKey)
		}

		httpClient := &http.Client{Timeout: 90 * time.Second}
		resp, err := httpClient.Do(httpReq)
		if err != nil {
			log.Printf("LLM endpoint connection error (%s): %v", endpoint, err)
			return (&SmartLocalAgent{
				Notice: fmt.Sprintf("⚠️ ไม่สามารถเชื่อมต่อกับโมเดลที่ %s ได้ (%v) — สลับมาใช้ Smart Local Agent ชั่วคราวครับ", endpoint, err),
			}).Chat(c, roleID, messages, emitter)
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
			log.Printf("OpenAI API error: %s", chatResp.Error.Message)
			if strings.Contains(chatResp.Error.Message, "no credits") || strings.Contains(chatResp.Error.Message, "billing") || strings.Contains(chatResp.Error.Message, "quota") {
				return (&SmartLocalAgent{Notice: "⚠️ หมายเหตุ: บัญชี OpenAI แจ้งเตือนเครดิตหมด — ระบบสลับมาประมวลผลผ่าน Smart Engine ภายในเพื่อความต่อเนื่องให้ทันทีครับ"}).Chat(c, roleID, messages, emitter)
			}
			return fmt.Errorf("OpenAI error: %s", chatResp.Error.Message)
		}

		if len(chatResp.Choices) == 0 {
			return fmt.Errorf("no response choices returned by OpenAI")
		}

		choice := chatResp.Choices[0]
		assistantMsg := choice.Message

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

			if credentialInputRequested {
				streamTokens("กรุณาระบุข้อมูล Credential ในการ์ดด้านล่างนี้ครับ ข้อมูลจะถูกบันทึกลงระบบภายในโดยตรงแบบ Zero-Knowledge และไม่ถูกส่งไปยังโมเดลภายนอกครับ เมื่อบันทึกเสร็จระบบจะดำเนินการต่อทันทีครับ", emitter)
				return nil
			}

			continue
		}

		streamTokens(assistantMsg.Content, emitter)
		return nil
	}

	return nil
}

// ─────────────────────────────────────────────────────────────
// Smart Local Agent (Autonomous Offline / Fallback Engine)
// ─────────────────────────────────────────────────────────────

type SmartLocalAgent struct {
	Notice string
}

func (s *SmartLocalAgent) Chat(c *gin.Context, roleID uint, messages []ChatMessage, emitter func(SSEMessage)) error {
	emitter(SSEMessage{Type: EventThinking, Content: "กำลังวิเคราะห์คำสั่งผ่าน ARGUS Tactical Engine..."})
	time.Sleep(300 * time.Millisecond)

	var lastText string
	if len(messages) > 0 {
		lastText = strings.TrimSpace(messages[len(messages)-1].Content)
	}
	lowerText := strings.ToLower(lastText)

	prefix := ""
	if s.Notice != "" {
		prefix = s.Notice + "\n\n"
	}

	// 1. IP Address or Scan Intent
	ipRegex := regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?:/\d{1,2})?\b`)
	foundIP := ipRegex.FindString(lastText)

	isLocalhostScan := false
	if foundIP == "" && (strings.Contains(lowerText, "localhost") || strings.Contains(lowerText, "เครื่องนี้") || strings.Contains(lowerText, "เครื่องผม") || strings.Contains(lowerText, "เครื่องตัวเอง")) {
		foundIP = "172.20.0.1" // Host gateway accessible from inside Docker
		isLocalhostScan = true
	}

	if strings.Contains(lowerText, "credential") || strings.Contains(lowerText, "รหัสผ่าน") || (strings.Contains(lowerText, "ssh") && (strings.Contains(lowerText, "user") || strings.Contains(lowerText, "pass") || strings.Contains(lowerText, "key"))) {
		targetHost := foundIP
		if targetHost == "" {
			targetHost = "192.168.1.50"
		}
		cardArgs := fmt.Sprintf(`{"type":"up","title":"กรุณาระบุ SSH Credential สำหรับเป้าหมาย %s","default_name":"ssh-%s","default_user":"root","target_host":"%s","purpose":"Authenticated Scan"}`, targetHost, targetHost, targetHost)
		_, card, _ := ExecuteTool(c, roleID, "request_credential_input", cardArgs)
		if card != nil {
			emitter(SSEMessage{Type: EventCard, Card: card})
		}
		streamTokens(prefix+"ผมได้เปิด **Zero-Knowledge Credential Card** ให้ด้านล่างนี้แล้วครับ\n\n🔒 รหัสผ่านของคุณจะถูกเข้ารหัสและบันทึกลง OpenVAS ภายในเครื่องนี้โดยตรง **ไม่มีการส่งข้อมูลความลับออกนอกเครื่องเด็ดขาด** เมื่อกรอกและกดบันทึกแล้ว ระบบจะดำเนินการต่อทันทีครับ", emitter)
		return nil
	}

	if (strings.Contains(lowerText, "สแกน") || strings.Contains(lowerText, "scan")) && foundIP != "" {
		taskName := fmt.Sprintf("Scan-%s-%s", foundIP, time.Now().Format("150405"))
		scanArgs := fmt.Sprintf(`{"hosts":"%s","task_name":"%s"}`, foundIP, taskName)
		_, card, err := ExecuteTool(c, roleID, "create_and_start_scan", scanArgs)
		if err != nil {
			streamTokens(prefix+fmt.Sprintf("⚠️ ไม่สามารถเริ่มสแกนได้: %v", err), emitter)
			return nil
		}
		if card != nil {
			emitter(SSEMessage{Type: EventCard, Card: card})
		}
		if isLocalhostScan {
			streamTokens(prefix+fmt.Sprintf("สร้าง Target และเริ่ม Task การสแกนสำหรับเครื่องโฮสต์ของคุณ (`%s` - Host Gateway) เรียบร้อยแล้วครับ! คุณสามารถติดตามสถานะการสแกนผ่านการ์ดด้านล่างนี้ หรือสั่งหยุดสแกนได้ทันทีครับ", foundIP), emitter)
		} else {
			streamTokens(prefix+fmt.Sprintf("สร้าง Target และเริ่ม Task การสแกนสำหรับเป้าหมาย `%s` เรียบร้อยแล้วครับ! คุณสามารถติดตามสถานะการสแกนผ่านการ์ดด้านล่างนี้ หรือสั่งหยุดสแกนได้ทันทีครับ", foundIP), emitter)
		}
		return nil
	}

	if strings.Contains(lowerText, "task") || strings.Contains(lowerText, "สถานะ") || strings.Contains(lowerText, "status") || strings.Contains(lowerText, "สแกน") {
		res, card, err := ExecuteTool(c, roleID, "list_scan_tasks", `{}`)
		_ = res
		_ = card
		if err != nil {
			streamTokens(prefix+fmt.Sprintf("⚠️ ไม่สามารถดึงสถานะงานได้: %v", err), emitter)
			return nil
		}

		if tasksList, ok := res.([]map[string]interface{}); ok && len(tasksList) > 0 {
			var sb strings.Builder
			sb.WriteString(prefix)
			sb.WriteString("📋 **รายการ Task การสแกนในระบบ:**\n\n")
			for i, t := range tasksList {
				if i >= 5 {
					break
				}
				sb.WriteString(fmt.Sprintf("- **%s** (สถานะ: `%s`, ความคืบหน้า: `%v%%`, เป้าหมาย: `%v`)\n", t["name"], t["status"], t["progress"], t["target_name"]))
			}
			sb.WriteString("\nคุณสามารถพิมพ์สั่ง `สแกน <IP>` เพื่อเริ่มงานใหม่ หรือสั่ง `หยุดสแกน` ได้ทันทีครับ")
			streamTokens(sb.String(), emitter)
			return nil
		}

		streamTokens(prefix+"ขณะนี้ยังไม่มี Task การสแกนที่กำลังทำงานอยู่ครับ คุณสามารถพิมพ์ระบุ IP หรือ Subnet เช่น `สแกน 192.168.1.100` เพื่อให้ระบบสร้าง Target และเริ่มสแกนทันทีได้เลยครับ", emitter)
		return nil
	}

	if strings.Contains(lowerText, "ช่องโหว่") || strings.Contains(lowerText, "vulnerability") || strings.Contains(lowerText, "vuln") {
		res, _, _ := ExecuteTool(c, roleID, "get_vulnerabilities_summary", `{}`)
		if m, ok := res.(map[string]interface{}); ok {
			text := fmt.Sprintf("%s🛡️ **สรุปช่องโหว่ในระบบปัจจุบัน:**\n- 🔴 **Critical:** %v รายการ\n- 🟠 **High:** %v รายการ\n- 🟡 **Medium:** %v รายการ\n- 🔵 **Low:** %v รายการ\n\nรวมทั้งหมด **%v** รายการ ต้องการให้ดึง Fix Script ของรายการใด หรือสั่งสแกนซ้ำแจ้งได้เลยครับ",
				prefix, m["critical_count"], m["high_count"], m["medium_count"], m["low_count"], m["total"])
			streamTokens(text, emitter)
			return nil
		}
	}

	if strings.Contains(lowerText, "ค้นหา") || strings.Contains(lowerText, "discovery") || strings.Contains(lowerText, "nmap") {
		res, _, _ := ExecuteTool(c, roleID, "list_discovered_hosts", `{}`)
		if hosts, ok := res.([]map[string]interface{}); ok && len(hosts) > 0 {
			var sb strings.Builder
			sb.WriteString(prefix)
			sb.WriteString("🔍 **อุปกรณ์และ IP ที่ตรวจพบในเครือข่ายล่าสุด:**\n\n")
			for i, h := range hosts {
				if i >= 6 {
					break
				}
				sb.WriteString(fmt.Sprintf("- IP: `%v` (พอร์ตเปิด: `%v`, รู้จักแล้ว: `%v`)\n", h["ip"], h["open_ports"], h["is_known_target"]))
			}
			streamTokens(sb.String(), emitter)
			return nil
		}
	}

	// Default Welcome & Capabilities
	welcome := fmt.Sprintf("%sสวัสดีครับ! ผมคือ **ARGUS AI Copilot** ผู้ช่วยควบคุมระบบ OpenVAS เต็มรูปแบบ\n\nคุณสามารถพิมพ์สั่งการได้โดยไม่ต้องเปิดแท็บเอง เช่น:\n- *\"ช่วยสแกน IP 192.168.1.50\"* (สร้าง Target และ Task ทันที)\n- *\"เพิ่ม Credential SSH สำหรับ 192.168.1.50\"* (เปิด Zero-Knowledge Card ให้กรอก)\n- *\"ตรวจสอบสถานะการสแกนตอนนี้\"*\n- *\"สรุปภาพรวมช่องโหว่ Critical ในระบบ\"*\n- *\"ค้นหาเครื่องในวงแลนด้วย Nmap\"*", prefix)
	streamTokens(welcome, emitter)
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
		time.Sleep(18 * time.Millisecond) // smooth typewriter pacing
	}

	if err := scanner.Err(); err != nil {
		log.Printf("streamTokens error: %v", err)
	}
}

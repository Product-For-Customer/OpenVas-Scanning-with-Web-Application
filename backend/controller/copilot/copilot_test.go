package copilot_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tawunchai/openvas/controller/copilot"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/gomega"
)

func TestCopilotRegisteredTools(t *testing.T) {
	g := NewWithT(t)

	tools := copilot.GetRegisteredTools()
	g.Expect(len(tools)).To(BeNumerically(">=", 5))

	// Verify request_credential_input tool exists
	var credTool *copilot.ToolDefinition
	for i := range tools {
		if tools[i].Function.Name == "request_credential_input" {
			credTool = &tools[i]
			break
		}
	}
	g.Expect(credTool).NotTo(BeNil())
	g.Expect(credTool.Function.Description).To(ContainSubstring("zero-knowledge"))

	toolMap := make(map[string]copilot.ToolDefinition)
	for _, tool := range tools {
		toolMap[tool.Function.Name] = tool
	}
	g.Expect(toolMap).To(HaveKey("update_scan_target"))
	g.Expect(toolMap).To(HaveKey("delete_scan_target"))
	g.Expect(toolMap).To(HaveKey("list_scan_targets"))
	g.Expect(toolMap).To(HaveKey("start_scan_task"))
	g.Expect(toolMap).To(HaveKey("create_scan_task"))

	updateTargetParams := toolMap["update_scan_target"].Function.Parameters
	props, ok := updateTargetParams["properties"].(map[string]interface{})
	g.Expect(ok).To(BeTrue())
	g.Expect(props).To(HaveKey("name"))
	g.Expect(props).To(HaveKey("hosts"))
}

func TestCopilotQuickPrompts(t *testing.T) {
	g := NewWithT(t)
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.GET("/copilot/quick-prompts", copilot.QuickPromptsHandler)

	req := httptest.NewRequest(http.MethodGet, "/copilot/quick-prompts", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	g.Expect(w.Code).To(Equal(http.StatusOK))

	var body struct {
		Prompts []map[string]string `json:"prompts"`
	}
	err := json.Unmarshal(w.Body.Bytes(), &body)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(len(body.Prompts)).To(BeNumerically(">=", 3))
}

func TestGetLLMClientGroq(t *testing.T) {
	g := NewWithT(t)

	t.Setenv("GROQ_API_KEY", "gsk-test-key-123")
	t.Setenv("GROQ_MODEL", "qwen/qwen3.8-27b")
	t.Setenv("OLLAMA_API_URL", "http://localhost:11434")

	client := copilot.GetLLMClient()
	openAIClient, ok := client.(*copilot.OpenAIClient)
	g.Expect(ok).To(BeTrue())
	g.Expect(openAIClient.APIKey).To(Equal("gsk-test-key-123"))
	g.Expect(openAIClient.Model).To(Equal("qwen/qwen3.8-27b"))
	g.Expect(openAIClient.BaseURL).To(Equal("https://api.groq.com/openai/v1"))
}

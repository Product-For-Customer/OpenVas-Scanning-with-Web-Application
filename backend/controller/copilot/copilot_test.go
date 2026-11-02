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

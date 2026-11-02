package copilot

// ChatRole represents the message sender role
type ChatRole string

const (
	RoleSystem    ChatRole = "system"
	RoleUser      ChatRole = "user"
	RoleAssistant ChatRole = "assistant"
	RoleTool      ChatRole = "tool"
)

// ToolCall represents an LLM tool call invocation
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// ChatMessage represents a single message in the chat history
type ChatMessage struct {
	Role       ChatRole   `json:"role"`
	Content    string     `json:"content"`
	Name       string     `json:"name,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

// ChatRequest represents the incoming request payload from frontend
type ChatRequest struct {
	Messages []ChatMessage `json:"messages" binding:"required"`
}

// SSEEventType represents the type of server-sent event
type SSEEventType string

const (
	EventThinking SSEEventType = "thinking"
	EventToken    SSEEventType = "token"
	EventCard     SSEEventType = "card"
	EventToolCall SSEEventType = "tool_call"
	EventError    SSEEventType = "error"
	EventDone     SSEEventType = "done"
)

// SSEMessage represents a message sent over SSE
type SSEMessage struct {
	Type    SSEEventType `json:"type"`
	Content string       `json:"content,omitempty"`
	Card    *ActionCard  `json:"card,omitempty"`
}

// ActionCardType represents different UI cards rendered in chat
type ActionCardType string

const (
	CardCredentialInput   ActionCardType = "credential_input"
	CardScanStatus        ActionCardType = "scan_status"
	CardRemediationScript ActionCardType = "remediation_script"
	CardConfirmation      ActionCardType = "confirmation"
	CardTargetSummary     ActionCardType = "target_summary"
	CardVulnerabilityList ActionCardType = "vulnerability_list"
)

// ActionCard represents an interactive card rendered inside the chat flow
type ActionCard struct {
	ID        string         `json:"id"`
	Type      ActionCardType `json:"type"`
	Title     string         `json:"title"`
	Data      interface{}    `json:"data"`
	Timestamp int64          `json:"timestamp"`
}

// CredentialInputCardData defines the zero-knowledge credential prompt
type CredentialInputCardData struct {
	Type        string `json:"type"` // "up" (Username/Password), "key" (SSH Key), "snmp"
	Title       string `json:"title"`
	Description string `json:"description"`
	DefaultName string `json:"default_name"`
	DefaultUser string `json:"default_user"`
	TargetHost  string `json:"target_host"`
	Purpose     string `json:"purpose"`
}

// ScanStatusCardData defines live scan status card in chat
type ScanStatusCardData struct {
	TaskID      string  `json:"task_id"`
	TaskName    string  `json:"task_name"`
	TargetID    string  `json:"target_id,omitempty"`
	TargetName  string  `json:"target_name"`
	Hosts       string  `json:"hosts"`
	Status      string  `json:"status"`
	Progress    int     `json:"progress"`
	Severity    float64 `json:"severity"`
	ReportCount int     `json:"report_count"`
}

// RemediationScriptCardData defines fix script card with copy & rescan
type RemediationScriptCardData struct {
	RemediationID uint   `json:"remediation_id"`
	CVE           string `json:"cve"`
	Vulnerability string `json:"vulnerability"`
	Host          string `json:"host"`
	Severity      string `json:"severity"`
	ScriptType    string `json:"script_type"` // "bash" or "powershell"
	Script        string `json:"script"`
	Explanation   string `json:"explanation"`
}

// ConfirmationCardData defines confirmation card for high-risk actions
type ConfirmationCardData struct {
	ActionID    string `json:"action_id"`
	ActionType  string `json:"action_type"` // e.g. "delete_task", "stop_task"
	Title       string `json:"title"`
	Description string `json:"description"`
	TargetName  string `json:"target_name"`
	TargetID    string `json:"target_id"`
}

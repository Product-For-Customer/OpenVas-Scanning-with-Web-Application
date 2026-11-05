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
	ID         string      `json:"id,omitempty"`
	Role       ChatRole    `json:"role"`
	Content    string      `json:"content"`
	Name       string      `json:"name,omitempty"`
	ToolCallID string      `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall  `json:"tool_calls,omitempty"`
	Card       *ActionCard `json:"card,omitempty"`
	Timestamp  int64       `json:"timestamp,omitempty"`
}

// ChatRequest represents the incoming request payload from frontend
type ChatRequest struct {
	SessionID string        `json:"session_id,omitempty"`
	Messages  []ChatMessage `json:"messages" binding:"required"`
}

// SSEEventType represents the type of server-sent event
type SSEEventType string

const (
	EventSession    SSEEventType = "session"
	EventThinking   SSEEventType = "thinking"
	EventToken      SSEEventType = "token"
	EventCard       SSEEventType = "card"
	EventToolCall   SSEEventType = "tool_call"
	EventActionDone SSEEventType = "action_done"
	EventError      SSEEventType = "error"
	EventDone       SSEEventType = "done"
)

// SSEMessage represents a message sent over SSE
type SSEMessage struct {
	Type      SSEEventType `json:"type"`
	Content   string       `json:"content,omitempty"`
	Card      *ActionCard  `json:"card,omitempty"`
	SessionID string       `json:"session_id,omitempty"`
}

// ActionCardType represents different UI cards rendered in chat
type ActionCardType string

const (
	CardCredentialInput   ActionCardType = "credential_input"
	CardScanStatus        ActionCardType = "scan_status"
	CardDiscoveryStatus   ActionCardType = "discovery_status"
	CardRemediationScript ActionCardType = "remediation_script"
	CardConfirmation      ActionCardType = "confirmation"
	CardTargetSummary     ActionCardType = "target_summary"
	CardVulnerabilityList ActionCardType = "vulnerability_list"
	CardExecutionPlan     ActionCardType = "execution_plan"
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

// DiscoveryStatusCardData defines network discovery live tracking card
type DiscoveryStatusCardData struct {
	Subnet     string `json:"subnet"`
	Status     string `json:"status"` // "running", "completed", "failed"
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at,omitempty"`
	HostsFound int    `json:"hosts_found"`
	Error      string `json:"error,omitempty"`
}

// PlanStepItem defines a single step inside an execution plan
type PlanStepItem struct {
	StepNumber int    `json:"step_number"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	ActionType string `json:"action_type"`
}

// ExecutionPlanCardData defines the One-Click Plan Approval card
type ExecutionPlanCardData struct {
	ActionID    string         `json:"action_id"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	TargetHosts string         `json:"target_hosts"`
	TargetName  string         `json:"target_name"`
	TaskName    string         `json:"task_name,omitempty"`
	Steps       []PlanStepItem `json:"steps"`
	Status      string         `json:"status"` // "proposed", "accepted", "completed", "cancelled", "failed"
	Error       string         `json:"error,omitempty"`
	TaskID      string         `json:"task_id,omitempty"`
	TargetID    string         `json:"target_id,omitempty"`
}

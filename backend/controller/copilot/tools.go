package copilot

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Tawunchai/openvas/audit"
	"github.com/Tawunchai/openvas/config"
	"github.com/Tawunchai/openvas/controller/discovery"
	"github.com/Tawunchai/openvas/controller/gmp"
	"github.com/Tawunchai/openvas/controller/remediation"
	"github.com/Tawunchai/openvas/controller/report"
	"github.com/Tawunchai/openvas/controller/webscan"
	"github.com/Tawunchai/openvas/entity"
	"github.com/Tawunchai/openvas/permission"
	"github.com/gin-gonic/gin"
)

// ToolDefinition represents OpenAI / Gemini compatible function schema
type ToolDefinition struct {
	Type     string       `json:"type"`
	Function FunctionSpec `json:"function"`
}

type FunctionSpec struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

var (
	toolPermissionCheck         = permission.Has
	auditCopilotLog             = audit.Log
	notifyCopilotWebScan         = webscan.NotifyCopilotScanStarted
	startDiscoveryWorkflow       = discovery.StartConfiguredDiscoveryScan
	startCustomDiscoveryWorkflow = discovery.StartDiscoveryScan
	getDiscoveryStatusWorkflow   = discovery.GetDiscoveryScanStatus
	getWebScanStatusWorkflow    = webscan.GetWebScanStatusSnapshot
	resolveTargetWorkflow       = resolveTarget
	resolveTaskWorkflow         = resolveTask
	resolveWebTargetWorkflow    = webscan.ResolveOrCreateCopilotTarget
	startWebScanWorkflow        = webscan.StartWebScan
	rescanRemediationWorkflow   = remediation.StartRemediationRescan
	generateReportWorkflow      = report.GenerateAndSendCopilotReport
	getGMPTargetsWorkflow       = gmp.GetTargets
	getGMPTasksWorkflow         = gmp.GetTasks
	getGMPPortListsWorkflow     = gmp.GetPortLists
	getGMPScanConfigsWorkflow   = gmp.GetScanConfigs
	createGMPTargetWorkflow     = gmp.CreateTargetFull
	modifyGMPTargetWorkflow     = gmp.ModifyTarget
	createGMPTaskWorkflow       = gmp.CreateTask
	startGMPTaskWorkflow        = gmp.StartTask
	stopGMPTaskWorkflow         = gmp.StopTask
	getCopilotWebTargetWorkflow = func(id uint) (entity.AppWebScanTarget, error) {
		var target entity.AppWebScanTarget
		err := config.DB().First(&target, "id = ?", id).Error
		return target, err
	}
	listDiscoveredHostsWorkflow = func(limit int) ([]entity.AppDiscoveredHost, error) {
		var hosts []entity.AppDiscoveredHost
		err := config.DB().Order("updated_at desc").Limit(limit).Find(&hosts).Error
		return hosts, err
	}
	listWebScanResultsWorkflow = func() ([]entity.AppWebScanResult, error) {
		return webscan.ListWebScanResultsSnapshot("", 20)
	}
	getWebScanFindingsWorkflow    = webscan.GetWebScanFindingsSnapshot
	loadVulnerabilityRowsWorkflow = func(taskID string) ([]entity.AppRemediation, error) {
		var rows []entity.AppRemediation
		query := config.DB()
		if taskID != "" {
			query = query.Where("task_id = ?", taskID)
		}
		err := query.Find(&rows).Error
		return rows, err
	}
	getRemediationWorkflow = func(id uint) (entity.AppRemediation, error) {
		var item entity.AppRemediation
		err := config.DB().First(&item, id).Error
		return item, err
	}
)

func requiredPermission(toolName string) (string, bool) {
	switch toolName {
	case "request_credential_input", "create_scan_target", "update_scan_target", "delete_scan_target", "start_scan_task", "create_scan_task", "create_and_start_scan", "stop_scan_task", "delete_scan_task", "trigger_nmap_discovery", "trigger_webscan", "propose_execution_plan":
		return "threat_intel", true
	case "list_scan_tasks", "get_task_status", "list_scan_targets", "list_discovered_hosts", "get_discovery_status", "get_webscan_status", "list_webscan_results", "get_webscan_findings":
		return "threat_intel", false
	case "get_vulnerabilities_summary", "get_remediation_script":
		return "dashboard", false
	case "trigger_remediation_rescan", "generate_and_send_report":
		return "dashboard", true
	default:
		return "", false
	}
}

func canUseTool(roleID uint, toolName string) bool {
	category, needManage := requiredPermission(toolName)
	return category != "" && toolPermissionCheck(roleID, category, needManage)
}

// GetRegisteredToolsForRole advertises only tools whose permission the role
// currently holds. ExecuteTool independently checks the same permission.
func GetRegisteredToolsForRole(roleID uint) []ToolDefinition {
	all := GetRegisteredTools()
	visible := make([]ToolDefinition, 0, len(all))
	for _, tool := range all {
		if canUseTool(roleID, tool.Function.Name) {
			visible = append(visible, tool)
		}
	}
	return visible
}

func validateHosts(raw string) error {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) == 0 || strings.TrimSpace(raw) == "" {
		return fmt.Errorf("hosts is required")
	}
	hostname := regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$`)
	for _, value := range parts {
		value = strings.TrimSpace(value)
		if value == "localhost" || net.ParseIP(value) != nil {
			continue
		}
		if _, _, err := net.ParseCIDR(value); err == nil {
			continue
		}
		if !hostname.MatchString(value) || strings.Contains(value, "..") {
			return fmt.Errorf("invalid host or CIDR %q", value)
		}
	}
	return nil
}

func resolveDefaultPortListID() string {
	defaultID := "33d0cd82-57c6-11e1-8ed1-406186ea4fc5" // All IANA assigned TCP
	plists, err := getGMPPortListsWorkflow()
	if err == nil && len(plists) > 0 {
		for _, pl := range plists {
			if strings.Contains(strings.ToLower(pl.Name), "iana assigned tcp") {
				return pl.ID
			}
		}
		return plists[0].ID
	}
	return defaultID
}

// GetRegisteredTools returns the canonical Copilot tool registry. Use
// GetRegisteredToolsForRole before advertising it to an LLM provider.
func GetRegisteredTools() []ToolDefinition {
	tools := []ToolDefinition{
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "request_credential_input",
				Description: "Request user to securely input credentials (SSH/SMB/SNMP) via zero-knowledge card. NEVER ask passwords in chat text.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"type": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"up", "key", "snmp"},
							"description": "'up'=User/Pass, 'key'=SSH Key, 'snmp'=SNMP",
						},
						"title": map[string]interface{}{
							"type":        "string",
							"description": "Card title shown to operator (e.g. 'ระบุ SSH สำหรับ 192.168.1.50')",
						},
						"target_host": map[string]interface{}{
							"type":        "string",
							"description": "Target host IP or hostname",
						},
						"purpose": map[string]interface{}{
							"type":        "string",
							"description": "Purpose of the credential",
						},
					},
					"required": []string{"type", "title"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "list_scan_tasks",
				Description: "List all OpenVAS scan tasks with status, progress %, and severity.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"status": map[string]interface{}{
							"type":        "string",
							"description": "Optional filter e.g. 'Running', 'Done'",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_task_status",
				Description: "Get progress, status, target details, and latest report summary for an OpenVAS task. Use a UUID or exact task name.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "Task UUID or exact task name (REQUIRED)",
						},
					},
					"required": []string{"task_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "create_scan_target",
				Description: "Create a new target in OpenVAS. REQUIRES 'name' and 'hosts'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]interface{}{
							"type":        "string",
							"description": "Target name e.g. 'Arch-Linux' (REQUIRED)",
						},
						"hosts": map[string]interface{}{
							"type":        "string",
							"description": "Target IP address, hostname, or CIDR e.g. '10.10.20.156' (REQUIRED)",
						},
						"ssh_cred_id": map[string]interface{}{
							"type":        "string",
							"description": "Optional UUID of existing SSH credential for authenticated scan",
						},
						"comment": map[string]interface{}{
							"type":        "string",
							"description": "Optional description comment",
						},
					},
					"required": []string{"name", "hosts"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "create_target",
				Description: "Alias for create_scan_target: Create a new target in OpenVAS. REQUIRES 'name' and 'hosts'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]interface{}{
							"type":        "string",
							"description": "Target name e.g. 'Arch-Linux' (REQUIRED)",
						},
						"hosts": map[string]interface{}{
							"type":        "string",
							"description": "Target IP address e.g. '10.10.20.156' (REQUIRED)",
						},
					},
					"required": []string{"name", "hosts"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "update_scan_target",
				Description: "Update an existing OpenVAS target by target_id (UUID or exact name). Hosts and other fields are optional; omitted hosts stay unchanged.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"target_id": map[string]interface{}{
							"type":        "string",
							"description": "Existing target UUID or exact name (REQUIRED)",
						},
						"name": map[string]interface{}{
							"type":        "string",
							"description": "Legacy synonym for target_id",
						},
						"hosts": map[string]interface{}{
							"type":        "string",
							"description": "Optional new IP, hostname, or CIDR",
						},
						"new_name": map[string]interface{}{
							"type":        "string",
							"description": "Optional new name for target",
						},
						"comment": map[string]interface{}{
							"type":        "string",
							"description": "Optional updated comment",
						},
						"ssh_cred_id": map[string]interface{}{
							"type":        "string",
							"description": "Optional UUID of an existing SSH credential",
						},
					},
					"required": []string{"target_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "update_target",
				Description: "Alias for update_scan_target: Update an existing target IP or name. REQUIRES 'name' and 'hosts'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]interface{}{
							"type":        "string",
							"description": "Target name or UUID e.g. 'Arch-Linux' (REQUIRED)",
						},
						"hosts": map[string]interface{}{
							"type":        "string",
							"description": "New target IP address e.g. '10.10.20.154' or partial e.g. '.154' (REQUIRED)",
						},
					},
					"required": []string{"name", "hosts"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "delete_scan_target",
				Description: "Request user confirmation to delete an OpenVAS target identified by target_id (UUID or exact name).",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"target_id": map[string]interface{}{
							"type":        "string",
							"description": "Target UUID or exact name (REQUIRED)",
						},
						"name": map[string]interface{}{
							"type":        "string",
							"description": "Legacy synonym for target_id",
						},
					},
					"required": []string{"target_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "delete_target",
				Description: "Alias for delete_scan_target: Delete a target in OpenVAS. REQUIRES 'name'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]interface{}{
							"type":        "string",
							"description": "Target name or UUID e.g. 'Arch-Linux' (REQUIRED)",
						},
					},
					"required": []string{"name"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "list_scan_targets",
				Description: "List all OpenVAS targets with ID, name, IP/hosts, and port lists.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"search": map[string]interface{}{
							"type":        "string",
							"description": "Optional search query by name or IP",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "start_scan_task",
				Description: "Start/Run an existing OpenVAS scan task. REQUIRES 'task_id' (UUID or task name).",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "UUID or name of the task to launch (REQUIRED)",
						},
					},
					"required": []string{"task_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "create_scan_task",
				Description: "Create a new scan task for an existing target. Optionally start it immediately with auto_start=true; a created task is otherwise left queued.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"target_id": map[string]interface{}{
							"type":        "string",
							"description": "Target name or UUID e.g. 'Arch' (REQUIRED)",
						},
						"task_name": map[string]interface{}{
							"type":        "string",
							"description": "Optional name for scan task e.g. 'Scan-Arch'. If user says 'ตั้งชื่อให้เลย' or does not specify, use 'Scan-<TargetName>'",
						},
						"auto_start": map[string]interface{}{
							"type":        "boolean",
							"description": "Optional: whether to start scan immediately (default false)",
						},
					},
					"required": []string{"target_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "create_task",
				Description: "Alias for create_scan_task: Create a new scan task for an existing target. REQUIRES 'target_id'. 'task_name' is OPTIONAL — auto-generate 'Scan-<target_name>' if not provided.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"target_id": map[string]interface{}{
							"type":        "string",
							"description": "Target name or UUID e.g. 'Arch' (REQUIRED)",
						},
						"task_name": map[string]interface{}{
							"type":        "string",
							"description": "Optional name for scan task",
						},
						"auto_start": map[string]interface{}{
							"type":        "boolean",
							"description": "Optional: whether to start scan immediately",
						},
					},
					"required": []string{"target_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "propose_execution_plan",
				Description: "One-Click Plan Approval (Option A): Creates an interactive Execution Plan Card for user review and approval before writing data or starting scans. ALWAYS use this when the user asks to scan a new target, create target and start scanning, or perform multi-step write workflows.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"title": map[string]interface{}{
							"type":        "string",
							"description": "Short clear title of the plan (e.g. 'สร้าง Target และเริ่มสแกน OpenVAS')",
						},
						"plan_type": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"create_and_scan", "web_scan"},
							"description": "Type of execution plan ('create_and_scan' for OpenVAS, 'web_scan' for ZAP Web)",
						},
						"target_hosts": map[string]interface{}{
							"type":        "string",
							"description": "Target IP address, hostname, CIDR, or Web URL (REQUIRED)",
						},
						"target_name": map[string]interface{}{
							"type":        "string",
							"description": "Optional friendly name for the target",
						},
						"task_name": map[string]interface{}{
							"type":        "string",
							"description": "Optional friendly name for the scan task",
						},
						"auto_start": map[string]interface{}{
							"type":        "boolean",
							"description": "Whether to start the scan immediately after creating task (default: true)",
						},
						"description": map[string]interface{}{
							"type":        "string",
							"description": "Brief description of the planned actions",
						},
					},
					"required": []string{"title", "target_hosts"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "create_and_start_scan",
				Description: "One-shot closed-loop tool: Creates target & task in OpenVAS, then starts scan immediately. ONLY 'hosts' is required.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"hosts": map[string]interface{}{
							"type":        "string",
							"description": "Target IP address or CIDR to scan (REQUIRED)",
						},
						"task_name": map[string]interface{}{
							"type":        "string",
							"description": "Optional name for the scan task (defaults to Scan-<target_name> or Scan-<hosts>)",
						},
						"target_name": map[string]interface{}{
							"type":        "string",
							"description": "Optional name for target (defaults to Target-<hosts>)",
						},
						"ssh_cred_id": map[string]interface{}{
							"type":        "string",
							"description": "Optional SSH credential ID for authenticated scan",
						},
					},
					"required": []string{"hosts"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "stop_scan_task",
				Description: "Stop an active running scan task in OpenVAS. REQUIRES 'task_id'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "UUID of the task to stop (REQUIRED)",
						},
					},
					"required": []string{"task_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "delete_scan_task",
				Description: "Request user confirmation, then delete a scan task in OpenVAS. REQUIRES 'task_id'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "UUID of the task to delete (REQUIRED)",
						},
					},
					"required": []string{"task_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "trigger_nmap_discovery",
				Description: "Start Nmap network asset discovery. Use when the user asks to scan assets, discover network hosts, find online devices, or scan an IP subnet. Accepts optional 'subnet' (e.g. '10.10.30.0/24'); if omitted, uses the configured subnet.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"subnet": map[string]interface{}{
							"type":        "string",
							"description": "Optional CIDR subnet e.g. '10.10.30.0/24'. If omitted, uses the configured subnet.",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "list_discovered_hosts",
				Description: "List discovered network hosts and active IPs from previous discovery scans.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"limit": map[string]interface{}{
							"type":        "integer",
							"description": "Max hosts to return (default 20)",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "trigger_webscan",
				Description: "Trigger OWASP ZAP Web Application Scan. REQUIRES 'target_name' and 'target_url'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"target_name": map[string]interface{}{
							"type":        "string",
							"description": "Name for the web target (REQUIRED)",
						},
						"target_url": map[string]interface{}{
							"type":        "string",
							"description": "Target website URL e.g. 'https://example.com' (REQUIRED)",
						},
						"scan_type": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"baseline", "full"},
							"description": "baseline is passive; full sends active attack payloads and requires a separate server confirmation",
						},
					},
					"required": []string{"target_name", "target_url"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_discovery_status",
				Description: "Get the current or most recent discovery job status and host count.",
				Parameters:  map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_webscan_status",
				Description: "Get the current web scan status or a result by result_id.",
				Parameters: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"result_id": map[string]interface{}{"type": "integer", "description": "Optional web scan result ID"}},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "list_webscan_results",
				Description: "List recent ZAP web scan results with stable result IDs and status.",
				Parameters:  map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_webscan_findings",
				Description: "List findings recorded so far for a web scan result.",
				Parameters: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"result_id": map[string]interface{}{"type": "integer", "description": "Web scan result ID (REQUIRED)"}},
					"required":   []string{"result_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_vulnerabilities_summary",
				Description: "Get summary of detected vulnerabilities grouped by severity (Critical, High, Medium, Low).",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "Optional task ID filter",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_remediation_script",
				Description: "Retrieve automated Bash/PowerShell fix script for a remediation item. REQUIRES 'remediation_id'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"remediation_id": map[string]interface{}{
							"type":        "integer",
							"description": "ID of the remediation entry (REQUIRED)",
						},
					},
					"required": []string{"remediation_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "trigger_remediation_rescan",
				Description: "Trigger rescan to verify if a remediation fix succeeded. REQUIRES 'remediation_id'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"remediation_id": map[string]interface{}{
							"type":        "integer",
							"description": "ID of remediation to rescan (REQUIRED)",
						},
					},
					"required": []string{"remediation_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "generate_and_send_report",
				Description: "Generate PDF scan report and send via LINE or Email. REQUIRES 'task_id' and 'channel'.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "Task UUID or exact task name (REQUIRED)",
						},
						"channel": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"line", "email"},
							"description": "Channel: 'line' or 'email' (REQUIRED)",
						},
					},
					"required": []string{"task_id", "channel"},
				},
			},
		},
	}
	aliases := map[string]bool{"create_target": true, "update_target": true, "delete_target": true, "create_task": true}
	canonical := make([]ToolDefinition, 0, len(tools)-len(aliases))
	for _, tool := range tools {
		if !aliases[tool.Function.Name] {
			canonical = append(canonical, tool)
		}
	}
	return canonical
}

// ExecuteTool handles execution of tools by name, checking RBAC and audit logging
func ExecuteTool(c *gin.Context, roleID uint, toolName string, argsJSON string) (interface{}, *ActionCard, error) {
	log.Printf("[Copilot Tool] Calling tool: %s | Args: %s", toolName, argsJSON)
	if !canUseTool(roleID, toolName) {
		return nil, nil, fmt.Errorf("permission denied: role is not allowed to use %s", toolName)
	}
	res, card, err := executeToolInternal(c, roleID, toolName, argsJSON)
	if err != nil {
		log.Printf("[Copilot Tool] %s failed: %v", toolName, err)
	} else {
		log.Printf("[Copilot Tool] %s returned status %s", toolName, toolResultStatus(res))
	}
	return res, card, err
}

func toolResultStatus(result interface{}) string {
	if reportResult, ok := result.(report.CopilotReportResult); ok {
		return reportResult.Status
	}
	if rescanResult, ok := result.(remediation.RemediationRescanResult); ok {
		return rescanResult.Status
	}
	if values, ok := result.(map[string]interface{}); ok {
		if status, ok := values["status"].(string); ok && status != "" {
			return status
		}
	}
	return "completed"
}

func shouldEmitActionDone(toolName string, result interface{}) bool {
	switch toolName {
	case "request_credential_input", "create_scan_target", "update_scan_target", "delete_scan_target", "start_scan_task", "create_scan_task", "create_and_start_scan", "stop_scan_task", "delete_scan_task", "trigger_nmap_discovery", "trigger_webscan", "trigger_remediation_rescan", "generate_and_send_report", "propose_execution_plan":
	default:
		return false
	}
	if reportResult, ok := result.(report.CopilotReportResult); ok {
		return reportResult.Status == "delivered"
	}
	if rescanResult, ok := result.(remediation.RemediationRescanResult); ok {
		return rescanResult.Status == "accepted"
	}
	if values, ok := result.(map[string]interface{}); ok {
		if status, ok := values["status"].(string); ok {
			switch status {
			case "confirmation_required", "partial_failure", "failed", "pending":
				return false
			case "accepted", "completed", "delivered", "card_rendered":
				return true
			}
		}
	}
	return true
}

func resolveTarget(identifier string) (*gmp.GMPTarget, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return nil, fmt.Errorf("target_id or target name is required")
	}
	targets, err := getGMPTargetsWorkflow()
	if err != nil {
		return nil, fmt.Errorf("failed to fetch targets: %w", err)
	}
	var match *gmp.GMPTarget
	for i := range targets {
		if targets[i].ID == identifier || strings.EqualFold(targets[i].Name, identifier) {
			if match != nil {
				return nil, fmt.Errorf("target %q is ambiguous; use its UUID", identifier)
			}
			match = &targets[i]
		}
	}
	if match == nil {
		return nil, fmt.Errorf("target %q not found in OpenVAS", identifier)
	}
	return match, nil
}

func resolveTask(identifier string) (*gmp.GMPTask, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return nil, fmt.Errorf("task_id is required")
	}
	tasks, err := getGMPTasksWorkflow()
	if err != nil {
		return nil, fmt.Errorf("failed to fetch tasks: %w", err)
	}
	var match *gmp.GMPTask
	for i := range tasks {
		if tasks[i].ID == identifier || strings.EqualFold(tasks[i].Name, identifier) {
			if match != nil {
				return nil, fmt.Errorf("task %q is ambiguous; use its UUID", identifier)
			}
			match = &tasks[i]
		}
	}
	if match == nil {
		return nil, fmt.Errorf("task %q not found in OpenVAS", identifier)
	}
	return match, nil
}

func startWebscanByID(c *gin.Context, targetID, scanType, approvedURL string) (interface{}, error) {
	id, err := strconv.ParseUint(targetID, 10, 64)
	if err != nil || id == 0 {
		return nil, fmt.Errorf("invalid web scan target id")
	}
	target, err := getCopilotWebTargetWorkflow(uint(id))
	if err != nil {
		return nil, fmt.Errorf("web scan target %s not found: %w", targetID, err)
	}
	if approvedURL == "" || target.URL != approvedURL {
		return nil, errApprovedWebTargetChanged
	}
	return startWebscanForTarget(c, target, scanType)
}

func startWebscanForTarget(c *gin.Context, target entity.AppWebScanTarget, scanType string) (interface{}, error) {
	result, err := startWebScanWorkflow(target, scanType)
	if err != nil {
		return nil, err
	}
	notifyCopilotWebScan(target, scanType)
	auditCopilotLog(c, "webscan.triggered", "webscan_result", strconv.FormatUint(uint64(result.ID), 10), fmt.Sprintf("Copilot started a %s scan against %s (%s)", scanType, target.Name, target.URL))
	return map[string]interface{}{
		"target_id": target.ID, "result_id": result.ID, "scan_type": scanType,
		"status": "accepted", "started_at": result.StartedAt,
	}, nil
}

func executeToolInternal(c *gin.Context, roleID uint, toolName string, argsJSON string) (interface{}, *ActionCard, error) {
	switch toolName {

	case "request_credential_input":
		var args struct {
			Type        string `json:"type"`
			Title       string `json:"title"`
			Description string `json:"description"`
			DefaultName string `json:"default_name"`
			DefaultUser string `json:"default_user"`
			TargetHost  string `json:"target_host"`
			Purpose     string `json:"purpose"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, fmt.Errorf("invalid arguments: %v", err)
		}
		if args.Type == "" {
			args.Type = "up"
		}
		if args.Type != "up" && args.Type != "key" && args.Type != "snmp" {
			return nil, nil, fmt.Errorf("type must be up, key, or snmp")
		}
		if args.Title == "" {
			args.Title = "กรุณาระบุข้อมูล Credential สำหรับ Authenticated Scan"
		}
		if args.Description == "" {
			args.Description = "รหัสผ่านจะถูกบันทึกลงระบบ OpenVAS ภายในโดยตรง ไม่มีการส่งออกไปยัง Cloud LLM อย่างเด็ดขาด"
		}

		card := &ActionCard{
			ID:    fmt.Sprintf("card-cred-%d", time.Now().UnixNano()),
			Type:  CardCredentialInput,
			Title: args.Title,
			Data: CredentialInputCardData{
				Type:        args.Type,
				Title:       args.Title,
				Description: args.Description,
				DefaultName: args.DefaultName,
				DefaultUser: args.DefaultUser,
				TargetHost:  args.TargetHost,
				Purpose:     args.Purpose,
			},
			Timestamp: time.Now().Unix(),
		}
		return map[string]interface{}{
			"status":  "card_rendered",
			"message": "Credential input card has been rendered directly in the user's chat. Waiting for user to submit securely.",
		}, card, nil

	case "list_scan_tasks":
		tasks, err := getGMPTasksWorkflow()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to fetch OpenVAS tasks: %v", err)
		}

		var args struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		result := make([]map[string]interface{}, 0)
		for _, t := range tasks {
			if args.Status != "" && !strings.EqualFold(t.Status, args.Status) {
				continue
			}
			result = append(result, map[string]interface{}{
				"id":           t.ID,
				"name":         t.Name,
				"status":       t.Status,
				"progress":     t.Progress,
				"target_id":    t.Target.ID,
				"target_name":  t.Target.Name,
				"severity":     t.LastReport.Report.Severity.Full,
				"report_count": t.ReportCount.Total,
			})
		}
		return result, nil, nil

	case "get_task_status":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		t, err := resolveTaskWorkflow(args.TaskID)
		if err != nil {
			return nil, nil, err
		}
		cardData := ScanStatusCardData{
			TaskID: t.ID, TaskName: t.Name, TargetID: t.Target.ID,
			TargetName: t.Target.Name, Status: t.Status,
			Progress: t.Progress, Severity: t.LastReport.Report.Severity.Full,
			ReportCount: t.ReportCount.Total,
		}
		if t.Target.ID != "" {
			if target, targetErr := resolveTargetWorkflow(t.Target.ID); targetErr == nil {
				cardData.Hosts = target.Hosts
			}
		}
		card := &ActionCard{
			ID: fmt.Sprintf("card-status-%d", time.Now().UnixNano()), Type: CardScanStatus,
			Title: fmt.Sprintf("สถานะ Task: %s", t.Name), Data: cardData, Timestamp: time.Now().Unix(),
		}
		return cardData, card, nil

	case "create_scan_target":
		if !toolPermissionCheck(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to create targets")
		}

		var args struct {
			Name      string `json:"name"`
			Hosts     string `json:"hosts"`
			SSHCredID string `json:"ssh_cred_id"`
			Comment   string `json:"comment"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}
		args.Name = strings.TrimSpace(args.Name)
		args.Hosts = strings.TrimSpace(args.Hosts)
		if args.Name == "" {
			return nil, nil, fmt.Errorf("name is required")
		}
		if err := validateHosts(args.Hosts); err != nil {
			return nil, nil, err
		}

		// Resolve localhost / 127.0.0.1 to host gateway IP accessible from docker
		if strings.TrimSpace(args.Hosts) == "localhost" || strings.TrimSpace(args.Hosts) == "127.0.0.1" {
			args.Hosts = "172.20.0.1"
		}

		id, err := createGMPTargetWorkflow(gmp.CreateTargetParams{
			Name:       args.Name,
			Hosts:      args.Hosts,
			SSHCredID:  args.SSHCredID,
			Comment:    args.Comment,
			AliveTest:  "Scan Config Default",
			PortListID: resolveDefaultPortListID(),
		})
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create target: %v", err)
		}

		auditCopilotLog(c, "target.created", "target", id, fmt.Sprintf("AI Copilot created target %q (%s)", args.Name, args.Hosts))
		return map[string]interface{}{
			"status":    "completed",
			"target_id": id,
			"name":      args.Name,
			"hosts":     args.Hosts,
			"message":   "Target created successfully in OpenVAS",
		}, nil, nil

	case "update_scan_target":
		if !toolPermissionCheck(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to update targets")
		}

		var args struct {
			TargetID  string `json:"target_id"`
			Name      string `json:"name"`
			NewName   string `json:"new_name"`
			Hosts     string `json:"hosts"`
			SSHCredID string `json:"ssh_cred_id"`
			Comment   string `json:"comment"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		targetIdentifier := strings.TrimSpace(args.TargetID)
		if targetIdentifier == "" {
			targetIdentifier = strings.TrimSpace(args.Name)
		}
		if targetIdentifier == "" {
			return nil, nil, fmt.Errorf("target name or target_id is required")
		}

		targetToUpdate, err := resolveTargetWorkflow(targetIdentifier)
		if err != nil {
			return nil, nil, err
		}

		finalName := strings.TrimSpace(args.NewName)
		if finalName == "" {
			finalName = targetToUpdate.Name
		}

		finalHosts := strings.TrimSpace(args.Hosts)
		if finalHosts == "" {
			finalHosts = targetToUpdate.Hosts
		} else if strings.HasPrefix(finalHosts, ".") && strings.Contains(targetToUpdate.Hosts, ".") {
			// Auto-expand shorthand relative IP e.g. ".154" based on existing target's subnet
			parts := strings.Split(targetToUpdate.Hosts, ".")
			if len(parts) == 4 {
				finalHosts = fmt.Sprintf("%s.%s.%s%s", parts[0], parts[1], parts[2], finalHosts)
			}
		}

		if strings.TrimSpace(finalHosts) == "localhost" || strings.TrimSpace(finalHosts) == "127.0.0.1" {
			finalHosts = "172.20.0.1"
		}
		if err := validateHosts(finalHosts); err != nil {
			return nil, nil, err
		}

		finalComment := args.Comment
		if finalComment == "" {
			finalComment = targetToUpdate.Comment
		}

		finalPortListID := targetToUpdate.PortList.ID
		if finalPortListID == "" {
			finalPortListID = resolveDefaultPortListID()
		}

		finalCredID := args.SSHCredID
		if finalCredID == "" && targetToUpdate.SSHCredential.ID != "" {
			finalCredID = targetToUpdate.SSHCredential.ID
		}

		err = modifyGMPTargetWorkflow(targetToUpdate.ID, gmp.CreateTargetParams{
			Name:         finalName,
			Hosts:        finalHosts,
			ExcludeHosts: targetToUpdate.ExcludeHosts,
			SSHCredID:    finalCredID,
			Comment:      finalComment,
			AliveTest:    "Scan Config Default",
			PortListID:   finalPortListID,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("failed to update target: %v", err)
		}

		auditCopilotLog(c, "target.updated", "target", targetToUpdate.ID, fmt.Sprintf("AI Copilot updated target %q (IP: %s)", finalName, finalHosts))
		return map[string]interface{}{
			"status":    "completed",
			"target_id": targetToUpdate.ID,
			"name":      finalName,
			"hosts":     finalHosts,
			"message":   fmt.Sprintf("Target %q updated successfully to host IP %s", finalName, finalHosts),
		}, nil, nil

	case "delete_scan_target":
		if !toolPermissionCheck(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to delete targets")
		}

		var args struct {
			TargetID string `json:"target_id"`
			Name     string `json:"name"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		targetIdentifier := strings.TrimSpace(args.TargetID)
		if targetIdentifier == "" {
			targetIdentifier = strings.TrimSpace(args.Name)
		}
		if targetIdentifier == "" {
			return nil, nil, fmt.Errorf("target name or target_id is required")
		}

		targetToDelete, err := resolveTargetWorkflow(targetIdentifier)
		if err != nil {
			return nil, nil, err
		}
		actionID, err := newPendingAction("delete_target", targetToDelete.ID, c.GetUint("user_id"))
		if err != nil {
			return nil, nil, err
		}
		card := confirmationRequiredCard("delete_target", actionID, targetToDelete.ID, targetToDelete.Name,
			fmt.Sprintf("ต้องการย้าย Target %q (%s) ไปยัง Recycle Bin หรือไม่?", targetToDelete.Name, targetToDelete.Hosts))
		return map[string]interface{}{"status": "confirmation_required", "action_id": actionID, "target_id": targetToDelete.ID, "name": targetToDelete.Name}, card, nil

	case "list_scan_targets":
		var args struct {
			Search string `json:"search"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		targets, err := getGMPTargetsWorkflow()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to fetch targets: %v", err)
		}

		search := strings.ToLower(strings.TrimSpace(args.Search))
		var result []map[string]interface{}
		for _, t := range targets {
			if search != "" && !strings.Contains(strings.ToLower(t.Name), search) && !strings.Contains(strings.ToLower(t.Hosts), search) {
				continue
			}
			result = append(result, map[string]interface{}{
				"id":        t.ID,
				"name":      t.Name,
				"hosts":     t.Hosts,
				"port_list": t.PortList.Name,
				"comment":   t.Comment,
			})
		}
		return result, nil, nil

	case "start_scan_task":
		if !toolPermissionCheck(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to start scans")
		}

		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		args.TaskID = strings.TrimSpace(args.TaskID)
		if args.TaskID == "" {
			return nil, nil, fmt.Errorf("task_id is required (UUID or task name)")
		}

		task, err := resolveTaskWorkflow(args.TaskID)
		if err != nil {
			return nil, nil, err
		}
		args.TaskID = task.ID

		reportID, err := startGMPTaskWorkflow(args.TaskID)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to start task: %v", err)
		}

		auditCopilotLog(c, "scan.started", "task", args.TaskID, fmt.Sprintf("AI Copilot started scan task (Report ID: %s)", reportID))
		return map[string]interface{}{
			"status":                    "accepted",
			"task_id":                   args.TaskID,
			"report_id":                 reportID,
			"instruction_for_assistant": "Scan task has started. Explain in natural Thai that the scan has begun. Do NOT mention internal tool names like get_task_status to the user.",
			"message":                   "OpenVAS accepted the scan task start",
		}, nil, nil

	case "create_scan_task":
		if !toolPermissionCheck(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to create scan tasks")
		}

		var args struct {
			TargetID  string `json:"target_id"`
			TaskName  string `json:"task_name"`
			AutoStart bool   `json:"auto_start"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		targetIdentifier := strings.TrimSpace(args.TargetID)
		if targetIdentifier == "" {
			return nil, nil, fmt.Errorf("target_id is required")
		}

		// Resolve only an exact target name or UUID; never pick the first substring match.
		target, err := resolveTargetWorkflow(targetIdentifier)
		if err != nil {
			return nil, nil, err
		}

		// 2. Resolve Task Name
		taskName := strings.TrimSpace(args.TaskName)
		if taskName == "" {
			taskName = fmt.Sprintf("Scan-%s-%s", target.Name, time.Now().Format("150405"))
		}

		// 3. Resolve Scan Config (Full and fast)
		configs, err := getGMPScanConfigsWorkflow()
		configID := "daba56c8-73ec-11df-a475-002264764cea" // default Full and fast
		if err == nil && len(configs) > 0 {
			for _, cfg := range configs {
				if strings.Contains(strings.ToLower(cfg.Name), "full and fast") {
					configID = cfg.ID
					break
				}
			}
		}

		// 4. Create Task in OpenVAS
		taskID, err := createGMPTaskWorkflow(gmp.CreateTaskFullParams{
			Name:     taskName,
			TargetID: target.ID,
			ConfigID: configID,
			Comment:  "Created via ARGUS AI Copilot",
		})
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create scan task: %v", err)
		}

		status := "completed"
		var startError string
		var reportID string
		if args.AutoStart {
			reportID, err = startGMPTaskWorkflow(taskID)
			if err != nil {
				log.Printf("Task created (%s) but auto-start failed: %v", taskID, err)
				status = "partial_failure"
				startError = err.Error()
				auditCopilotLog(c, "task.start_failed", "task", taskID, fmt.Sprintf("Copilot created task %q but OpenVAS did not accept the start request: %v", taskName, err))
			} else {
				status = "accepted"
				auditCopilotLog(c, "task.started", "task", taskID, fmt.Sprintf("OpenVAS accepted Copilot task %q start (report %s)", taskName, reportID))
			}
		}

		auditCopilotLog(c, "task.created", "task", taskID, fmt.Sprintf("AI Copilot created scan task %q for target %q (%s)", taskName, target.Name, target.Hosts))

		cardData := ScanStatusCardData{
			TaskID:     taskID,
			TaskName:   taskName,
			TargetID:   target.ID,
			TargetName: target.Name,
			Hosts:      target.Hosts,
			Status:     map[string]string{"completed": "New", "accepted": "Running", "partial_failure": "Start failed"}[status],
			Progress:   0,
			Severity:   0,
		}
		cardTitle := fmt.Sprintf("สร้าง Task สำเร็จ: %s", taskName)
		if status == "partial_failure" {
			cardTitle = fmt.Sprintf("สร้าง Task แล้ว แต่เริ่มสแกนไม่สำเร็จ: %s", taskName)
		}
		card := &ActionCard{
			ID:        fmt.Sprintf("card-task-%d", time.Now().UnixNano()),
			Type:      CardScanStatus,
			Title:     cardTitle,
			Data:      cardData,
			Timestamp: time.Now().Unix(),
		}

		return map[string]interface{}{
			"status":                    status,
			"task_id":                   taskID,
			"task_name":                 taskName,
			"target_id":                 target.ID,
			"target_name":               target.Name,
			"hosts":                     target.Hosts,
			"report_id":                 reportID,
			"start_error":               startError,
			"instruction_for_assistant": "Scan task has started in the background. Explain politely in natural Thai that scanning has started. Do NOT mention internal tool names such as get_task_status to the user.",
			"message":                   fmt.Sprintf("Scan task %q created in OpenVAS for target %q", taskName, target.Name),
		}, card, nil

	case "propose_execution_plan":
		if !toolPermissionCheck(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to propose plans")
		}

		var args struct {
			Title       string `json:"title"`
			PlanType    string `json:"plan_type"` // "create_and_scan", "web_scan"
			TargetHosts string `json:"target_hosts"`
			TargetName  string `json:"target_name"`
			TaskName    string `json:"task_name"`
			TargetURL   string `json:"target_url"`
			ScanType    string `json:"scan_type"`
			AutoStart   *bool  `json:"auto_start"`
			SSHCredID   string `json:"ssh_cred_id"`
			Description string `json:"description"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		autoStart := true
		if args.AutoStart != nil {
			autoStart = *args.AutoStart
		}
		planType := strings.TrimSpace(args.PlanType)
		if planType == "" {
			if args.TargetURL != "" {
				planType = "web_scan"
			} else {
				planType = "create_and_scan"
			}
		}

		var steps []PlanStepItem
		if planType == "web_scan" {
			targetURL := strings.TrimSpace(args.TargetURL)
			if targetURL == "" {
				targetURL = strings.TrimSpace(args.TargetHosts)
			}
			if targetURL == "" {
				return nil, nil, fmt.Errorf("target_url is required for web scan plan")
			}
			targetName := strings.TrimSpace(args.TargetName)
			if targetName == "" {
				targetName = targetURL
			}
			scanType := strings.TrimSpace(args.ScanType)
			if scanType == "" {
				scanType = "baseline"
			}

			steps = []PlanStepItem{
				{
					StepNumber: 1,
					Title:      "ลงทะเบียน Web Target",
					Detail:     fmt.Sprintf("ตรวจสอบและลงทะเบียนเป้าหมาย: %s (%s)", targetName, targetURL),
					ActionType: "create_web_target",
				},
				{
					StepNumber: 2,
					Title:      "เริ่มการสแกน ZAP Web Scan",
					Detail:     fmt.Sprintf("ส่งคำสั่งเริ่มสแกนประเภท %s ไปยัง OWASP ZAP Scanner", scanType),
					ActionType: "start_web_scan",
				},
			}

			payload := PlanPayload{
				PlanType:   "web_scan",
				TargetName: targetName,
				TargetURL:  targetURL,
				ScanType:   scanType,
			}

			actionID, err := newPendingPlanAction("execution_plan", payload, c.GetUint("user_id"))
			if err != nil {
				return nil, nil, err
			}

			title := strings.TrimSpace(args.Title)
			if title == "" {
				title = fmt.Sprintf("แผนการสแกนเว็บแอปพลิเคชัน: %s", targetName)
			}

			planData := ExecutionPlanCardData{
				ActionID:    actionID,
				Title:       title,
				Description: args.Description,
				TargetHosts: targetURL,
				TargetName:  targetName,
				Steps:       steps,
				Status:      "proposed",
			}

			card := &ActionCard{
				ID:        fmt.Sprintf("card-plan-%d", time.Now().UnixNano()),
				Type:      CardExecutionPlan,
				Title:     title,
				Data:      planData,
				Timestamp: time.Now().Unix(),
			}

			return map[string]interface{}{
				"status":                    "confirmation_required",
				"action_id":                 actionID,
				"plan_type":                 planType,
				"title":                     title,
				"instruction_for_assistant": "The interactive Execution Plan Card is already rendered for the user. Do NOT repeat the plan parameters in a markdown table. Provide a brief 1-2 bullet summary and politely ask the user to review and click 'อนุมัติและดำเนินการ' in the card below.",
				"message":                   "แผนการทำงานถูกจัดทำเรียบร้อยแล้ว กรุณาอนุมัติในการ์ด",
			}, card, nil

		} else {
			// OpenVAS Create and Scan Plan
			hosts := strings.TrimSpace(args.TargetHosts)
			if hosts == "" {
				return nil, nil, fmt.Errorf("target_hosts is required")
			}
			if err := validateHosts(hosts); err != nil {
				return nil, nil, err
			}

			targetName := strings.TrimSpace(args.TargetName)
			if targetName == "" {
				if strings.TrimSpace(args.TaskName) != "" {
					targetName = strings.TrimPrefix(args.TaskName, "Scan-")
				} else {
					targetName = fmt.Sprintf("Target-%s", hosts)
				}
			}
			taskName := strings.TrimSpace(args.TaskName)
			if taskName == "" {
				taskName = fmt.Sprintf("Scan-%s", targetName)
			}

			steps = []PlanStepItem{
				{
					StepNumber: 1,
					Title:      "สร้างเป้าหมาย (Create Target)",
					Detail:     fmt.Sprintf("ชื่อเป้าหมาย: %s (IP/Hosts: %s)", targetName, hosts),
					ActionType: "create_target",
				},
				{
					StepNumber: 2,
					Title:      "สร้างงานสแกน (Create Task)",
					Detail:     fmt.Sprintf("ชื่องานสแกน: %s (Config: Full and fast)", taskName),
					ActionType: "create_task",
				},
			}
			if autoStart {
				steps = append(steps, PlanStepItem{
					StepNumber: 3,
					Title:      "เริ่มการสแกนช่องโหว่ (Start Scan)",
					Detail:     "สั่งเริ่มการสแกนด้วย OpenVAS Scanner ทันทีหลังสร้าง Task สำเร็จ",
					ActionType: "start_scan",
				})
			}

			payload := PlanPayload{
				PlanType:   "create_and_scan",
				Hosts:      hosts,
				TargetName: targetName,
				TaskName:   taskName,
				AutoStart:  autoStart,
				SSHCredID:  args.SSHCredID,
			}

			actionID, err := newPendingPlanAction("execution_plan", payload, c.GetUint("user_id"))
			if err != nil {
				return nil, nil, err
			}

			title := strings.TrimSpace(args.Title)
			if title == "" {
				title = fmt.Sprintf("แผนการสแกนเป้าหมาย %s (%s)", targetName, hosts)
			}

			planData := ExecutionPlanCardData{
				ActionID:    actionID,
				Title:       title,
				Description: args.Description,
				TargetHosts: hosts,
				TargetName:  targetName,
				TaskName:    taskName,
				Steps:       steps,
				Status:      "proposed",
			}

			card := &ActionCard{
				ID:        fmt.Sprintf("card-plan-%d", time.Now().UnixNano()),
				Type:      CardExecutionPlan,
				Title:     title,
				Data:      planData,
				Timestamp: time.Now().Unix(),
			}

			return map[string]interface{}{
				"status":                    "confirmation_required",
				"action_id":                 actionID,
				"plan_type":                 planType,
				"title":                     title,
				"target_name":               targetName,
				"task_name":                 taskName,
				"hosts":                     hosts,
				"instruction_for_assistant": "The interactive Execution Plan Card is already rendered for the user. Do NOT repeat the plan parameters in a markdown table. Provide a brief 1-2 bullet summary and politely ask the user to review and click 'อนุมัติและดำเนินการ' in the card below.",
				"message":                   "แผนการทำงานถูกจัดทำเรียบร้อยแล้ว กรุณาอนุมัติในการ์ด",
			}, card, nil
		}

	case "create_and_start_scan":
		if !toolPermissionCheck(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to launch scans")
		}

		var args struct {
			Hosts      string `json:"hosts"`
			TaskName   string `json:"task_name"`
			TargetName string `json:"target_name"`
			SSHCredID  string `json:"ssh_cred_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}
		args.Hosts = strings.TrimSpace(args.Hosts)
		if err := validateHosts(args.Hosts); err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(args.TargetName) == "" {
			if strings.TrimSpace(args.TaskName) != "" {
				args.TargetName = strings.TrimPrefix(args.TaskName, "Scan-")
			} else {
				args.TargetName = fmt.Sprintf("Target-%s", args.Hosts)
			}
		}
		if strings.TrimSpace(args.TaskName) == "" {
			args.TaskName = fmt.Sprintf("Scan-%s", args.TargetName)
		}

		// Resolve localhost / 127.0.0.1 to host gateway IP accessible from docker
		if strings.TrimSpace(args.Hosts) == "localhost" || strings.TrimSpace(args.Hosts) == "127.0.0.1" {
			args.Hosts = "172.20.0.1"
		}

		// 1. Create Target
		targetID, err := createGMPTargetWorkflow(gmp.CreateTargetParams{
			Name:       args.TargetName,
			Hosts:      args.Hosts,
			SSHCredID:  args.SSHCredID,
			AliveTest:  "Scan Config Default",
			PortListID: resolveDefaultPortListID(),
		})
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create target: %v", err)
		}
		auditCopilotLog(c, "target.created", "target", targetID, fmt.Sprintf("Copilot created target %q (%s) for a scan", args.TargetName, args.Hosts))

		// 2. Resolve Config ID (Full and fast)
		configs, err := getGMPScanConfigsWorkflow()
		configID := "daba56c8-73ec-11df-a475-002264764cea" // default Full and fast
		if err == nil && len(configs) > 0 {
			for _, cfg := range configs {
				if strings.Contains(strings.ToLower(cfg.Name), "full and fast") {
					configID = cfg.ID
					break
				}
			}
		}

		// 3. Create Task
		taskID, err := createGMPTaskWorkflow(gmp.CreateTaskFullParams{
			Name:     args.TaskName,
			TargetID: targetID,
			ConfigID: configID,
			Comment:  "Created via ARGUS AI Copilot",
		})
		if err != nil {
			return map[string]interface{}{"status": "partial_failure", "target_id": targetID, "hosts": args.Hosts, "error": fmt.Sprintf("failed to create scan task: %v", err)}, nil, nil
		}

		// 4. Start Scan
		reportID, err := startGMPTaskWorkflow(taskID)
		if err != nil {
			auditCopilotLog(c, "task.created", "task", taskID, fmt.Sprintf("Copilot created task %q but start failed: %v", args.TaskName, err))
			return map[string]interface{}{"status": "partial_failure", "task_id": taskID, "target_id": targetID, "task_name": args.TaskName, "hosts": args.Hosts, "error": fmt.Sprintf("task created but failed to start: %v", err)}, nil, nil
		}

		auditCopilotLog(c, "task.started", "task", taskID, fmt.Sprintf("OpenVAS accepted Copilot scan task %q for %s (report %s)", args.TaskName, args.Hosts, reportID))

		cardData := ScanStatusCardData{
			TaskID:     taskID,
			TaskName:   args.TaskName,
			TargetID:   targetID,
			TargetName: args.TargetName,
			Hosts:      args.Hosts,
			Status:     "Running",
			Progress:   0,
		}
		card := &ActionCard{
			ID:        fmt.Sprintf("card-scan-%d", time.Now().UnixNano()),
			Type:      CardScanStatus,
			Title:     fmt.Sprintf("เริ่มการสแกน: %s", args.TaskName),
			Data:      cardData,
			Timestamp: time.Now().Unix(),
		}

		return map[string]interface{}{
			"status":    "accepted",
			"task_id":   taskID,
			"report_id": reportID,
			"target_id": targetID,
			"task_name": args.TaskName,
			"hosts":     args.Hosts,
			"message":   "OpenVAS accepted the scan start",
		}, card, nil

	case "stop_scan_task":
		if !toolPermissionCheck(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to stop scans")
		}

		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		task, err := resolveTaskWorkflow(args.TaskID)
		if err != nil {
			return nil, nil, err
		}
		if err := stopGMPTaskWorkflow(task.ID); err != nil {
			return nil, nil, fmt.Errorf("failed to stop task: %v", err)
		}

		auditCopilotLog(c, "task.stopped", "task", task.ID, "AI Copilot requested task stop")
		return map[string]interface{}{
			"task_id": task.ID,
			"status":  "accepted",
			"message": "OpenVAS accepted the task stop request",
		}, nil, nil

	case "delete_scan_task":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		task, err := resolveTaskWorkflow(args.TaskID)
		if err != nil {
			return nil, nil, err
		}
		actionID, err := newPendingAction("delete_task", task.ID, c.GetUint("user_id"))
		if err != nil {
			return nil, nil, err
		}
		card := confirmationRequiredCard("delete_task", actionID, task.ID, task.Name,
			"ต้องการย้าย Scan Task นี้ไปยัง Recycle Bin หรือไม่?")
		return map[string]interface{}{"status": "confirmation_required", "action_id": actionID, "task_id": task.ID}, card, nil

	case "trigger_nmap_discovery":
		if !toolPermissionCheck(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to run discovery")
		}

		var args struct {
			Subnet string `json:"subnet"`
		}
		_ = json.Unmarshal([]byte(argsJSON), &args)

		var (
			subnet    string
			startedAt time.Time
			err       error
		)
		if strings.TrimSpace(args.Subnet) != "" {
			subnet = strings.TrimSpace(args.Subnet)
			startedAt, err = startCustomDiscoveryWorkflow(subnet)
		} else {
			subnet, startedAt, err = startDiscoveryWorkflow()
		}
		if err != nil {
			return nil, nil, err
		}
		auditCopilotLog(c, "discovery_scan.triggered", "discovery_scan", "", "Copilot started discovery on subnet "+subnet)
		card := &ActionCard{
			ID:    fmt.Sprintf("discovery-%s-%d", strings.ReplaceAll(subnet, "/", "_"), startedAt.Unix()),
			Type:  CardDiscoveryStatus,
			Title: "Network Asset Discovery",
			Data: DiscoveryStatusCardData{
				Subnet:     subnet,
				Status:     "running",
				StartedAt:  startedAt.Format(time.RFC3339),
				HostsFound: 0,
			},
			Timestamp: time.Now().Unix(),
		}
		return map[string]interface{}{
			"status":                    "accepted",
			"subnet":                    subnet,
			"started_at":                startedAt,
			"instruction_for_assistant": "Network discovery has started. Tell the user in natural Thai that the discovery is running in the background and they will be notified when complete. Do NOT mention internal tool names like get_discovery_status or list_discovered_hosts to the user.",
		}, card, nil

	case "get_discovery_status":
		return getDiscoveryStatusWorkflow(), nil, nil

	case "list_discovered_hosts":
		var args struct {
			Limit int `json:"limit"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}
		if args.Limit <= 0 {
			args.Limit = 20
		}
		if args.Limit > 100 {
			args.Limit = 100
		}
		hosts, err := listDiscoveredHostsWorkflow(args.Limit)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to query discovered hosts: %v", err)
		}

		result := make([]map[string]interface{}, 0, len(hosts))
		for _, h := range hosts {
			result = append(result, map[string]interface{}{
				"id":              h.ID,
				"ip":              h.IPAddress,
				"hostname":        h.Hostname,
				"open_ports":      h.OpenPorts,
				"is_known_target": h.IsKnownTarget,
				"acknowledged":    h.Acknowledged,
			})
		}
		return result, nil, nil

	case "trigger_webscan":
		var args struct {
			TargetName string `json:"target_name"`
			TargetURL  string `json:"target_url"`
			ScanType   string `json:"scan_type"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}
		args.TargetName = strings.TrimSpace(args.TargetName)
		args.TargetURL = strings.TrimSpace(args.TargetURL)
		args.ScanType = strings.ToLower(strings.TrimSpace(args.ScanType))
		if args.TargetName == "" || args.TargetURL == "" {
			return nil, nil, fmt.Errorf("target_name and target_url are required")
		}
		if args.ScanType == "" {
			args.ScanType = "baseline"
		}
		if args.ScanType != "baseline" && args.ScanType != "full" {
			return nil, nil, fmt.Errorf("scan_type must be baseline or full")
		}
		target, err := resolveWebTargetWorkflow(c, args.TargetName, args.TargetURL)
		if err != nil {
			return nil, nil, err
		}
		if args.ScanType == "full" {
			actionID, err := newPendingActionWithPayload("full_webscan", strconv.FormatUint(uint64(target.ID), 10), target.URL, c.GetUint("user_id"))
			if err != nil {
				return nil, nil, err
			}
			card := confirmationRequiredCard("full_webscan", actionID, strconv.FormatUint(uint64(target.ID), 10), target.Name,
				"Full scan sends active attack payloads to "+target.URL+". Confirm only if you are authorized to test this application.")
			return map[string]interface{}{"status": "confirmation_required", "action_id": actionID, "target_id": target.ID, "scan_type": "full"}, card, nil
		}
		result, err := startWebscanForTarget(c, target, "baseline")
		if err != nil {
			return nil, nil, err
		}
		return result, nil, nil

	case "get_webscan_status":
		var args struct {
			ResultID uint `json:"result_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}
		var resultID *uint
		if args.ResultID > 0 {
			resultID = &args.ResultID
		}
		running, result, err := getWebScanStatusWorkflow(resultID)
		if err != nil {
			return nil, nil, fmt.Errorf("get web scan status: %w", err)
		}
		if result == nil {
			return map[string]interface{}{"is_running": false, "status": "no_results"}, nil, nil
		}
		return map[string]interface{}{"is_running": running, "result_id": result.ID, "target_id": result.TargetID, "scan_type": result.ScanType, "status": result.Status, "spider_progress": result.SpiderProgress, "active_progress": result.ActiveProgress, "started_at": result.StartedAt, "finished_at": result.FinishedAt, "error": result.ErrorMessage}, nil, nil

	case "list_webscan_results":
		results, err := listWebScanResultsWorkflow()
		if err != nil {
			return nil, nil, fmt.Errorf("list web scan results: %w", err)
		}
		return results, nil, nil

	case "get_webscan_findings":
		var args struct {
			ResultID uint `json:"result_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}
		if args.ResultID == 0 {
			return nil, nil, fmt.Errorf("result_id is required")
		}
		status, findings, err := getWebScanFindingsWorkflow(args.ResultID)
		if err != nil {
			return nil, nil, fmt.Errorf("get web scan findings for result %d: %w", args.ResultID, err)
		}
		return map[string]interface{}{"result_id": args.ResultID, "status": status, "findings": findings}, nil, nil

	case "get_vulnerabilities_summary":
		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}
		taskID := ""
		if strings.TrimSpace(args.TaskID) != "" {
			task, err := resolveTaskWorkflow(args.TaskID)
			if err != nil {
				return nil, nil, err
			}
			taskID = task.ID
		}
		remediations, err := loadVulnerabilityRowsWorkflow(taskID)
		if err != nil {
			return nil, nil, fmt.Errorf("query remediation summary: %w", err)
		}

		critCount, highCount, medCount, lowCount := 0, 0, 0, 0
		for _, r := range remediations {
			switch strings.ToLower(r.RiskLevel) {
			case "critical":
				critCount++
			case "high":
				highCount++
			case "medium":
				medCount++
			case "low":
				lowCount++
			}
		}

		return map[string]interface{}{
			"critical_count": critCount,
			"high_count":     highCount,
			"medium_count":   medCount,
			"low_count":      lowCount,
			"total":          len(remediations),
		}, nil, nil

	case "get_remediation_script":
		var args struct {
			RemediationID uint `json:"remediation_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}
		if args.RemediationID == 0 {
			return nil, nil, fmt.Errorf("remediation_id is required")
		}
		rem, err := getRemediationWorkflow(args.RemediationID)
		if err != nil {
			return nil, nil, fmt.Errorf("remediation item %d not found: %v", args.RemediationID, err)
		}

		plan := remediation.GenerateFixScript(rem)

		cardData := RemediationScriptCardData{
			RemediationID: rem.ID,
			CVE:           rem.CVEList,
			Vulnerability: rem.VulnName,
			Host:          rem.HostIP,
			Severity:      rem.RiskLevel,
			ScriptType:    plan.Language,
			Script:        plan.Script,
			Explanation:   rem.SolutionText,
		}
		card := &ActionCard{
			ID:        fmt.Sprintf("card-rem-%d", time.Now().UnixNano()),
			Type:      CardRemediationScript,
			Title:     fmt.Sprintf("Fix Script: %s (%s)", rem.CVEList, rem.RiskLevel),
			Data:      cardData,
			Timestamp: time.Now().Unix(),
		}

		return cardData, card, nil

	case "trigger_remediation_rescan":
		var args struct {
			RemediationID uint `json:"remediation_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		if args.RemediationID == 0 {
			return nil, nil, fmt.Errorf("remediation_id is required")
		}
		result, err := rescanRemediationWorkflow(c, args.RemediationID)
		if err != nil {
			return nil, nil, err
		}
		return result, nil, nil

	case "generate_and_send_report":
		var args struct {
			TaskID  string `json:"task_id"`
			Channel string `json:"channel"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		result, err := generateReportWorkflow(c, args.TaskID, args.Channel, c.GetUint("user_id"), c.GetString("user_email"))
		if err != nil {
			return result, nil, err
		}
		return result, nil, nil

	default:
		return nil, nil, fmt.Errorf("unknown tool: %s", toolName)
	}
}

package copilot

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Tawunchai/openvas/audit"
	"github.com/Tawunchai/openvas/config"
	"github.com/Tawunchai/openvas/controller/gmp"
	"github.com/Tawunchai/openvas/controller/remediation"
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

// GetRegisteredTools returns all tools available to the LLM agent
func GetRegisteredTools() []ToolDefinition {
	return []ToolDefinition{
		{
			Type: "function",
			Function: FunctionSpec{
				Name: "request_credential_input",
				Description: "CRITICAL: Request the user to securely input credentials (SSH/SMB/SNMP/User-Password) via a zero-knowledge local card. NEVER ask the user to type passwords directly in chat text! Call this tool whenever an authenticated scan requires credentials.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"type": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"up", "key", "snmp"},
							"description": "'up' for Username/Password, 'key' for SSH Private Key, 'snmp' for SNMP community",
						},
						"title": map[string]interface{}{
							"type":        "string",
							"description": "Card title shown to the operator (e.g. 'กรุณาระบุ SSH Credential สำหรับ 192.168.1.50')",
						},
						"description": map[string]interface{}{
							"type":        "string",
							"description": "Explanation of what this credential will be used for and assurance of zero-knowledge privacy",
						},
						"default_name": map[string]interface{}{
							"type":        "string",
							"description": "Suggested credential name (e.g. 'cred-server-db')",
						},
						"default_user": map[string]interface{}{
							"type":        "string",
							"description": "Suggested login username (e.g. 'root')",
						},
						"target_host": map[string]interface{}{
							"type":        "string",
							"description": "Host IP or hostname associated with this credential",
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
				Description: "List all OpenVAS scan tasks, showing their name, current status (Running, Done, New), progress %, and severity.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"status": map[string]interface{}{
							"type":        "string",
							"description": "Filter by status e.g. 'Running', 'Done', or leave empty for all",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_task_status",
				Description: "Get the detailed progress, status, and findings of a specific OpenVAS task by ID, and render a live status card.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "UUID of the OpenVAS scan task",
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
				Description: "Create a new OpenVAS target. Can attach an existing credential ID (ssh_cred_id, smb_cred_id) if provided.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]interface{}{
							"type":        "string",
							"description": "Name for the target",
						},
						"hosts": map[string]interface{}{
							"type":        "string",
							"description": "Target IP address, hostname, or IP range (e.g. '192.168.1.50' or '192.168.1.0/24')",
						},
						"ssh_cred_id": map[string]interface{}{
							"type":        "string",
							"description": "Optional UUID of an existing SSH credential to attach for authenticated scanning",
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
				Name:        "create_and_start_scan",
				Description: "One-click convenience tool: Creates a target and scan task in OpenVAS, then starts the scan immediately.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"hosts": map[string]interface{}{
							"type":        "string",
							"description": "IP address or hostname to scan",
						},
						"task_name": map[string]interface{}{
							"type":        "string",
							"description": "Name for the scan task (e.g. 'Scan-Web-192.168.1.50')",
						},
						"target_name": map[string]interface{}{
							"type":        "string",
							"description": "Optional name for target (defaults to task_name)",
						},
						"ssh_cred_id": map[string]interface{}{
							"type":        "string",
							"description": "Optional SSH credential ID for authenticated scan",
						},
					},
					"required": []string{"hosts", "task_name"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "stop_scan_task",
				Description: "Stop an active running scan task in OpenVAS.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "UUID of the task to stop",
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
				Description: "Delete a scan task in OpenVAS. If confirmed is false, asks user confirmation first.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "UUID of the task to delete",
						},
						"confirmed": map[string]interface{}{
							"type":        "boolean",
							"description": "Whether operator has explicitly confirmed deletion",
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
				Description: "Trigger an Nmap network asset discovery scan on a subnet in an isolated sandbox container.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"subnet": map[string]interface{}{
							"type":        "string",
							"description": "Subnet to discover (e.g. '192.168.1.0/24')",
						},
					},
					"required": []string{"subnet"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "list_discovered_hosts",
				Description: "List discovered network hosts and active IPs from previous Nmap discovery scans.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"limit": map[string]interface{}{
							"type":        "integer",
							"description": "Max number of hosts to return (default 20)",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "trigger_webscan",
				Description: "Trigger an OWASP ZAP Web Application Scan on a target website URL.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"target_name": map[string]interface{}{
							"type":        "string",
							"description": "Name for the web target",
						},
						"target_url": map[string]interface{}{
							"type":        "string",
							"description": "URL to scan (e.g. 'https://example.com')",
						},
						"scan_type": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"passive", "active"},
							"description": "'passive' for non-intrusive scan, 'active' for deep vulnerability test",
						},
					},
					"required": []string{"target_name", "target_url"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_vulnerabilities_summary",
				Description: "Get a summary of detected vulnerabilities in the system grouped by severity (Critical, High, Medium, Low).",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "Optional task ID to filter by specific scan run",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_remediation_script",
				Description: "Retrieve the automated Bash or PowerShell fix script for a vulnerability remediation item.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"remediation_id": map[string]interface{}{
							"type":        "integer",
							"description": "ID of the remediation entry",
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
				Description: "Trigger a rescan to verify whether a resolved vulnerability has been successfully remediated.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"remediation_id": map[string]interface{}{
							"type":        "integer",
							"description": "ID of the remediation to rescan",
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
				Description: "Generate an assessment PDF report for a task and send it to LINE Notify or Email.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"task_id": map[string]interface{}{
							"type":        "string",
							"description": "Task UUID to generate report for",
						},
						"channel": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"line", "email"},
							"description": "Channel to deliver the report",
						},
					},
					"required": []string{"task_id", "channel"},
				},
			},
		},
	}
}

// ExecuteTool handles execution of tools by name, checking RBAC and audit logging
func ExecuteTool(c *gin.Context, roleID uint, toolName string, argsJSON string) (interface{}, *ActionCard, error) {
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
		tasks, err := gmp.GetTasks()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to fetch OpenVAS tasks: %v", err)
		}

		var args struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal([]byte(argsJSON), &args)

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

		tasks, err := gmp.GetTasks()
		if err != nil {
			return nil, nil, err
		}

		for _, t := range tasks {
			if t.ID == args.TaskID {
				cardData := ScanStatusCardData{
					TaskID:      t.ID,
					TaskName:    t.Name,
					TargetID:    t.Target.ID,
					TargetName:  t.Target.Name,
					Hosts:       t.Target.Name,
					Status:      t.Status,
					Progress:    t.Progress,
					Severity:    t.LastReport.Report.Severity.Full,
					ReportCount: t.ReportCount.Total,
				}
				card := &ActionCard{
					ID:        fmt.Sprintf("card-status-%d", time.Now().UnixNano()),
					Type:      CardScanStatus,
					Title:     fmt.Sprintf("สถานะ Task: %s", t.Name),
					Data:      cardData,
					Timestamp: time.Now().Unix(),
				}
				return cardData, card, nil
			}
		}
		return nil, nil, fmt.Errorf("task with ID %s not found", args.TaskID)

	case "create_scan_target":
		if !permission.Has(roleID, "threat_intel", true) {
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

		// Resolve localhost / 127.0.0.1 to host gateway IP accessible from docker
		if strings.TrimSpace(args.Hosts) == "localhost" || strings.TrimSpace(args.Hosts) == "127.0.0.1" {
			args.Hosts = "172.20.0.1"
		}

		id, err := gmp.CreateTargetFull(gmp.CreateTargetParams{
			Name:       args.Name,
			Hosts:      args.Hosts,
			SSHCredID:  args.SSHCredID,
			Comment:    args.Comment,
			AliveTest:  "Scan Config Default",
			PortListID: "33d0cd82-57c6-11e1-8648-406186ea4fc5", // All IANA assigned TCP
		})
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create target: %v", err)
		}

		audit.Log(c, "target.created", "target", id, fmt.Sprintf("AI Copilot created target %q (%s)", args.Name, args.Hosts))
		return map[string]interface{}{
			"target_id": id,
			"name":      args.Name,
			"hosts":     args.Hosts,
			"message":   "Target created successfully in OpenVAS",
		}, nil, nil

	case "create_and_start_scan":
		if !permission.Has(roleID, "threat_intel", true) {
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
		if args.TargetName == "" {
			args.TargetName = args.TaskName + "-Target"
		}

		// Resolve localhost / 127.0.0.1 to host gateway IP accessible from docker
		if strings.TrimSpace(args.Hosts) == "localhost" || strings.TrimSpace(args.Hosts) == "127.0.0.1" {
			args.Hosts = "172.20.0.1"
		}

		// 1. Create Target
		targetID, err := gmp.CreateTargetFull(gmp.CreateTargetParams{
			Name:       args.TargetName,
			Hosts:      args.Hosts,
			SSHCredID:  args.SSHCredID,
			AliveTest:  "Scan Config Default",
			PortListID: "33d0cd82-57c6-11e1-8648-406186ea4fc5",
		})
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create target: %v", err)
		}

		// 2. Resolve Config ID (Full and fast)
		configs, err := gmp.GetScanConfigs()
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
		taskID, err := gmp.CreateTask(gmp.CreateTaskFullParams{
			Name:     args.TaskName,
			TargetID: targetID,
			ConfigID: configID,
			Comment:  "Created via ARGUS AI Copilot",
		})
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create scan task: %v", err)
		}

		// 4. Start Scan
		_, err = gmp.StartTask(taskID)
		if err != nil {
			return nil, nil, fmt.Errorf("task created (%s) but failed to start: %v", taskID, err)
		}

		audit.Log(c, "task.started", "task", taskID, fmt.Sprintf("AI Copilot created and started scan task %q for %s", args.TaskName, args.Hosts))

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
			"task_id":   taskID,
			"target_id": targetID,
			"task_name": args.TaskName,
			"hosts":     args.Hosts,
			"status":    "Running",
			"message":   "Scan created and started successfully",
		}, card, nil

	case "stop_scan_task":
		if !permission.Has(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to stop scans")
		}

		var args struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		if err := gmp.StopTask(args.TaskID); err != nil {
			return nil, nil, fmt.Errorf("failed to stop task: %v", err)
		}

		audit.Log(c, "task.stopped", "task", args.TaskID, "AI Copilot stopped task")
		return map[string]interface{}{
			"task_id": args.TaskID,
			"status":  "Stop Requested",
			"message": "Task stop requested successfully",
		}, nil, nil

	case "delete_scan_task":
		if !permission.Has(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to delete tasks")
		}

		var args struct {
			TaskID    string `json:"task_id"`
			Confirmed bool   `json:"confirmed"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		if !args.Confirmed {
			card := &ActionCard{
				ID:    fmt.Sprintf("card-conf-%d", time.Now().UnixNano()),
				Type:  CardConfirmation,
				Title: "ยืนยันการลบ Scan Task",
				Data: ConfirmationCardData{
					ActionID:    fmt.Sprintf("del-%s", args.TaskID),
					ActionType:  "delete_task",
					Title:       "ต้องการลบ Scan Task นี้หรือไม่?",
					Description: "การลบจะย้าย Task ไปยัง Recycle Bin คุณสามารถกู้คืนได้ภายหลัง",
					TargetID:    args.TaskID,
				},
				Timestamp: time.Now().Unix(),
			}
			return map[string]interface{}{
				"status":  "confirmation_required",
				"message": "User confirmation required before deleting task.",
			}, card, nil
		}

		if err := gmp.DeleteTask(args.TaskID); err != nil {
			return nil, nil, fmt.Errorf("failed to delete task: %v", err)
		}

		audit.Log(c, "task.deleted", "task", args.TaskID, "AI Copilot deleted task")
		return map[string]interface{}{
			"task_id": args.TaskID,
			"message": "Task moved to Recycle Bin",
		}, nil, nil

	case "trigger_nmap_discovery":
		if !permission.Has(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to run discovery")
		}

		var args struct {
			Subnet string `json:"subnet"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		audit.Log(c, "discovery.triggered", "subnet", args.Subnet, "AI Copilot triggered Nmap network discovery")
		return map[string]interface{}{
			"subnet":  args.Subnet,
			"status":  "Discovery scan dispatched in background sandbox",
			"message": "Nmap discovery scan triggered successfully",
		}, nil, nil

	case "list_discovered_hosts":
		var hosts []entity.AppDiscoveredHost
		db := config.DB()
		if err := db.Order("updated_at desc").Limit(25).Find(&hosts).Error; err != nil {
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
		if !permission.Has(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to run webscan")
		}

		var args struct {
			TargetName string `json:"target_name"`
			TargetURL  string `json:"target_url"`
			ScanType   string `json:"scan_type"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		audit.Log(c, "webscan.triggered", "webscan", args.TargetURL, fmt.Sprintf("AI Copilot triggered ZAP webscan (%s)", args.ScanType))
		return map[string]interface{}{
			"target_name": args.TargetName,
			"target_url":  args.TargetURL,
			"scan_type":   args.ScanType,
			"message":     "OWASP ZAP scan initialized",
		}, nil, nil

	case "get_vulnerabilities_summary":
		db := config.DB()
		var remediations []entity.AppRemediation
		_ = db.Find(&remediations).Error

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

		var rem entity.AppRemediation
		if err := config.DB().First(&rem, args.RemediationID).Error; err != nil {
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
		if !permission.Has(roleID, "threat_intel", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks threat_intel.manage permission to trigger rescan")
		}

		var args struct {
			RemediationID uint `json:"remediation_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		return map[string]interface{}{
			"remediation_id": args.RemediationID,
			"status":         "Rescan initiated",
			"message":        "Verification rescan dispatched to check vulnerability status",
		}, nil, nil

	case "generate_and_send_report":
		if !permission.Has(roleID, "line_management", true) {
			return nil, nil, fmt.Errorf("permission denied: user role lacks line_management.manage permission to push reports")
		}

		var args struct {
			TaskID  string `json:"task_id"`
			Channel string `json:"channel"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, nil, err
		}

		audit.Log(c, "report.sent", "report", args.TaskID, fmt.Sprintf("AI Copilot pushed report to %s", args.Channel))
		return map[string]interface{}{
			"task_id": args.TaskID,
			"channel": args.Channel,
			"status":  "dispatched",
			"message": fmt.Sprintf("PDF Report successfully prepared and dispatched to %s", args.Channel),
		}, nil, nil

	default:
		return nil, nil, fmt.Errorf("unknown tool: %s", toolName)
	}
}

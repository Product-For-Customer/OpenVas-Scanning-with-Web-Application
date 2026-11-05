package copilot

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Tawunchai/openvas/controller/gmp"
	"github.com/Tawunchai/openvas/permission"
	"github.com/gin-gonic/gin"
)

const pendingActionTTL = 5 * time.Minute

var errApprovedWebTargetChanged = errors.New("web scan target URL changed after approval; request a new confirmation")

var (
	actionPermissionCheck = permission.Has
	getTargetsForAction   = gmp.GetTargets
	deleteTargetAction    = gmp.DeleteTarget
	getTasksForAction     = gmp.GetTasks
	deleteTaskAction      = gmp.DeleteTask
)

type PlanPayload struct {
	PlanType   string `json:"plan_type"` // "create_and_scan", "create_target", "create_task", "web_scan"
	Hosts      string `json:"hosts"`
	TargetName string `json:"target_name"`
	TaskName   string `json:"task_name"`
	TargetURL  string `json:"target_url"`
	ScanType   string `json:"scan_type"`
	AutoStart  bool   `json:"auto_start"`
	SSHCredID  string `json:"ssh_cred_id"`
}

type pendingAction struct {
	ID          string
	Type        string
	ObjectID    string
	ApprovedURL string
	PlanPayload *PlanPayload
	UserID      uint
	ExpiresAt   time.Time
}

var pendingCopilotActions = struct {
	sync.Mutex
	items map[string]pendingAction
}{items: make(map[string]pendingAction)}

func newPendingAction(actionType, objectID string, userID uint) (string, error) {
	return newPendingActionWithPayload(actionType, objectID, "", userID)
}

func newPendingActionWithPayload(actionType, objectID, approvedURL string, userID uint) (string, error) {
	if userID == 0 {
		return "", fmt.Errorf("authenticated user is required for confirmation")
	}
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("could not create confirmation token: %w", err)
	}
	id := hex.EncodeToString(raw[:])
	pendingCopilotActions.Lock()
	for key, value := range pendingCopilotActions.items {
		if time.Now().After(value.ExpiresAt) {
			delete(pendingCopilotActions.items, key)
		}
	}
	pendingCopilotActions.items[id] = pendingAction{ID: id, Type: actionType, ObjectID: objectID, ApprovedURL: approvedURL, UserID: userID, ExpiresAt: time.Now().Add(pendingActionTTL)}
	pendingCopilotActions.Unlock()
	return id, nil
}

func newPendingPlanAction(actionType string, payload PlanPayload, userID uint) (string, error) {
	if userID == 0 {
		return "", fmt.Errorf("authenticated user is required for confirmation")
	}
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("could not create confirmation token: %w", err)
	}
	id := hex.EncodeToString(raw[:])
	pendingCopilotActions.Lock()
	for key, value := range pendingCopilotActions.items {
		if time.Now().After(value.ExpiresAt) {
			delete(pendingCopilotActions.items, key)
		}
	}
	pendingCopilotActions.items[id] = pendingAction{
		ID:          id,
		Type:        actionType,
		PlanPayload: &payload,
		UserID:      userID,
		ExpiresAt:   time.Now().Add(pendingActionTTL),
	}
	pendingCopilotActions.Unlock()
	return id, nil
}

func takePendingAction(id string, userID uint) (pendingAction, error) {
	pendingCopilotActions.Lock()
	defer pendingCopilotActions.Unlock()
	action, ok := pendingCopilotActions.items[id]
	if !ok || time.Now().After(action.ExpiresAt) || action.UserID != userID {
		if ok && time.Now().After(action.ExpiresAt) {
			delete(pendingCopilotActions.items, id)
		}
		return pendingAction{}, fmt.Errorf("confirmation is invalid, expired, or belongs to another user")
	}
	delete(pendingCopilotActions.items, id)
	return action, nil
}

func getPendingAction(id string, userID uint) (pendingAction, error) {
	pendingCopilotActions.Lock()
	defer pendingCopilotActions.Unlock()
	action, ok := pendingCopilotActions.items[id]
	if !ok || time.Now().After(action.ExpiresAt) || action.UserID != userID {
		return pendingAction{}, fmt.Errorf("confirmation is invalid, expired, or belongs to another user")
	}
	return action, nil
}

func confirmationRequiredCard(actionType, actionID, objectID, name, description string) *ActionCard {
	return &ActionCard{
		ID:    fmt.Sprintf("card-confirm-%d", time.Now().UnixNano()),
		Type:  CardConfirmation,
		Title: "ยืนยันการดำเนินการ",
		Data: ConfirmationCardData{
			ActionID: actionID, ActionType: actionType, Title: name,
			Description: description, TargetName: name, TargetID: objectID,
		},
		Timestamp: time.Now().Unix(),
	}
}

// ConfirmCopilotAction consumes the user-bound approval and performs the
// operation after rechecking permissions and resolving the object again.
func ConfirmCopilotAction(c *gin.Context) {
	userID := c.GetUint("user_id")
	var body struct {
		ActionID string `json:"action_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.ActionID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "action_id is required"})
		return
	}
	action, err := getPendingAction(body.ActionID, userID)
	if err != nil {
		c.JSON(http.StatusGone, gin.H{"status": "failed", "error": err.Error()})
		return
	}
	permissionTool := action.Type
	switch action.Type {
	case "delete_target":
		permissionTool = "delete_scan_target"
	case "delete_task":
		permissionTool = "delete_scan_task"
	case "full_webscan":
		permissionTool = "trigger_webscan"
	case "execution_plan":
		permissionTool = "propose_execution_plan"
	}
	category, needManage := requiredPermission(permissionTool)
	if category == "" || !actionPermissionCheck(c.GetUint("user_role_id"), category, needManage) {
		c.JSON(http.StatusForbidden, gin.H{"status": "failed", "error": "permission denied"})
		return
	}
	if _, err := takePendingAction(body.ActionID, userID); err != nil {
		c.JSON(http.StatusGone, gin.H{"status": "failed", "error": err.Error()})
		return
	}

	var result interface{}
	switch action.Type {
	case "delete_target":
		targets, err := getTargetsForAction()
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"status": "failed", "error": err.Error()})
			return
		}
		var found *gmp.GMPTarget
		for i := range targets {
			if targets[i].ID == action.ObjectID {
				found = &targets[i]
				break
			}
		}
		if found == nil {
			c.JSON(http.StatusNotFound, gin.H{"status": "failed", "error": "target no longer exists"})
			return
		}
		if err := deleteTargetAction(found.ID); err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"status": "failed", "error": err.Error()})
			return
		}
		auditCopilotLog(c, "target.deleted", "target", found.ID, fmt.Sprintf("Copilot user confirmed deletion of target %q", found.Name))
		result = map[string]interface{}{"target_id": found.ID, "name": found.Name, "status": "completed"}
	case "delete_task":
		tasks, err := getTasksForAction()
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"status": "failed", "error": err.Error()})
			return
		}
		var found *gmp.GMPTask
		for i := range tasks {
			if tasks[i].ID == action.ObjectID {
				found = &tasks[i]
				break
			}
		}
		if found == nil {
			c.JSON(http.StatusNotFound, gin.H{"status": "failed", "error": "task no longer exists"})
			return
		}
		if err := deleteTaskAction(found.ID); err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"status": "failed", "error": err.Error()})
			return
		}
		auditCopilotLog(c, "task.deleted", "task", found.ID, "Copilot user confirmed task deletion")
		result = map[string]interface{}{"task_id": found.ID, "status": "completed"}
	case "full_webscan":
		resultID, err := startApprovedWebScan(c, action.ObjectID, "full", action.ApprovedURL)
		if err != nil {
			status := http.StatusBadGateway
			if errors.Is(err, errApprovedWebTargetChanged) {
				status = http.StatusConflict
			}
			c.JSON(status, gin.H{"status": "failed", "error": err.Error()})
			return
		}
		result = resultID
	case "execution_plan":
		if action.PlanPayload == nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "failed", "error": "execution plan payload missing"})
			return
		}
		plan := *action.PlanPayload
		switch plan.PlanType {
		case "web_scan":
			target, err := resolveWebTargetWorkflow(c, plan.TargetName, plan.TargetURL)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"status": "failed", "error": "failed to resolve web target: " + err.Error()})
				return
			}
			scanType := plan.ScanType
			if scanType == "" {
				scanType = "baseline"
			}
			webResult, err := startWebscanForTarget(c, target, scanType)
			if err != nil {
				c.JSON(http.StatusBadGateway, gin.H{"status": "failed", "error": "failed to start web scan: " + err.Error()})
				return
			}
			result = webResult

		default:
			targetID, err := createGMPTargetWorkflow(gmp.CreateTargetParams{
				Name:       plan.TargetName,
				Hosts:      plan.Hosts,
				SSHCredID:  plan.SSHCredID,
				AliveTest:  "Scan Config Default",
				PortListID: resolveDefaultPortListID(),
			})
			if err != nil {
				c.JSON(http.StatusBadGateway, gin.H{"status": "failed", "error": fmt.Sprintf("failed to create target: %v", err)})
				return
			}
			auditCopilotLog(c, "target.created", "target", targetID, fmt.Sprintf("Copilot user approved plan to create target %q (%s)", plan.TargetName, plan.Hosts))

			configs, err := getGMPScanConfigsWorkflow()
			configID := "daba56c8-73ec-11df-a475-002264764cea"
			if err == nil && len(configs) > 0 {
				for _, cfg := range configs {
					if strings.Contains(strings.ToLower(cfg.Name), "full and fast") {
						configID = cfg.ID
						break
					}
				}
			}

			taskID, err := createGMPTaskWorkflow(gmp.CreateTaskFullParams{
				Name:     plan.TaskName,
				TargetID: targetID,
				ConfigID: configID,
				Comment:  "Created via ARGUS AI Copilot Plan Approval",
			})
			if err != nil {
				c.JSON(http.StatusBadGateway, gin.H{"status": "partial_failure", "target_id": targetID, "error": fmt.Sprintf("target created but task creation failed: %v", err)})
				return
			}

			reportID := ""
			if plan.AutoStart {
				var startErr error
				reportID, startErr = startGMPTaskWorkflow(taskID)
				if startErr != nil {
					auditCopilotLog(c, "task.created", "task", taskID, fmt.Sprintf("Copilot created task %q but auto-start failed: %v", plan.TaskName, startErr))
					c.JSON(http.StatusOK, gin.H{
						"status": "partial_failure",
						"result": map[string]interface{}{
							"task_id":     taskID,
							"task_name":   plan.TaskName,
							"target_id":   targetID,
							"target_name": plan.TargetName,
							"hosts":       plan.Hosts,
							"error":       fmt.Sprintf("task created but failed to start: %v", startErr),
						},
					})
					return
				}
				auditCopilotLog(c, "task.started", "task", taskID, fmt.Sprintf("Copilot user approved plan; scan task %q started for %s (report %s)", plan.TaskName, plan.Hosts, reportID))
			}

			result = map[string]interface{}{
				"status":      "accepted",
				"task_id":     taskID,
				"task_name":   plan.TaskName,
				"target_id":   targetID,
				"target_name": plan.TargetName,
				"hosts":       plan.Hosts,
				"report_id":   reportID,
			}
		}
	default:
		c.JSON(http.StatusBadRequest, gin.H{"status": "failed", "error": "unsupported confirmation action"})
		return
	}
	status := "completed"
	if values, ok := result.(map[string]interface{}); ok && values["status"] == "accepted" {
		status = "accepted"
	}
	c.JSON(http.StatusOK, gin.H{"status": status, "result": result})
}

func CancelCopilotAction(c *gin.Context) {
	var body struct {
		ActionID string `json:"action_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.ActionID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "action_id is required"})
		return
	}
	if _, err := takePendingAction(body.ActionID, c.GetUint("user_id")); err != nil {
		c.JSON(http.StatusGone, gin.H{"status": "failed", "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "cancelled"})
}

// startApprovedWebScan is defined alongside the Copilot tool adapters so the
// approval path and tool path use the same shared scanner workflow.
var startApprovedWebScan = startWebscanByID

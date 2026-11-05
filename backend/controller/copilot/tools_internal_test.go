package copilot

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Tawunchai/openvas/controller/discovery"
	"github.com/Tawunchai/openvas/controller/gmp"
	"github.com/Tawunchai/openvas/controller/remediation"
	"github.com/Tawunchai/openvas/controller/report"
	"github.com/Tawunchai/openvas/entity"
	"github.com/gin-gonic/gin"
)

func testContext(userID uint) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{}`))
	c.Set("user_id", userID)
	c.Set("user_role_id", uint(11))
	c.Set("user_email", "operator@example.test")
	return c, recorder
}

func resetToolHooks(t *testing.T) {
	t.Helper()
	oldPermission, oldAudit := toolPermissionCheck, auditCopilotLog
	oldDiscovery, oldCustomDiscovery, oldDiscoveryStatus := startDiscoveryWorkflow, startCustomDiscoveryWorkflow, getDiscoveryStatusWorkflow
	oldWebStatus := getWebScanStatusWorkflow
	oldResolveTarget, oldResolveTask := resolveTargetWorkflow, resolveTaskWorkflow
	oldResolveWeb, oldStartWeb, oldNotify := resolveWebTargetWorkflow, startWebScanWorkflow, notifyCopilotWebScan
	oldRescan, oldReport := rescanRemediationWorkflow, generateReportWorkflow
	oldGMPReads := [4]interface{}{getGMPTargetsWorkflow, getGMPTasksWorkflow, getGMPPortListsWorkflow, getGMPScanConfigsWorkflow}
	oldGMPOps := [5]interface{}{createGMPTargetWorkflow, modifyGMPTargetWorkflow, createGMPTaskWorkflow, startGMPTaskWorkflow, stopGMPTaskWorkflow}
	oldWebTarget := getCopilotWebTargetWorkflow
	oldReadWorkflows := [5]interface{}{listDiscoveredHostsWorkflow, listWebScanResultsWorkflow, getWebScanFindingsWorkflow, loadVulnerabilityRowsWorkflow, getRemediationWorkflow}
	oldActionPermission := actionPermissionCheck
	oldGetTargets, oldDeleteTarget := getTargetsForAction, deleteTargetAction
	oldGetTasks, oldDeleteTask, oldStartApproved := getTasksForAction, deleteTaskAction, startApprovedWebScan
	t.Cleanup(func() {
		toolPermissionCheck, auditCopilotLog = oldPermission, oldAudit
		startDiscoveryWorkflow, startCustomDiscoveryWorkflow, getDiscoveryStatusWorkflow = oldDiscovery, oldCustomDiscovery, oldDiscoveryStatus
		getWebScanStatusWorkflow = oldWebStatus
		resolveTargetWorkflow, resolveTaskWorkflow = oldResolveTarget, oldResolveTask
		resolveWebTargetWorkflow, startWebScanWorkflow, notifyCopilotWebScan = oldResolveWeb, oldStartWeb, oldNotify
		rescanRemediationWorkflow, generateReportWorkflow = oldRescan, oldReport
		getGMPTargetsWorkflow = oldGMPReads[0].(func() ([]gmp.GMPTarget, error))
		getGMPTasksWorkflow = oldGMPReads[1].(func() ([]gmp.GMPTask, error))
		getGMPPortListsWorkflow = oldGMPReads[2].(func() ([]gmp.GMPPortList, error))
		getGMPScanConfigsWorkflow = oldGMPReads[3].(func() ([]gmp.GMPConfig, error))
		createGMPTargetWorkflow = oldGMPOps[0].(func(gmp.CreateTargetParams) (string, error))
		modifyGMPTargetWorkflow = oldGMPOps[1].(func(string, gmp.CreateTargetParams) error)
		createGMPTaskWorkflow = oldGMPOps[2].(func(gmp.CreateTaskFullParams) (string, error))
		startGMPTaskWorkflow = oldGMPOps[3].(func(string) (string, error))
		stopGMPTaskWorkflow = oldGMPOps[4].(func(string) error)
		getCopilotWebTargetWorkflow = oldWebTarget
		listDiscoveredHostsWorkflow = oldReadWorkflows[0].(func(int) ([]entity.AppDiscoveredHost, error))
		listWebScanResultsWorkflow = oldReadWorkflows[1].(func() ([]entity.AppWebScanResult, error))
		getWebScanFindingsWorkflow = oldReadWorkflows[2].(func(uint) (string, []entity.AppWebScanFinding, error))
		loadVulnerabilityRowsWorkflow = oldReadWorkflows[3].(func(string) ([]entity.AppRemediation, error))
		getRemediationWorkflow = oldReadWorkflows[4].(func(uint) (entity.AppRemediation, error))
		actionPermissionCheck = oldActionPermission
		getTargetsForAction, deleteTargetAction = oldGetTargets, oldDeleteTarget
		getTasksForAction, deleteTaskAction, startApprovedWebScan = oldGetTasks, oldDeleteTask, oldStartApproved
	})
	toolPermissionCheck = func(uint, string, bool) bool { return true }
	actionPermissionCheck = func(uint, string, bool) bool { return true }
	auditCopilotLog = func(*gin.Context, string, string, string, string) {}
	notifyCopilotWebScan = func(entity.AppWebScanTarget, string) {}
}

func TestRegistryContractsHavePermissionsAndRequiredFields(t *testing.T) {
	seen := map[string]bool{}
	requiredFields := map[string][]string{
		"create_scan_target":         {"name", "hosts"},
		"update_scan_target":         {"target_id"},
		"delete_scan_target":         {"target_id"},
		"get_task_status":            {"task_id"},
		"create_scan_task":           {"target_id"},
		"start_scan_task":            {"task_id"},
		"delete_scan_task":           {"task_id"},
		"trigger_webscan":            {"target_name", "target_url"},
		"get_webscan_findings":       {"result_id"},
		"trigger_remediation_rescan": {"remediation_id"},
		"generate_and_send_report":   {"task_id", "channel"},
	}
	for _, tool := range GetRegisteredTools() {
		name := tool.Function.Name
		if name == "" || seen[name] {
			t.Fatalf("missing or duplicate tool name %q", name)
		}
		seen[name] = true
		if category, _ := requiredPermission(name); category == "" {
			t.Errorf("tool %s has no permission contract", name)
		}
		params := tool.Function.Parameters
		props, ok := params["properties"].(map[string]interface{})
		if !ok {
			t.Errorf("tool %s has no properties object", name)
			continue
		}
		if required, ok := params["required"].([]string); ok {
			for _, field := range required {
				if _, exists := props[field]; !exists {
					t.Errorf("tool %s requires undefined field %s", name, field)
				}
			}
		}
		if expected, ok := requiredFields[name]; ok {
			required, _ := params["required"].([]string)
			if strings.Join(required, ",") != strings.Join(expected, ",") {
				t.Errorf("tool %s required fields = %v, want %v", name, required, expected)
			}
		}
		if name == "delete_scan_target" || name == "delete_scan_task" {
			if _, exists := props["confirmed"]; exists {
				t.Errorf("%s must not accept model supplied confirmation", name)
			}
		}
	}
	for _, alias := range []string{"create_target", "update_target", "delete_target", "create_task"} {
		if seen[alias] || canUseTool(1, alias) {
			t.Errorf("legacy alias %s must not be registered or invokable", alias)
		}
	}
	for _, name := range []string{"get_discovery_status", "get_webscan_status", "list_webscan_results", "get_webscan_findings"} {
		if !seen[name] {
			t.Errorf("missing status tool %s", name)
		}
	}
}

func TestToolPermissionCheckedEvenWhenCalledDirectly(t *testing.T) {
	resetToolHooks(t)
	toolPermissionCheck = func(uint, string, bool) bool { return false }
	c, _ := testContext(7)
	if _, _, err := ExecuteTool(c, 11, "list_scan_tasks", `{}`); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("expected RBAC denial, got %v", err)
	}
	if _, _, err := ExecuteTool(c, 11, "create_target", `{"name":"x","hosts":"192.0.2.1"}`); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("unregistered alias should be denied, got %v", err)
	}
}

func TestRegistryFiltersAdvertisedToolsByViewAndManagePermission(t *testing.T) {
	resetToolHooks(t)
	toolPermissionCheck = func(_ uint, category string, manage bool) bool {
		return (category == "threat_intel" || category == "dashboard") && !manage
	}
	visible := map[string]bool{}
	for _, tool := range GetRegisteredToolsForRole(11) {
		visible[tool.Function.Name] = true
	}
	for _, name := range []string{"list_scan_tasks", "get_task_status", "list_scan_targets", "get_discovery_status", "get_webscan_status", "get_vulnerabilities_summary", "get_remediation_script"} {
		if !visible[name] {
			t.Errorf("view-only role should see %s", name)
		}
	}
	for _, name := range []string{"create_scan_target", "delete_scan_target", "start_scan_task", "trigger_nmap_discovery", "trigger_webscan", "trigger_remediation_rescan", "generate_and_send_report"} {
		if visible[name] {
			t.Errorf("view-only role must not see manage tool %s", name)
		}
	}
}

func TestOpenVASToolsUseMockedGMPWorkflows(t *testing.T) {
	resetToolHooks(t)
	c, _ := testContext(7)
	target := gmp.GMPTarget{ID: "target-1", Name: "staging", Hosts: "192.0.2.10", Comment: "old"}
	target.PortList.ID = "ports-1"
	target.PortList.Name = "IANA assigned TCP"
	getGMPTargetsWorkflow = func() ([]gmp.GMPTarget, error) { return []gmp.GMPTarget{target}, nil }
	task := gmp.GMPTask{ID: "task-1", Name: "scan-staging", Status: "Running", Progress: 25, Target: gmp.GMPRef{ID: target.ID, Name: target.Name}}
	getGMPTasksWorkflow = func() ([]gmp.GMPTask, error) { return []gmp.GMPTask{task}, nil }
	getGMPPortListsWorkflow = func() ([]gmp.GMPPortList, error) {
		return []gmp.GMPPortList{{ID: "ports-1", Name: "IANA assigned TCP"}}, nil
	}
	getGMPScanConfigsWorkflow = func() ([]gmp.GMPConfig, error) {
		return []gmp.GMPConfig{{ID: "config-1", Name: "Full and fast"}}, nil
	}
	if result, _, err := ExecuteTool(c, 11, "request_credential_input", `{"type":"up","title":"Credentials"}`); err != nil || result.(map[string]interface{})["status"] != "card_rendered" {
		t.Fatalf("credential tool = %#v err=%v", result, err)
	}
	if result, _, err := ExecuteTool(c, 11, "list_scan_tasks", `{"status":"Running"}`); err != nil || len(result.([]map[string]interface{})) != 1 {
		t.Fatalf("list tasks = %#v err=%v", result, err)
	}
	if result, card, err := ExecuteTool(c, 11, "get_task_status", `{"task_id":"scan-staging"}`); err != nil || card == nil || result.(ScanStatusCardData).Hosts != "192.0.2.10" {
		t.Fatalf("task status = %#v card=%#v err=%v", result, card, err)
	}
	if result, _, err := ExecuteTool(c, 11, "list_scan_targets", `{"search":"staging"}`); err != nil || len(result.([]map[string]interface{})) != 1 {
		t.Fatalf("list targets = %#v err=%v", result, err)
	}

	createdTarget := gmp.CreateTargetParams{}
	createGMPTargetWorkflow = func(params gmp.CreateTargetParams) (string, error) {
		createdTarget = params
		return "target-created", nil
	}
	if result, _, err := ExecuteTool(c, 11, "create_scan_target", `{"name":"new","hosts":"192.0.2.20"}`); err != nil || result.(map[string]interface{})["target_id"] != "target-created" || createdTarget.PortListID != "ports-1" {
		t.Fatalf("create target = %#v params=%#v err=%v", result, createdTarget, err)
	}

	modifiedID := ""
	modified := gmp.CreateTargetParams{}
	modifyGMPTargetWorkflow = func(id string, params gmp.CreateTargetParams) error {
		modifiedID, modified = id, params
		return nil
	}
	if result, _, err := ExecuteTool(c, 11, "update_scan_target", `{"target_id":"target-1","hosts":"192.0.2.11"}`); err != nil || result.(map[string]interface{})["status"] != "completed" || modifiedID != "target-1" || modified.Hosts != "192.0.2.11" {
		t.Fatalf("update target = %#v params=%#v id=%q err=%v", result, modified, modifiedID, err)
	}

	startGMPTaskWorkflow = func(id string) (string, error) { return "report-started", nil }
	if result, _, err := ExecuteTool(c, 11, "start_scan_task", `{"task_id":"task-1"}`); err != nil || result.(map[string]interface{})["report_id"] != "report-started" {
		t.Fatalf("start task = %#v err=%v", result, err)
	}
	createdTasks := 0
	createGMPTaskWorkflow = func(gmp.CreateTaskFullParams) (string, error) { createdTasks++; return "task-created", nil }
	if result, _, err := ExecuteTool(c, 11, "create_scan_task", `{"target_id":"target-1","task_name":"manual","auto_start":true}`); err != nil || result.(map[string]interface{})["status"] != "accepted" || result.(map[string]interface{})["report_id"] != "report-started" {
		t.Fatalf("create task = %#v err=%v", result, err)
	}
	if createdTasks != 1 {
		t.Fatalf("expected one GMP task create, got %d", createdTasks)
	}
	startGMPTaskWorkflow = func(string) (string, error) { return "", errors.New("GMP rejected start") }
	if result, _, err := ExecuteTool(c, 11, "create_scan_task", `{"target_id":"target-1","task_name":"failed-start","auto_start":true}`); err != nil || result.(map[string]interface{})["status"] != "partial_failure" || shouldEmitActionDone("create_scan_task", result) {
		t.Fatalf("auto-start failure should report partial failure without action_done: %#v err=%v", result, err)
	}
	startGMPTaskWorkflow = func(string) (string, error) { return "report-started", nil }

	if result, _, err := ExecuteTool(c, 11, "create_and_start_scan", `{"hosts":"192.0.2.30"}`); err != nil || result.(map[string]interface{})["status"] != "accepted" || result.(map[string]interface{})["report_id"] != "report-started" {
		t.Fatalf("create and start = %#v err=%v", result, err)
	}
	stopped := ""
	stopGMPTaskWorkflow = func(id string) error { stopped = id; return nil }
	if result, _, err := ExecuteTool(c, 11, "stop_scan_task", `{"task_id":"task-1"}`); err != nil || result.(map[string]interface{})["status"] != "accepted" || stopped != "task-1" {
		t.Fatalf("stop task = %#v stopped=%q err=%v", result, stopped, err)
	}

	getTasksForAction = func() ([]gmp.GMPTask, error) { return []gmp.GMPTask{task}, nil }
	deletedTask := ""
	deleteTaskAction = func(id string) error { deletedTask = id; return nil }
	_, card, err := ExecuteTool(c, 11, "delete_scan_task", `{"task_id":"task-1"}`)
	if err != nil || card == nil {
		t.Fatalf("delete task confirmation = %#v err=%v", card, err)
	}
	deleteData := card.Data.(ConfirmationCardData)
	confirm, recorder := testContext(7)
	confirm.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{"action_id":"`+deleteData.ActionID+`"}`))
	ConfirmCopilotAction(confirm)
	if recorder.Code != http.StatusOK || deletedTask != "task-1" {
		t.Fatalf("confirmed task deletion status=%d deleted=%q body=%s", recorder.Code, deletedTask, recorder.Body.String())
	}
}

func TestReadToolsReturnMockedDiscoveryWebScanAndRemediationData(t *testing.T) {
	resetToolHooks(t)
	c, _ := testContext(7)
	getDiscoveryStatusWorkflow = func() discovery.DiscoveryScanStatus {
		return discovery.DiscoveryScanStatus{IsRunning: true, HostsFound: 3}
	}
	if result, _, err := ExecuteTool(c, 11, "get_discovery_status", `{}`); err != nil || result.(discovery.DiscoveryScanStatus).HostsFound != 3 {
		t.Fatalf("discovery status = %#v err=%v", result, err)
	}
	requestedLimit := 0
	listDiscoveredHostsWorkflow = func(limit int) ([]entity.AppDiscoveredHost, error) {
		requestedLimit = limit
		return []entity.AppDiscoveredHost{{IPAddress: "192.0.2.44", Hostname: "host-44"}}, nil
	}
	if result, _, err := ExecuteTool(c, 11, "list_discovered_hosts", `{"limit":500}`); err != nil || requestedLimit != 100 || len(result.([]map[string]interface{})) != 1 {
		t.Fatalf("discovered hosts = %#v limit=%d err=%v", result, requestedLimit, err)
	}
	getWebScanStatusWorkflow = func(id *uint) (bool, *entity.AppWebScanResult, error) {
		return true, &entity.AppWebScanResult{ID: 81, TargetID: 7, ScanType: "baseline", Status: "spidering"}, nil
	}
	if result, _, err := ExecuteTool(c, 11, "get_webscan_status", `{"result_id":81}`); err != nil || result.(map[string]interface{})["result_id"] != uint(81) || result.(map[string]interface{})["status"] != "spidering" {
		t.Fatalf("web scan status = %#v err=%v", result, err)
	}
	listWebScanResultsWorkflow = func() ([]entity.AppWebScanResult, error) {
		return []entity.AppWebScanResult{{ID: 81, Status: "completed"}}, nil
	}
	if result, _, err := ExecuteTool(c, 11, "list_webscan_results", `{}`); err != nil || result.([]entity.AppWebScanResult)[0].ID != 81 {
		t.Fatalf("web scan results = %#v err=%v", result, err)
	}
	getWebScanFindingsWorkflow = func(id uint) (string, []entity.AppWebScanFinding, error) {
		return "completed", []entity.AppWebScanFinding{{ResultID: id, Risk: "High", AlertName: "SQL injection"}}, nil
	}
	if result, _, err := ExecuteTool(c, 11, "get_webscan_findings", `{"result_id":81}`); err != nil || result.(map[string]interface{})["status"] != "completed" {
		t.Fatalf("web scan findings = %#v err=%v", result, err)
	}

	resolveTaskWorkflow = func(id string) (*gmp.GMPTask, error) { return &gmp.GMPTask{ID: "task-9", Name: "scan-9"}, nil }
	filteredTask := ""
	loadVulnerabilityRowsWorkflow = func(taskID string) ([]entity.AppRemediation, error) {
		filteredTask = taskID
		return []entity.AppRemediation{{RiskLevel: "Critical"}, {RiskLevel: "High"}, {RiskLevel: "low"}}, nil
	}
	if result, _, err := ExecuteTool(c, 11, "get_vulnerabilities_summary", `{"task_id":"scan-9"}`); err != nil || filteredTask != "task-9" || result.(map[string]interface{})["critical_count"] != 1 || result.(map[string]interface{})["total"] != 3 {
		t.Fatalf("vulnerability summary = %#v filter=%q err=%v", result, filteredTask, err)
	}
	getRemediationWorkflow = func(id uint) (entity.AppRemediation, error) {
		return entity.AppRemediation{ID: id, CVEList: "CVE-2026-0001", VulnName: "Example finding", HostIP: "192.0.2.44", RiskLevel: "High", SolutionText: "Upgrade the package"}, nil
	}
	if result, card, err := ExecuteTool(c, 11, "get_remediation_script", `{"remediation_id":14}`); err != nil || card == nil || result.(RemediationScriptCardData).RemediationID != 14 {
		t.Fatalf("remediation script = %#v card=%#v err=%v", result, card, err)
	}
}

func TestValidateHosts(t *testing.T) {
	for _, raw := range []string{"192.0.2.1", "192.0.2.0/24", "host.example", "192.0.2.1,host.example"} {
		if err := validateHosts(raw); err != nil {
			t.Errorf("validateHosts(%q): %v", raw, err)
		}
	}
	for _, raw := range []string{"", "bad host", "192.0.2.1/99", "a..b"} {
		if err := validateHosts(raw); err == nil {
			t.Errorf("validateHosts(%q) should fail", raw)
		}
	}
}

func TestResolversRequireExactUniqueTargetAndTaskReferences(t *testing.T) {
	resetToolHooks(t)
	getGMPTargetsWorkflow = func() ([]gmp.GMPTarget, error) {
		return []gmp.GMPTarget{{ID: "target-a", Name: "app"}, {ID: "target-b", Name: "app-prod"}}, nil
	}
	getGMPTasksWorkflow = func() ([]gmp.GMPTask, error) {
		return []gmp.GMPTask{{ID: "task-a", Name: "scan"}, {ID: "task-b", Name: "scan"}}, nil
	}
	if _, err := resolveTargetWorkflow("app"); err != nil {
		t.Fatalf("exact target name should resolve: %v", err)
	}
	if _, err := resolveTargetWorkflow("app production"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("substring target should not resolve, got %v", err)
	}
	if _, err := resolveTaskWorkflow("scan"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("duplicate task name should be rejected, got %v", err)
	}
}

func TestFindMentionedTargetRequiresWholeUnambiguousReference(t *testing.T) {
	targets := []gmp.GMPTarget{
		{ID: "target-1", Name: "app"},
		{ID: "target-2", Name: "app-prod"},
	}
	matched, err := findMentionedTarget("please update app-prod", targets)
	if err != nil || matched == nil || matched.ID != "target-2" {
		t.Fatalf("whole target mention resolution = %#v, err=%v", matched, err)
	}
	if matched, err := findMentionedTarget("please update application", targets); err != nil || matched != nil {
		t.Fatalf("partial target name should not match: %#v, err=%v", matched, err)
	}
	if matched, err := findMentionedTarget("please update app and app-prod", targets); err == nil || matched != nil {
		t.Fatalf("ambiguous target mention should be rejected: %#v, err=%v", matched, err)
	}
}

func TestFourWorkflowToolsReportRealAcceptedAndFailureStates(t *testing.T) {
	resetToolHooks(t)
	c, _ := testContext(7)
	started := time.Date(2026, 11, 4, 1, 2, 3, 0, time.UTC)
	startDiscoveryWorkflow = func() (string, time.Time, error) { return "192.0.2.0/24", started, nil }
	res, _, err := ExecuteTool(c, 11, "trigger_nmap_discovery", `{}`)
	if err != nil || res.(map[string]interface{})["status"] != "accepted" || res.(map[string]interface{})["subnet"] != "192.0.2.0/24" {
		t.Fatalf("discovery accepted result = %#v, err %v", res, err)
	}
	startDiscoveryWorkflow = func() (string, time.Time, error) { return "", time.Time{}, errors.New("already running") }
	if _, _, err := ExecuteTool(c, 11, "trigger_nmap_discovery", `{}`); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("discovery error was not returned: %v", err)
	}

	target := entity.AppWebScanTarget{ID: 42, Name: "staging", URL: "https://staging.example.test"}
	resolveWebTargetWorkflow = func(*gin.Context, string, string) (entity.AppWebScanTarget, error) { return target, nil }
	startWebScanWorkflow = func(entity.AppWebScanTarget, string) (entity.AppWebScanResult, error) {
		return entity.AppWebScanResult{ID: 501, TargetID: 42, ScanType: "baseline", Status: "spidering", StartedAt: started}, nil
	}
	res, _, err = ExecuteTool(c, 11, "trigger_webscan", `{"target_name":"staging","target_url":"https://staging.example.test","scan_type":"baseline"}`)
	if err != nil || res.(map[string]interface{})["status"] != "accepted" || res.(map[string]interface{})["result_id"] != uint(501) {
		t.Fatalf("webscan accepted result = %#v, err %v", res, err)
	}
	startWebScanWorkflow = func(entity.AppWebScanTarget, string) (entity.AppWebScanResult, error) {
		return entity.AppWebScanResult{}, errors.New("ZAP unavailable")
	}
	if _, _, err := ExecuteTool(c, 11, "trigger_webscan", `{"target_name":"staging","target_url":"https://staging.example.test"}`); err == nil || !strings.Contains(err.Error(), "ZAP unavailable") {
		t.Fatalf("ZAP failure was not returned: %v", err)
	}

	startCalls := 0
	startApprovedWebScan = func(*gin.Context, string, string, string) (interface{}, error) {
		startCalls++
		return map[string]interface{}{"status": "accepted", "target_id": target.ID, "result_id": uint(502)}, nil
	}
	res, card, err := ExecuteTool(c, 11, "trigger_webscan", `{"target_name":"staging","target_url":"https://staging.example.test","scan_type":"full"}`)
	if err != nil || card == nil || res.(map[string]interface{})["status"] != "confirmation_required" || shouldEmitActionDone("trigger_webscan", res) || startCalls != 0 {
		t.Fatalf("full scan should wait for confirmation: result=%#v calls=%d err=%v", res, startCalls, err)
	}
	fullCard := card.Data.(ConfirmationCardData)
	fullConfirm, fullRecorder := testContext(7)
	fullConfirm.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{"action_id":"`+fullCard.ActionID+`"}`))
	ConfirmCopilotAction(fullConfirm)
	if fullRecorder.Code != http.StatusOK || startCalls != 1 {
		t.Fatalf("confirmed full scan should be accepted once: code=%d calls=%d body=%s", fullRecorder.Code, startCalls, fullRecorder.Body.String())
	}

	rescanRemediationWorkflow = func(*gin.Context, uint) (remediation.RemediationRescanResult, error) {
		return remediation.RemediationRescanResult{RemediationID: 9, TaskID: "task-1", ReportID: "report-1", Status: "accepted"}, nil
	}
	res, _, err = ExecuteTool(c, 11, "trigger_remediation_rescan", `{"remediation_id":9}`)
	if err != nil || res.(remediation.RemediationRescanResult).Status != "accepted" {
		t.Fatalf("remediation rescan result = %#v, err %v", res, err)
	}
	rescanRemediationWorkflow = func(*gin.Context, uint) (remediation.RemediationRescanResult, error) {
		return remediation.RemediationRescanResult{RemediationID: 9, TaskID: "task-1", ReportID: "report-1", Status: "partial_failure", Error: "note write failed"}, nil
	}
	res, _, err = ExecuteTool(c, 11, "trigger_remediation_rescan", `{"remediation_id":9}`)
	if err != nil || shouldEmitActionDone("trigger_remediation_rescan", res) || res.(remediation.RemediationRescanResult).Status != "partial_failure" {
		t.Fatalf("partial remediation result should not claim success: %#v err=%v", res, err)
	}

	generateReportWorkflow = func(*gin.Context, string, string, uint, string) (report.CopilotReportResult, error) {
		return report.CopilotReportResult{TaskID: "task-1", ReportID: "report.pdf", Channel: "email", Status: "delivered", RecipientsSent: 1}, nil
	}
	res, _, err = ExecuteTool(c, 11, "generate_and_send_report", `{"task_id":"task-1","channel":"email"}`)
	if err != nil || !shouldEmitActionDone("generate_and_send_report", res) || res.(report.CopilotReportResult).Status != "delivered" {
		t.Fatalf("report delivery result = %#v, err %v", res, err)
	}
	generateReportWorkflow = func(*gin.Context, string, string, uint, string) (report.CopilotReportResult, error) {
		return report.CopilotReportResult{}, errors.New("SMTP failed")
	}
	if _, _, err := ExecuteTool(c, 11, "generate_and_send_report", `{"task_id":"task-1","channel":"email"}`); err == nil || !strings.Contains(err.Error(), "SMTP failed") {
		t.Fatalf("report delivery failure was not returned: %v", err)
	}
}

func TestFullWebScanConfirmationRejectsTargetURLChangedAfterApproval(t *testing.T) {
	resetToolHooks(t)
	c, _ := testContext(7)
	approved := entity.AppWebScanTarget{ID: 77, Name: "staging", URL: "https://staging.example.test"}
	resolveWebTargetWorkflow = func(*gin.Context, string, string) (entity.AppWebScanTarget, error) { return approved, nil }
	starts := 0
	startWebScanWorkflow = func(entity.AppWebScanTarget, string) (entity.AppWebScanResult, error) {
		starts++
		return entity.AppWebScanResult{ID: 900, Status: "spidering"}, nil
	}
	result, card, err := ExecuteTool(c, 11, "trigger_webscan", `{"target_name":"staging","target_url":"https://staging.example.test","scan_type":"full"}`)
	if err != nil || card == nil || result.(map[string]interface{})["status"] != "confirmation_required" {
		t.Fatalf("full scan request = %#v card=%#v err=%v", result, card, err)
	}
	confirmation := card.Data.(ConfirmationCardData)
	action, err := getPendingAction(confirmation.ActionID, 7)
	if err != nil || action.ApprovedURL != approved.URL {
		t.Fatalf("pending approval URL = %q err=%v", action.ApprovedURL, err)
	}
	getCopilotWebTargetWorkflow = func(uint) (entity.AppWebScanTarget, error) {
		return entity.AppWebScanTarget{ID: approved.ID, Name: approved.Name, URL: "https://replacement.example.test"}, nil
	}
	confirm, recorder := testContext(7)
	confirm.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{"action_id":"`+confirmation.ActionID+`"}`))
	ConfirmCopilotAction(confirm)
	if recorder.Code != http.StatusConflict || starts != 0 || !strings.Contains(recorder.Body.String(), "changed after approval") {
		t.Fatalf("changed URL should reject approval: code=%d starts=%d body=%s", recorder.Code, starts, recorder.Body.String())
	}
}

func TestDeletionConfirmationIsUserBoundOneTimeAndIgnoresModelBoolean(t *testing.T) {
	resetToolHooks(t)
	c, _ := testContext(7)
	resolveTargetWorkflow = func(string) (*gmp.GMPTarget, error) {
		return &gmp.GMPTarget{ID: "target-7", Name: "staging", Hosts: "192.0.2.7"}, nil
	}
	deleted := 0
	getTargetsForAction = func() ([]gmp.GMPTarget, error) {
		return []gmp.GMPTarget{{ID: "target-7", Name: "staging", Hosts: "192.0.2.7"}}, nil
	}
	deleteTargetAction = func(string) error { deleted++; return nil }
	res, card, err := ExecuteTool(c, 11, "delete_scan_target", `{"name":"staging","confirmed":true}`)
	if err != nil || card == nil || res.(map[string]interface{})["status"] != "confirmation_required" {
		t.Fatalf("model boolean bypassed confirmation: result=%#v card=%#v err=%v", res, card, err)
	}
	cardData := card.Data.(ConfirmationCardData)
	if cardData.ActionID == "" || deleted != 0 {
		t.Fatalf("expected server action token and no deletion: action=%q deleted=%d", cardData.ActionID, deleted)
	}

	wrongUser, wrongRecorder := testContext(8)
	wrongUser.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{"action_id":"`+cardData.ActionID+`"}`))
	ConfirmCopilotAction(wrongUser)
	if wrongRecorder.Code != http.StatusGone || deleted != 0 {
		t.Fatalf("cross-user confirmation should be rejected: status=%d deleted=%d", wrongRecorder.Code, deleted)
	}

	confirm, recorder := testContext(7)
	confirm.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{"action_id":"`+cardData.ActionID+`"}`))
	ConfirmCopilotAction(confirm)
	if recorder.Code != http.StatusOK || deleted != 1 {
		t.Fatalf("valid confirmation did not execute once: status=%d body=%s deleted=%d", recorder.Code, recorder.Body.String(), deleted)
	}
	var response map[string]interface{}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || response["status"] != "completed" {
		t.Fatalf("confirmation response = %s err=%v", recorder.Body.String(), err)
	}

	replay, replayRecorder := testContext(7)
	replay.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{"action_id":"`+cardData.ActionID+`"}`))
	ConfirmCopilotAction(replay)
	if replayRecorder.Code != http.StatusGone || deleted != 1 {
		t.Fatalf("replay should not execute twice: status=%d deleted=%d", replayRecorder.Code, deleted)
	}

	expiredID, err := newPendingAction("delete_target", "target-7", 7)
	if err != nil {
		t.Fatal(err)
	}
	pendingCopilotActions.Lock()
	action := pendingCopilotActions.items[expiredID]
	action.ExpiresAt = time.Now().Add(-time.Second)
	pendingCopilotActions.items[expiredID] = action
	pendingCopilotActions.Unlock()
	expired, expiredRecorder := testContext(7)
	expired.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{"action_id":"`+expiredID+`"}`))
	ConfirmCopilotAction(expired)
	if expiredRecorder.Code != http.StatusGone || deleted != 1 {
		t.Fatalf("expired approval should not execute: status=%d deleted=%d", expiredRecorder.Code, deleted)
	}
}

func TestConfirmationRechecksRolePermissionBeforeSideEffect(t *testing.T) {
	resetToolHooks(t)
	c, _ := testContext(7)
	resolveTargetWorkflow = func(string) (*gmp.GMPTarget, error) {
		return &gmp.GMPTarget{ID: "target-8", Name: "staging", Hosts: "192.0.2.8"}, nil
	}
	getTargetsForAction = func() ([]gmp.GMPTarget, error) {
		return []gmp.GMPTarget{{ID: "target-8", Name: "staging", Hosts: "192.0.2.8"}}, nil
	}
	deleted := 0
	deleteTargetAction = func(string) error { deleted++; return nil }
	_, card, err := ExecuteTool(c, 11, "delete_scan_target", `{"target_id":"target-8"}`)
	if err != nil || card == nil {
		t.Fatalf("create confirmation card: card=%#v err=%v", card, err)
	}
	cardData := card.Data.(ConfirmationCardData)
	actionPermissionCheck = func(uint, string, bool) bool { return false }
	confirm, recorder := testContext(7)
	confirm.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{"action_id":"`+cardData.ActionID+`"}`))
	ConfirmCopilotAction(confirm)
	if recorder.Code != http.StatusForbidden || deleted != 0 {
		t.Fatalf("permission change should prevent deletion: status=%d deleted=%d body=%s", recorder.Code, deleted, recorder.Body.String())
	}
}

func TestProposeExecutionPlanAndConfirm(t *testing.T) {
	resetToolHooks(t)
	c, _ := testContext(7)

	createdTarget := ""
	createGMPTargetWorkflow = func(params gmp.CreateTargetParams) (string, error) {
		createdTarget = params.Name
		return "target-99", nil
	}
	getGMPScanConfigsWorkflow = func() ([]gmp.GMPConfig, error) {
		return []gmp.GMPConfig{{ID: "daba56c8-73ec-11df-a475-002264764cea", Name: "Full and fast"}}, nil
	}
	createdTask := ""
	createGMPTaskWorkflow = func(params gmp.CreateTaskFullParams) (string, error) {
		createdTask = params.Name
		return "task-99", nil
	}
	startedTask := ""
	startGMPTaskWorkflow = func(id string) (string, error) {
		startedTask = id
		return "report-99", nil
	}

	result, card, err := ExecuteTool(c, 11, "propose_execution_plan", `{"title":"Scan Target","target_hosts":"192.0.2.99","target_name":"TestServer"}`)
	if err != nil || card == nil {
		t.Fatalf("expected plan card, got err=%v card=%#v", err, card)
	}
	resMap, ok := result.(map[string]interface{})
	if !ok || resMap["status"] != "confirmation_required" {
		t.Fatalf("expected confirmation_required, got %#v", result)
	}
	planData, ok := card.Data.(ExecutionPlanCardData)
	if !ok || planData.ActionID == "" || len(planData.Steps) != 3 {
		t.Fatalf("expected plan data with 3 steps, got %#v", card.Data)
	}

	// Confirm the execution plan
	confirmCtx, recorder := testContext(7)
	confirmCtx.Request = httptest.NewRequest(http.MethodPost, "/copilot/actions/confirm", strings.NewReader(`{"action_id":"`+planData.ActionID+`"}`))
	ConfirmCopilotAction(confirmCtx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on confirm, got %d body=%s", recorder.Code, recorder.Body.String())
	}
	if createdTarget != "TestServer" || createdTask != "Scan-TestServer" || startedTask != "task-99" {
		t.Fatalf("unexpected plan execution: target=%q task=%q started=%q", createdTarget, createdTask, startedTask)
	}
}

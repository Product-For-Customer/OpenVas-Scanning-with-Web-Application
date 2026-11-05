package report

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tawunchai/openvas/controller/gmp"
	"github.com/Tawunchai/openvas/entity"
	"github.com/gin-gonic/gin"
)

func reportTask(id, name, reportID string) gmp.GMPTask {
	task := gmp.GMPTask{ID: id, Name: name}
	task.LastReport.Report.ID = reportID
	return task
}

func resetCopilotReportHooks(t *testing.T) {
	t.Helper()
	oldPDF, oldEmail, oldLine := generateCopilotPDF, sendCopilotEmail, pushCopilotLine
	oldTasks, oldSender := getCopilotTasks, loadCopilotEmailSender
	oldNotifications, oldAudit := loadCopilotLineNotifications, auditCopilotReportLog
	oldPrivateDir := copilotReportsDir
	oldDownloadNow := copilotReportDownloadNow
	oldCopy, oldRename, oldRemove := copyCopilotReportBytes, renameCopilotReportFile, removeCopilotReportFile
	t.Cleanup(func() {
		generateCopilotPDF, sendCopilotEmail, pushCopilotLine = oldPDF, oldEmail, oldLine
		getCopilotTasks, loadCopilotEmailSender = oldTasks, oldSender
		loadCopilotLineNotifications, auditCopilotReportLog = oldNotifications, oldAudit
		copilotReportsDir = oldPrivateDir
		copilotReportDownloadNow = oldDownloadNow
		copyCopilotReportBytes, renameCopilotReportFile, removeCopilotReportFile = oldCopy, oldRename, oldRemove
	})
	auditCopilotReportLog = func(*gin.Context, string, string, string, string) {}
}

func TestMoveCopilotReportCopiesAcrossSimulatedEXDEVBoundary(t *testing.T) {
	resetCopilotReportHooks(t)
	sourceDir := t.TempDir()
	privateRoot := t.TempDir()
	copilotReportsDir = filepath.Join(privateRoot, "private-reports")
	sourcePath := filepath.Join(sourceDir, "report_capture_cross_mount.pdf")
	content := []byte("report bytes across mount boundary")
	if err := os.WriteFile(sourcePath, content, 0644); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(copilotReportsDir, filepath.Base(sourcePath))
	crossDirectoryRenames := 0
	renameCopilotReportFile = func(oldPath, newPath string) error {
		if filepath.Dir(oldPath) != filepath.Dir(newPath) {
			crossDirectoryRenames++
			return syscall.EXDEV
		}
		return os.Rename(oldPath, newPath)
	}
	if err := renameCopilotReportFile(sourcePath, destination); !errors.Is(err, syscall.EXDEV) {
		t.Fatalf("cross-mount rename simulation returned %v, want EXDEV", err)
	}
	crossDirectoryRenames = 0

	privatePath, err := moveCopilotReportToPrivateDirectory(sourcePath)
	if err != nil {
		t.Fatalf("copy report across simulated mount boundary: %v", err)
	}
	if privatePath != destination || crossDirectoryRenames != 0 {
		t.Fatalf("private path = %q, cross-directory rename calls = %d", privatePath, crossDirectoryRenames)
	}
	if got, err := os.ReadFile(privatePath); err != nil || string(got) != string(content) {
		t.Fatalf("private copy = %q, err=%v", got, err)
	}
	if _, err := os.Lstat(sourcePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("public source should be removed before token creation, stat err=%v", err)
	}
	info, err := os.Stat(privatePath)
	if err != nil {
		t.Fatalf("stat private copy: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("private copy mode = %v; want 0600", info.Mode().Perm())
	}
}

func TestMoveCopilotReportCopyFailureKeepsPublicSourceAndCleansTemporaryFile(t *testing.T) {
	resetCopilotReportHooks(t)
	root := t.TempDir()
	copilotReportsDir = filepath.Join(root, "private-reports")
	sourcePath := filepath.Join(root, "report_capture_copy_failure.pdf")
	if err := os.WriteFile(sourcePath, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	copyCopilotReportBytes = func(io.Writer, io.Reader) (int64, error) {
		return 0, errors.New("simulated copy failure")
	}
	if _, err := moveCopilotReportToPrivateDirectory(sourcePath); err == nil || !strings.Contains(err.Error(), "simulated copy failure") {
		t.Fatalf("copy failure should be returned, got %v", err)
	}
	if _, err := os.Stat(sourcePath); err != nil {
		t.Fatalf("public source should remain after copy failure: %v", err)
	}
	entries, err := os.ReadDir(copilotReportsDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary private files remain after copy failure: entries=%v err=%v", entries, err)
	}
	removeCopilotReportFile = func(path string) error {
		if strings.HasPrefix(path, copilotReportsDir+string(filepath.Separator)) {
			return errors.New("simulated temporary cleanup failure")
		}
		return os.Remove(path)
	}
	if _, err := moveCopilotReportToPrivateDirectory(sourcePath); err == nil ||
		!strings.Contains(err.Error(), "simulated copy failure") ||
		!strings.Contains(err.Error(), "cleanup failed") ||
		!strings.Contains(err.Error(), "simulated temporary cleanup failure") {
		t.Fatalf("copy and cleanup failures should both be reported, got %v", err)
	}
	if _, err := os.Stat(sourcePath); err != nil {
		t.Fatalf("public source should remain after copy and cleanup failures: %v", err)
	}
}

func TestMoveCopilotReportRollsBackPrivateCopyWhenPublicCleanupFails(t *testing.T) {
	resetCopilotReportHooks(t)
	root := t.TempDir()
	copilotReportsDir = filepath.Join(root, "private-reports")
	sourcePath := filepath.Join(root, "report_capture_public_cleanup_failure.pdf")
	if err := os.WriteFile(sourcePath, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	removeCopilotReportFile = func(path string) error {
		if path == sourcePath {
			return errors.New("simulated public cleanup failure")
		}
		return os.Remove(path)
	}
	if _, err := moveCopilotReportToPrivateDirectory(sourcePath); err == nil ||
		!strings.Contains(err.Error(), "simulated public cleanup failure") ||
		!strings.Contains(err.Error(), "private copy was removed") {
		t.Fatalf("public cleanup failure should be returned after rollback, got %v", err)
	}
	if _, err := os.Stat(sourcePath); err != nil {
		t.Fatalf("public source should remain after cleanup failure: %v", err)
	}
	if _, err := os.Stat(filepath.Join(copilotReportsDir, filepath.Base(sourcePath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("private copy should be rolled back, stat err=%v", err)
	}
}

func TestMoveCopilotReportReportsPrivateRollbackFailure(t *testing.T) {
	resetCopilotReportHooks(t)
	root := t.TempDir()
	copilotReportsDir = filepath.Join(root, "private-reports")
	sourcePath := filepath.Join(root, "report_capture_cleanup_failure.pdf")
	if err := os.WriteFile(sourcePath, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(copilotReportsDir, filepath.Base(sourcePath))
	removeCopilotReportFile = func(path string) error {
		if path == sourcePath {
			return errors.New("simulated public cleanup failure")
		}
		if path == destination {
			return errors.New("simulated private rollback failure")
		}
		return os.Remove(path)
	}
	if _, err := moveCopilotReportToPrivateDirectory(sourcePath); err == nil ||
		!strings.Contains(err.Error(), "simulated public cleanup failure") ||
		!strings.Contains(err.Error(), "private copy rollback failed") ||
		!strings.Contains(err.Error(), "simulated private rollback failure") {
		t.Fatalf("partial cleanup failure was not reported, got %v", err)
	}
	if _, err := os.Stat(sourcePath); err != nil {
		t.Fatalf("public source should remain after cleanup failure: %v", err)
	}
	if _, err := os.Stat(destination); err != nil {
		t.Fatalf("failed rollback should be visible for operator cleanup: %v", err)
	}
}

func TestGenerateAndSendCopilotReportEmailReportsActualDelivery(t *testing.T) {
	resetCopilotReportHooks(t)
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "report-test.pdf")
	if err := os.WriteFile(pdfPath, []byte("mock pdf"), 0600); err != nil {
		t.Fatal(err)
	}
	getCopilotTasks = func() ([]gmp.GMPTask, error) {
		return []gmp.GMPTask{reportTask("task-1", "staging", "report-1")}, nil
	}
	generateCopilotPDF = func(string) (string, error) { return pdfPath, nil }
	loadCopilotEmailSender = func() (entity.SendEmail, error) {
		return entity.SendEmail{Email: "reports@example.test", PassApp: "mock-secret"}, nil
	}
	deliveredTo := ""
	sendCopilotEmail = func(_, _, to, _ string, pdf []byte) error {
		deliveredTo = to
		if string(pdf) != "mock pdf" {
			t.Errorf("email received unexpected PDF bytes %q", string(pdf))
		}
		return nil
	}
	result, err := GenerateAndSendCopilotReport(nil, "task-1", "email", 5, "operator@example.test")
	if err != nil {
		t.Fatalf("delivery returned error: %v", err)
	}
	if result.Status != "delivered" || result.RecipientsSent != 1 || result.TaskID != "task-1" || result.ReportID != "report-test.pdf" || deliveredTo != "operator@example.test" {
		t.Fatalf("unexpected delivery result: %#v sent to %q", result, deliveredTo)
	}
	if _, err := os.Stat(pdfPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("email PDF should be removed after delivery, stat err=%v", err)
	}
}

func TestGenerateAndSendCopilotReportLineReportsPartialFailure(t *testing.T) {
	resetCopilotReportHooks(t)
	dir := t.TempDir()
	copilotReportsDir = filepath.Join(dir, "private-reports")
	t.Setenv("PATH_API_URL", "https://api.example.test")
	t.Setenv("JWT_SECRET", "copilot-report-test-secret")
	pdfPath := filepath.Join(dir, "line-report.pdf")
	if err := os.WriteFile(pdfPath, []byte("mock pdf"), 0600); err != nil {
		t.Fatal(err)
	}
	getCopilotTasks = func() ([]gmp.GMPTask, error) {
		return []gmp.GMPTask{reportTask("task-2", "production", "report-2")}, nil
	}
	generateCopilotPDF = func(string) (string, error) { return pdfPath, nil }
	loadCopilotLineNotifications = func(uint) ([]entity.AppNotification, error) {
		return []entity.AppNotification{
			{SendID: "line-user-1", AppLineMaster: &entity.AppLineMaster{Token: "mock-token"}},
			{SendID: "line-user-2", AppLineMaster: &entity.AppLineMaster{Token: "mock-token"}},
		}, nil
	}
	sent := 0
	downloadToken := ""
	pushCopilotLine = func(_, to, message string) error {
		if !strings.Contains(to, "line-user-") || !strings.Contains(message, "production") {
			t.Errorf("unexpected LINE message for %q: %q", to, message)
		}
		if strings.Contains(message, "/public/reports/") || !strings.Contains(message, "https://api.example.test/report/line-download/") {
			t.Errorf("LINE report URL is not scoped: %q", message)
		}
		downloadToken = filepath.Base(strings.TrimSpace(strings.Split(message, "\n")[1]))
		if to == "line-user-2" {
			return errors.New("mock LINE unavailable")
		}
		sent++
		return nil
	}
	result, err := GenerateAndSendCopilotReport(nil, "production", "line", 9, "")
	if err != nil {
		t.Fatalf("partial delivery should return its structured result: %v", err)
	}
	if result.Status != "partial_failure" || result.RecipientsSent != 1 || result.RecipientsFailed != 1 || result.Error == "" || sent != 1 {
		t.Fatalf("unexpected partial delivery result: %#v, sent=%d", result, sent)
	}
	if _, err := os.Stat(pdfPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("generated LINE PDF should be removed from public storage, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(copilotReportsDir, "line-report.pdf")); err != nil {
		t.Fatalf("private LINE report should remain available to recipients, stat err=%v", err)
	}
	if grant, ok := lookupCopilotReportDownload(downloadToken); !ok || grant.FileName != "line-report.pdf" {
		t.Fatalf("LINE download token is not scoped to the private report: grant=%#v ok=%t", grant, ok)
	}

	// The bearer token serves the private file itself, while an ungranted file
	// in the same directory remains inaccessible through the handler.
	otherReport := filepath.Join(copilotReportsDir, "other-report.pdf")
	if err := os.WriteFile(otherReport, []byte("other report"), 0600); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/report/line-download/"+downloadToken, nil)
	ctx.Params = gin.Params{{Key: "token", Value: downloadToken}}
	DownloadCopilotLineReport(ctx)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "mock pdf" || recorder.Header().Get("Cache-Control") != "no-store, private, max-age=0" {
		t.Fatalf("scoped download returned code=%d body=%q headers=%v", recorder.Code, recorder.Body.String(), recorder.Header())
	}
}

func TestCopilotLineReportDownloadRejectsExpiredAndUnknownTokens(t *testing.T) {
	oldDir := copilotReportsDir
	oldNow := copilotReportDownloadNow
	copilotReportsDir = t.TempDir()
	t.Setenv("JWT_SECRET", "copilot-report-test-secret")
	t.Cleanup(func() { copilotReportsDir = oldDir; copilotReportDownloadNow = oldNow })
	if err := os.WriteFile(filepath.Join(copilotReportsDir, "report_capture_test.pdf"), []byte("private report"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)
	copilotReportDownloadNow = func() time.Time { return now }
	token, _, err := issueCopilotReportDownload(filepath.Join(copilotReportsDir, "report_capture_test.pdf"))
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	now = now.Add(copilotReportLinkTTL + time.Second)

	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name  string
		token string
	}{
		{name: "expired", token: token},
		{name: "unknown", token: strings.Repeat("a", 80)},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/report/line-download/"+test.token, nil)
			ctx.Params = gin.Params{{Key: "token", Value: test.token}}
			DownloadCopilotLineReport(ctx)
			if recorder.Code != http.StatusNotFound {
				t.Fatalf("download status = %d, want %d (body %s)", recorder.Code, http.StatusNotFound, recorder.Body.String())
			}
		})
	}

	// A correctly signed token still cannot expose a file after it disappears.
	now = time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)
	missingToken, _, err := issueCopilotReportDownload(filepath.Join(copilotReportsDir, "report_capture_test.pdf"))
	if err != nil {
		t.Fatalf("issue token for missing-file check: %v", err)
	}
	if err := os.Remove(filepath.Join(copilotReportsDir, "report_capture_test.pdf")); err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/report/line-download/"+missingToken, nil)
	ctx.Params = gin.Params{{Key: "token", Value: missingToken}}
	DownloadCopilotLineReport(ctx)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("missing private report status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestGenerateAndSendCopilotReportRejectsAmbiguousTaskAndFailedDelivery(t *testing.T) {
	resetCopilotReportHooks(t)
	generated := false
	getCopilotTasks = func() ([]gmp.GMPTask, error) {
		return []gmp.GMPTask{reportTask("task-a", "same", "report-a"), reportTask("task-b", "same", "report-b")}, nil
	}
	generateCopilotPDF = func(string) (string, error) { generated = true; return "", nil }
	if _, err := GenerateAndSendCopilotReport(nil, "same", "email", 5, "operator@example.test"); err == nil || !strings.Contains(err.Error(), "ambiguous") || generated {
		t.Fatalf("ambiguous task should fail before rendering: generated=%t err=%v", generated, err)
	}
	getCopilotTasks = func() ([]gmp.GMPTask, error) {
		return []gmp.GMPTask{reportTask("task-c", "staging", "report-c")}, nil
	}
	generateCopilotPDF = func(string) (string, error) { return "", errors.New("mock renderer failed") }
	if _, err := GenerateAndSendCopilotReport(nil, "task-c", "email", 5, "operator@example.test"); err == nil || !strings.Contains(err.Error(), "mock renderer failed") {
		t.Fatalf("renderer failure should propagate, got %v", err)
	}
}

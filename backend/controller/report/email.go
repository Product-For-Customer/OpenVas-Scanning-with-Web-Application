package report

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/smtp"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tawunchai/openvas/audit"
	"github.com/Tawunchai/openvas/config"
	"github.com/Tawunchai/openvas/controller/gmp"
	"github.com/Tawunchai/openvas/entity"
	"github.com/Tawunchai/openvas/services"
	"github.com/gin-gonic/gin"
)

// ─── helper: send email with PDF attachment ──────────────────────────────────

func sendEmailWithPDFAttachment(from, pass, to, fileName string, pdfBytes []byte) error {
	smtpHost := "smtp.gmail.com"
	smtpAddr := smtpHost + ":587"

	buf := &bytes.Buffer{}
	mw := multipart.NewWriter(buf)

	// Plain-text body
	tp, _ := mw.CreatePart(textproto.MIMEHeader{
		"Content-Type": {"text/plain; charset=utf-8"},
	})
	tp.Write([]byte(fmt.Sprintf(
		"เรียนผู้ใช้งาน,\r\n\r\nกรุณาดูไฟล์แนบรายงาน Network Vulnerability Assessment Report\r\n\r\nGenerated: %s\r\n\r\nขอบคุณ\r\nArgus Security Platform\r\n",
		time.Now().Format("2 Jan 2006 15:04"),
	)))

	// PDF attachment
	ap, _ := mw.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {fmt.Sprintf(`application/pdf; name="%s"`, fileName)},
		"Content-Transfer-Encoding": {"base64"},
		"Content-Disposition":       {fmt.Sprintf(`attachment; filename="%s"`, fileName)},
	})
	enc := base64.StdEncoding.EncodeToString(pdfBytes)
	// wrap at 76 chars per RFC 2045
	for i := 0; i < len(enc); i += 76 {
		end := i + 76
		if end > len(enc) {
			end = len(enc)
		}
		ap.Write([]byte(enc[i:end] + "\r\n"))
	}

	mw.Close()

	header := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: [Argus] Network Vulnerability Assessment Report\r\n"+
			"MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"%s\"\r\n\r\n",
		from, to, mw.Boundary(),
	)

	raw := []byte(header + buf.String())

	return smtp.SendMail(
		smtpAddr,
		smtp.PlainAuth("", from, pass, smtpHost),
		from,
		[]string{to},
		raw,
	)
}

// ─── GET /send-pdf-to-email (protected) ─────────────────────────────────────

// SendPDFToEmail generates the report PDF and sends it to the current user's email.
func SendPDFToEmail(c *gin.Context) {
	// 1. Get current user email from JWT context
	rawEmail, exists := c.Get("user_email")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	userEmail, _ := rawEmail.(string)
	if strings.TrimSpace(userEmail) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user email not found in session"})
		return
	}

	// 2. Read task_id filter (optional)
	taskIDRaw := strings.TrimSpace(c.Query("task_id"))
	taskIDs := parseTaskIDs(taskIDRaw)

	// 3. Generate PDF (reuses generatePDFFromCapturePage which handles chromedp)
	captureURL := buildCaptureURL(taskIDs)
	filePath, err := generatePDFFromCapturePage(captureURL)
	if err != nil {
		services.RespondInternalError(c, err)
		return
	}
	defer os.Remove(filePath) // clean up temp file

	// 4. Read generated PDF bytes
	pdfBytes, err := os.ReadFile(filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read generated PDF"})
		return
	}

	fileName := fmt.Sprintf("argus_report_%s.pdf", time.Now().Format("20060102_150405"))

	// 5. Get SMTP credentials from DB
	db := config.DB()
	var sendMail entity.SendEmail
	if err := db.First(&sendMail).Error; err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "email not configured — please set up email in Service settings"})
		return
	}
	if strings.TrimSpace(sendMail.Email) == "" || strings.TrimSpace(sendMail.PassApp) == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "email credentials incomplete"})
		return
	}

	// 6. Send email with PDF attachment
	if err := sendEmailWithPDFAttachment(sendMail.Email, sendMail.PassApp, userEmail, fileName, pdfBytes); err != nil {
		services.RespondInternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("Report sent to %s", userEmail),
		"email":   userEmail,
	})
}

type CopilotReportResult struct {
	ReportID         string `json:"report_id"`
	TaskID           string `json:"task_id"`
	Channel          string `json:"channel"`
	Status           string `json:"status"`
	RecipientsSent   int    `json:"recipients_sent"`
	RecipientsFailed int    `json:"recipients_failed"`
	Error            string `json:"error,omitempty"`
}

var (
	generateCopilotPDF     = generatePDFFromCapturePage
	sendCopilotEmail       = sendEmailWithPDFAttachment
	pushCopilotLine        = pushLineTextMessageToTarget
	getCopilotTasks        = gmp.GetTasks
	auditCopilotReportLog  = audit.Log
	loadCopilotEmailSender = func() (entity.SendEmail, error) {
		var sender entity.SendEmail
		err := config.DB().First(&sender).Error
		return sender, err
	}
	loadCopilotLineNotifications = func(userID uint) ([]entity.AppNotification, error) {
		var notifications []entity.AppNotification
		err := config.DB().Preload("AppLineMaster").Where("app_user_id = ? AND alert = ?", userID, true).Find(&notifications).Error
		return notifications, err
	}
)

// GenerateAndSendCopilotReport is shared with Copilot and reuses the normal
// report renderer and delivery transports. It reports delivery only after a
// recipient accepts the message.
func GenerateAndSendCopilotReport(c *gin.Context, taskID, channel string, userID uint, userEmail string) (CopilotReportResult, error) {
	taskID = strings.TrimSpace(taskID)
	channel = strings.ToLower(strings.TrimSpace(channel))
	if taskID == "" {
		return CopilotReportResult{}, fmt.Errorf("task_id is required")
	}
	if channel != "line" && channel != "email" {
		return CopilotReportResult{}, fmt.Errorf("channel must be line or email")
	}
	tasks, err := getCopilotTasks()
	if err != nil {
		return CopilotReportResult{}, fmt.Errorf("load OpenVAS tasks: %w", err)
	}
	var resolved *gmp.GMPTask
	for i := range tasks {
		if tasks[i].ID == taskID || strings.EqualFold(tasks[i].Name, taskID) {
			if resolved != nil {
				return CopilotReportResult{}, fmt.Errorf("task %q is ambiguous; use its UUID", taskID)
			}
			resolved = &tasks[i]
		}
	}
	if resolved == nil {
		return CopilotReportResult{}, fmt.Errorf("task %q not found", taskID)
	}
	if strings.TrimSpace(resolved.LastReport.Report.ID) == "" {
		return CopilotReportResult{}, fmt.Errorf("task %q has no report to include", resolved.ID)
	}
	if channel == "email" && strings.TrimSpace(userEmail) == "" {
		return CopilotReportResult{}, fmt.Errorf("authenticated user email is unavailable")
	}
	if channel == "line" && userID == 0 {
		return CopilotReportResult{}, fmt.Errorf("authenticated user is unavailable")
	}

	filePath, err := generateCopilotPDF(buildCaptureURL([]string{resolved.ID}))
	if err != nil {
		return CopilotReportResult{}, fmt.Errorf("generate PDF: %w", err)
	}
	result := CopilotReportResult{ReportID: filepath.Base(filePath), TaskID: resolved.ID, Channel: channel}
	if channel == "email" {
		defer os.Remove(filePath)
		pdfBytes, readErr := os.ReadFile(filePath)
		if readErr != nil {
			return result, fmt.Errorf("read generated PDF: %w", readErr)
		}
		sender, err := loadCopilotEmailSender()
		if err != nil {
			return result, fmt.Errorf("email is not configured")
		}
		if strings.TrimSpace(sender.Email) == "" || strings.TrimSpace(sender.PassApp) == "" {
			return result, fmt.Errorf("email credentials are incomplete")
		}
		fileName := fmt.Sprintf("argus_report_%s.pdf", time.Now().Format("20060102_150405"))
		if err := sendCopilotEmail(sender.Email, sender.PassApp, userEmail, fileName, pdfBytes); err != nil {
			return result, fmt.Errorf("send email to %s: %w", userEmail, err)
		}
		result.RecipientsSent = 1
	} else {
		filePath, err = moveCopilotReportToPrivateDirectory(filePath)
		if err != nil {
			return result, fmt.Errorf("protect generated LINE report: %w", err)
		}
		notifications, err := loadCopilotLineNotifications(userID)
		if err != nil {
			return result, fmt.Errorf("load LINE recipients: %w", err)
		}
		if len(notifications) == 0 {
			return result, fmt.Errorf("no enabled LINE recipients are configured for this user")
		}
		_, downloadURL, err := issueCopilotReportDownload(filePath)
		if err != nil {
			return result, fmt.Errorf("create protected LINE report link: %w", err)
		}
		message := fmt.Sprintf("📄 รายงานผลการสแกน: %s\n%s\n\nกดลิงก์ด้านบนเพื่อเปิดดูหรือดาวน์โหลดรายงาน PDF ครับ", resolved.Name, downloadURL)
		var failed []string
		for _, n := range notifications {
			if n.AppLineMaster == nil || strings.TrimSpace(n.AppLineMaster.Token) == "" || strings.TrimSpace(n.SendID) == "" {
				result.RecipientsFailed++
				failed = append(failed, fmt.Sprintf("notification %d is not deliverable", n.ID))
				continue
			}
			if err := pushCopilotLine(n.AppLineMaster.Token, n.SendID, message); err != nil {
				result.RecipientsFailed++
				failed = append(failed, fmt.Sprintf("notification %d: %v", n.ID, err))
				continue
			}
			result.RecipientsSent++
		}
		if result.RecipientsSent == 0 {
			return result, fmt.Errorf("LINE delivery failed: %s", strings.Join(failed, "; "))
		}
	}
	result.Status = "delivered"
	if result.RecipientsFailed > 0 {
		result.Status = "partial_failure"
		result.Error = "some recipients failed"
	}
	auditCopilotReportLog(c, "report.sent", "report", result.ReportID, fmt.Sprintf("Copilot report delivery for task %s via %s: %s (%d sent, %d failed)", result.TaskID, result.Channel, result.Status, result.RecipientsSent, result.RecipientsFailed))
	return result, nil
}

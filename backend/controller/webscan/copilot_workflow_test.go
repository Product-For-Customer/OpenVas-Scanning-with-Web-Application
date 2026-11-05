package webscan

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tawunchai/openvas/entity"
)

func TestValidateTargetURLForCopilot(t *testing.T) {
	for _, raw := range []string{"https://staging.example.test", "http://192.168.10.15"} {
		if err := ValidateTargetURL(raw); err != nil {
			t.Errorf("ValidateTargetURL(%q): %v", raw, err)
		}
	}
	for _, raw := range []string{"", "ftp://staging.example.test", "https://localhost", "http://127.0.0.1", "http://169.254.169.254", "http://zap:8080"} {
		if err := ValidateTargetURL(raw); err == nil {
			t.Errorf("ValidateTargetURL(%q) should fail", raw)
		}
	}
}

func TestStartWebScanSurfacesZAPFailureWithoutStartingWorker(t *testing.T) {
	oldReachable, oldLaunch := checkZAPReachable, launchWebScan
	t.Cleanup(func() { checkZAPReachable, launchWebScan = oldReachable, oldLaunch })
	started := false
	checkZAPReachable = func() error { return errors.New("ZAP offline") }
	launchWebScan = func(uint, entity.AppWebScanTarget, string) { started = true }
	_, err := StartWebScan(entity.AppWebScanTarget{ID: 9, URL: "https://staging.example.test"}, "baseline")
	if err == nil || !strings.Contains(err.Error(), "ZAP scanner is not reachable") || started {
		t.Fatalf("expected ZAP failure without worker launch, err=%v started=%t", err, started)
	}
}

func TestStartWebScanRejectsUnsafeTargetBeforeReachingZAP(t *testing.T) {
	oldReachable := checkZAPReachable
	t.Cleanup(func() { checkZAPReachable = oldReachable })
	checkedZAP := false
	checkZAPReachable = func() error { checkedZAP = true; return nil }
	_, err := StartWebScan(entity.AppWebScanTarget{ID: 9, URL: "http://127.0.0.1"}, "baseline")
	if err == nil || !strings.Contains(err.Error(), "loopback") || checkedZAP {
		t.Fatalf("unsafe target should fail before contacting ZAP, err=%v checkedZAP=%t", err, checkedZAP)
	}
}

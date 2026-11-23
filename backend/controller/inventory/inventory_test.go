package inventory

import (
	"testing"
	"time"

	"github.com/Tawunchai/openvas/entity"
)

func TestCompareVersionsAndRange(t *testing.T) {
	if CompareVersions("7.2.4", "7.2.5") >= 0 {
		t.Fatalf("expected 7.2.4 < 7.2.5")
	}
	if CompareVersions("10.5.5.5", "10.5.5.6") >= 0 {
		t.Fatalf("expected 10.5.5.5 < 10.5.5.6")
	}
	if CompareVersions("7.2.10", "7.2.4") <= 0 {
		t.Fatalf("expected 7.2.10 > 7.2.4")
	}
	if !VersionInRange("7.2.4", "", "7.2.0", "", "", "7.2.7") {
		t.Fatalf("expected 7.2.4 to be in [7.2.0, 7.2.7)")
	}
	if VersionInRange("7.2.7", "", "7.2.0", "", "", "7.2.7") {
		t.Fatalf("expected 7.2.7 to be excluded from [7.2.0, 7.2.7)")
	}
	if VersionInRange("6.4.1", "", "", "", "", "7.2.7") {
		t.Fatalf("expected 6.4.1 from different major branch not to match unbounded start for 7.2.7")
	}
}

func TestBuildAndParseCPE(t *testing.T) {
	cpe := BuildCPE23("firmware", "Fortinet", "FortiOS", "7.2.4")
	if cpe != "cpe:2.3:o:fortinet:fortios:7.2.4:*:*:*:*:*:*:*" {
		t.Fatalf("unexpected CPE: %s", cpe)
	}
	ct, v, p, ver, ok := ParseCPE(cpe)
	if !ok || ct != "firmware" || v != "fortinet" || p != "fortios" || ver != "7.2.4" {
		t.Fatalf("unexpected ParseCPE result: %v %s %s %s %v", ct, v, p, ver, ok)
	}

	norm, err := ValidateAndNormalizeCPE23("cpe:2.3:o:fortinet:fortios:7.2.4")
	if err != nil || norm != "cpe:2.3:o:fortinet:fortios:7.2.4:*:*:*:*:*:*:*" {
		t.Fatalf("expected valid normalized CPE 2.3, got %q err=%v", norm, err)
	}
	if _, err := ValidateAndNormalizeCPE23("cpe:2.3:x:fortinet:fortios:7.2.4:*:*:*:*:*:*:*"); err == nil {
		t.Fatalf("expected invalid CPE part 'x' to be rejected")
	}
	if _, err := ValidateAndNormalizeCPE23("cpe:2.3:o:*:fortios:7.2.4:*:*:*:*:*:*:*"); err == nil {
		t.Fatalf("expected wildcard vendor '*' to be rejected")
	}
	if _, err := ValidateAndNormalizeCPE23("cpe:2.3:o:fortinet:fortios:7.2.4:<script>:*:*:*:*:*:*"); err == nil {
		t.Fatalf("expected HTML/script characters in CPE to be rejected")
	}
	if err := ValidateHostIP("999.999.1.1"); err == nil {
		t.Fatalf("expected invalid IPv4 to be rejected")
	}
	if err := ValidateHostIP("10.0.99.201"); err != nil {
		t.Fatalf("expected valid IPv4 to pass: %v", err)
	}
}

func TestComputePatchUrgency(t *testing.T) {
	now := time.Now()
	kevDue := now.AddDate(0, 0, 5)

	tier, sla, due := computePatchUrgency(now, now, 9.8, 92.0, true, true, true, false, 5, &kevDue)
	if tier != entity.UrgencyImmediate || sla != 3 || due == nil || !due.Equal(kevDue) {
		t.Fatalf("expected immediate urgency with KEV due date, got tier=%s sla=%d", tier, sla)
	}

	tier2, sla2, _ := computePatchUrgency(now, now, 9.1, 82.0, false, false, false, false, 3, nil)
	if tier2 != entity.UrgencyCritical || sla2 != 7 {
		t.Fatalf("expected critical urgency (7d), got tier=%s sla=%d", tier2, sla2)
	}

	tier3, sla3, _ := computePatchUrgency(now, now, 7.5, 65.0, false, false, false, false, 3, nil)
	if tier3 != entity.UrgencyHigh || sla3 != 30 {
		t.Fatalf("expected high urgency (30d), got tier=%s sla=%d", tier3, sla3)
	}
}

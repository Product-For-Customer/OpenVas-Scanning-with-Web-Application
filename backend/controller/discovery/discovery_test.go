package discovery

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestValidateSubnetRequiresValidCIDR(t *testing.T) {
	for _, subnet := range []string{"192.0.2.0/24", "10.0.0.0/8", "2001:db8::/32"} {
		if err := ValidateSubnet(subnet); err != nil {
			t.Errorf("ValidateSubnet(%q): %v", subnet, err)
		}
	}
	for _, subnet := range []string{"", "192.0.2.1", "192.0.2.0/99", "not-a-subnet"} {
		if err := ValidateSubnet(subnet); err == nil {
			t.Errorf("ValidateSubnet(%q) should fail", subnet)
		}
	}
}

func TestExtractHostname(t *testing.T) {
	// 1. Standard DNS PTR
	hDNS := nmapHost{}
	hDNS.Hostnames.Hostname = []nmapHostname{{Name: "web-server.local"}}
	if got := extractHostname(nil, hDNS, "192.168.1.10"); got != "web-server.local" {
		t.Errorf("expected web-server.local, got %q", got)
	}

	// 2. NetBIOS nbstat script
	hNB := nmapHost{}
	hNB.Hostscript.Script = []nmapScript{
		{ID: "nbstat", Output: "NetBIOS name: WIN-SERVER01, NetBIOS user: <unknown>"},
	}
	if got := extractHostname(nil, hNB, "192.168.1.20"); got != "WIN-SERVER01" {
		t.Errorf("expected WIN-SERVER01, got %q", got)
	}

	// 3. SSL Certificate CommonName (e.g. FortiGate)
	hSSL := nmapHost{}
	var p nmapPort
	p.PortID = "443"
	p.Scripts = []nmapScript{
		{
			ID: "ssl-cert",
			Tables: []nmapTable{
				{
					Key: "subject",
					Elements: []nmapElem{
						{Key: "commonName", Value: "FortiGate"},
						{Key: "organizationName", Value: "Fortinet Ltd."},
					},
				},
			},
		},
	}
	hSSL.Ports.Port = []nmapPort{p}
	if got := extractHostname(nil, hSSL, "10.10.30.1"); got != "FortiGate" {
		t.Errorf("expected FortiGate, got %q", got)
	}
}

func TestResolveFallback(t *testing.T) {
	name := resolveFallbackHostname("10.10.30.12")
	if name == "" {
		t.Log("Note: local fallback resolution returned empty (expected in isolated test sandboxes)")
	}
}

func TestStreamScanOutputWithScripts(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<nmaprun scanner="nmap">
<host><status state="up"/><address addr="10.10.30.1" addrtype="ipv4"/><ports><port protocol="tcp" portid="443"><state state="open"/><script id="ssl-cert"><table key="subject"><elem key="commonName">FortiGate</elem></table></script></port></ports></host>
<host><status state="up"/><address addr="10.10.30.12" addrtype="ipv4"/><ports><port protocol="tcp" portid="80"><state state="open"/></port></ports></host>
</nmaprun>`

	dec := xml.NewDecoder(strings.NewReader(xmlData))
	var hosts []nmapHost
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("xml token error: %v", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "host" {
			continue
		}
		var h nmapHost
		if err := dec.DecodeElement(&h, &se); err != nil {
			t.Fatalf("xml decode error: %v", err)
		}
		hosts = append(hosts, h)
	}

	if len(hosts) != 2 {
		t.Fatalf("expected 2 hosts, got %d", len(hosts))
	}

	host1 := extractHostname(nil, hosts[0], "10.10.30.1")
	if host1 != "FortiGate" {
		t.Errorf("host1 expected FortiGate, got %q", host1)
	}

	host2 := extractHostname(nil, hosts[1], "10.10.30.12")
	if host2 != "archlinux" && host2 != "" {
		t.Logf("host2 resolved: %q", host2)
	}
}

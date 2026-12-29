package services

import (
	"strings"
	"testing"

	"go-hephaestus/internal/core/domain"
)

func TestParseFirewalldRules(t *testing.T) {
	out := `public (default, active)
  target: default
  interfaces: ens3
  services: cockpit dhcpv6-client ssh
  ports: 8838/tcp
  rich rules:
	rule family="ipv4" source address="10.20.3.0/24" port port="10051" protocol="tcp" accept
	rule family="ipv4" source address="10.20.3.0/24" port port="8081" protocol="tcp" accept`

	rules := parseFirewalldRules(out, "h1")
	byPort := map[string]domain.RemoteHostFirewallRule{}
	for _, r := range rules {
		byPort[r.PortRange] = r
	}

	for _, port := range []string{"9090", "546", "22", "8838", "10051", "8081"} {
		if _, ok := byPort[port]; !ok {
			t.Fatalf("expected imported rule for port %s, got %+v", port, byPort)
		}
	}
	if r := byPort["546"]; r.Protocol != "UDP" {
		t.Errorf("dhcpv6-client should be UDP, got %s", r.Protocol)
	}
	if r := byPort["10051"]; r.SourceIP != "10.20.3.0/24" || r.Action != "ALLOW" {
		t.Errorf("rich rule parsed wrong: %+v", r)
	}
	if r := byPort["8838"]; r.SourceIP != "0.0.0.0/0" {
		t.Errorf("port rule should have any source, got %s", r.SourceIP)
	}
}

func TestParseIptablesRules(t *testing.T) {
	out := `-P INPUT ACCEPT
-A INPUT -p tcp -m tcp --dport 22 -j ACCEPT
-A INPUT -s 10.0.0.5/32 -p udp --dport 53 -j ACCEPT
-A INPUT -p tcp --dport 25 -j DROP`

	rules := parseIptablesRules(out, "h1")
	if len(rules) != 3 {
		t.Fatalf("expected 3 rules, got %d: %+v", len(rules), rules)
	}
	if rules[0].PortRange != "22" || rules[0].Protocol != "TCP" || rules[0].Action != "ALLOW" {
		t.Errorf("ssh rule wrong: %+v", rules[0])
	}
	if rules[1].SourceIP != "10.0.0.5/32" || rules[1].Protocol != "UDP" {
		t.Errorf("dns rule wrong: %+v", rules[1])
	}
	if rules[2].Action != "DENY" {
		t.Errorf("drop rule should be DENY, got %s", rules[2].Action)
	}
}

func TestBuildFirewallMutation(t *testing.T) {
	global := domain.RemoteHostFirewallRule{Protocol: "TCP", PortRange: "443", SourceIP: "0.0.0.0/0", Action: "ALLOW"}
	cmd := buildFirewallMutation(global, true)
	if !strings.Contains(cmd, "--add-port=443/tcp") || !strings.Contains(cmd, "--reload") {
		t.Errorf("expected firewalld add-port + reload, got %q", cmd)
	}

	scoped := domain.RemoteHostFirewallRule{Protocol: "TCP", PortRange: "8081", SourceIP: "10.20.3.0/24", Action: "ALLOW"}
	cmd = buildFirewallMutation(scoped, true)
	if !strings.Contains(cmd, "--add-rich-rule=") || !strings.Contains(cmd, `source address="10.20.3.0/24"`) {
		t.Errorf("expected firewalld rich rule add, got %q", cmd)
	}
	cmd = buildFirewallMutation(scoped, false)
	if !strings.Contains(cmd, "--remove-rich-rule=") {
		t.Errorf("expected firewalld rich rule remove, got %q", cmd)
	}
}

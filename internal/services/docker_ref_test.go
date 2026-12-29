package services

import (
	"testing"

	"go-hephaestus/internal/core/domain"
)

func TestValidDockerRef(t *testing.T) {
	good := []string{
		"3f2a9c1b7d4e",
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		"sha256:0123456789abcdef",
		"library/nginx:1.25-alpine",
		"ghcr.io/honet/app@sha256:0123456789abcdef",
	}
	for _, ref := range good {
		if !validDockerRef(ref) {
			t.Errorf("validDockerRef(%q) = false, want true", ref)
		}
	}

	bad := []string{
		"",
		"-f",
		"--force",
		"a b",
		"a;b",
		"a$(id)",
		"a`id`",
		"a'b",
		"a|b",
		"..",
		"..%2f..",
		"a/../../b",
		"a\nb",
	}
	for _, ref := range bad {
		if validDockerRef(ref) {
			t.Errorf("validDockerRef(%q) = true, want false", ref)
		}
	}
}

func TestValidateFirewallRule(t *testing.T) {
	ok := []domain.RemoteHostFirewallRule{
		{Protocol: "TCP", Action: "ALLOW", PortRange: "443", SourceIP: "0.0.0.0/0"},
		{Protocol: "ALL", Action: "DENY", PortRange: "ALL", SourceIP: "ALL"},
		{Protocol: "UDP", Action: "ALLOW", PortRange: "80,443", SourceIP: "10.0.0.0/8"},
		{Protocol: "TCP", Action: "DENY", PortRange: "8000:8500", SourceIP: "203.0.113.7"},
		{Protocol: "ICMP", Action: "DENY", PortRange: "", SourceIP: ""},
	}
	for _, rule := range ok {
		if err := validateFirewallRule(rule); err != nil {
			t.Errorf("validateFirewallRule(%+v) = %v, want nil", rule, err)
		}
	}

	bad := []domain.RemoteHostFirewallRule{
		{Protocol: "TCP; id", Action: "ALLOW", PortRange: "22", SourceIP: "0.0.0.0/0"},
		{Protocol: "TCP", Action: "ALLOW;id", PortRange: "22", SourceIP: "0.0.0.0/0"},
		{Protocol: "TCP", Action: "ALLOW", PortRange: "22;id", SourceIP: "0.0.0.0/0"},
		{Protocol: "TCP", Action: "ALLOW", PortRange: "22", SourceIP: "1.2.3.4;id"},
		{Protocol: "TCP", Action: "ALLOW", PortRange: "22", SourceIP: "$(id)"},
	}
	for _, rule := range bad {
		if err := validateFirewallRule(rule); err == nil {
			t.Errorf("validateFirewallRule(%+v) = nil, want error", rule)
		}
	}
}

func TestSystemdUnitPattern(t *testing.T) {
	for _, name := range []string{"nginx", "ssh.service", "getty@tty1", "docker.socket"} {
		if !systemdUnitPattern.MatchString(name) {
			t.Errorf("systemdUnitPattern rejected %q", name)
		}
	}
	for _, name := range []string{"", "nginx;id", "a b", "x$(id)", "it's"} {
		if systemdUnitPattern.MatchString(name) {
			t.Errorf("systemdUnitPattern accepted %q", name)
		}
	}
}

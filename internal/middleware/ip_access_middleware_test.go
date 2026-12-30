package middleware

import (
	"net"
	"testing"
)

func TestParseIPRules(t *testing.T) {
	got, err := ParseIPRules([]string{" 10.0.0.5 ", "", "192.168.1.0/24", "2001:db8::1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"10.0.0.5", "192.168.1.0/24", "2001:db8::1"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("rule %d = %q, want %q", i, got[i], want[i])
		}
	}
	for _, bad := range []string{"10.0.0.300", "10.0.0.0/33", "not-an-ip", "1.2.3.4/"} {
		if _, err := ParseIPRules([]string{bad}); err == nil {
			t.Errorf("expected %q to be rejected", bad)
		}
	}
}

func TestIPRulesMatch(t *testing.T) {
	rules := []string{"10.20.3.7", "192.168.0.0/16", "2001:db8::/32"}
	cases := map[string]bool{
		"10.20.3.7":    true,
		"10.20.3.8":    false,
		"192.168.44.1": true,
		"172.16.0.1":   false,
		"2001:db8::9":  true,
		"2001:db9::9":  false,
	}
	for ip, want := range cases {
		parsed := net.ParseIP(ip)
		if parsed == nil {
			t.Fatalf("bad test ip %q", ip)
		}
		if got := IPRulesMatch(parsed, rules); got != want {
			t.Errorf("IPRulesMatch(%s) = %v, want %v", ip, got, want)
		}
	}
}

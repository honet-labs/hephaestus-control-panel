package services

import (
	"fmt"
	"strings"
	"testing"

	"go-hephaestus/internal/core/domain"
)

func TestParseWireGuardConfig(t *testing.T) {
	priv, _, err := generateWireGuardKeypair()
	if err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf(`[Interface]
Address = 10.8.0.1/24
ListenPort = 51820
PrivateKey = %s
DNS = 1.1.1.1
PostUp = iptables -A FORWARD -i %%i -j ACCEPT; iptables -t nat -A POSTROUTING -o eth0 -j MASQUERADE
PostDown = iptables -D FORWARD -i %%i -j ACCEPT

[Peer]
# laptop
PublicKey = peerpublickey=
PresharedKey = peerpsk=
AllowedIPs = 10.8.0.2/32

[Peer]
PublicKey = phonepublickey=
AllowedIPs = 0.0.0.0/0
`, priv)

	cfg := parseWireGuardConfig(raw, "wg0", &domain.RemoteHostConfig{ID: "rhc-test", Host: "10.0.0.1"})

	if cfg.Interface != "wg0" || cfg.Address != "10.8.0.1/24" || cfg.ListenPort != 51820 {
		t.Fatalf("interface not parsed: %+v", cfg)
	}
	if cfg.ServerPrivateKey != priv || cfg.ServerPublicKey == "" {
		t.Errorf("server keys not parsed/derived: priv=%q pub=%q", cfg.ServerPrivateKey, cfg.ServerPublicKey)
	}
	if !cfg.NatEnabled || cfg.NatInterface != "eth0" {
		t.Errorf("nat not detected: enabled=%v iface=%q", cfg.NatEnabled, cfg.NatInterface)
	}
	if len(cfg.Peers) != 2 {
		t.Fatalf("expected 2 peers, got %d: %+v", len(cfg.Peers), cfg.Peers)
	}
	if cfg.Peers[0].Name != "laptop" || cfg.Peers[0].Address != "10.8.0.2/32" || cfg.Peers[0].PresharedKey != "peerpsk=" {
		t.Errorf("unexpected first peer: %+v", cfg.Peers[0])
	}
	if cfg.Peers[1].Name != "peer-2" || cfg.Peers[1].AllowedIPs != "0.0.0.0/0" {
		t.Errorf("unexpected second peer: %+v", cfg.Peers[1])
	}
	if cfg.Peers[0].ID != wireGuardPeerID("peerpublickey=") {
		t.Errorf("peer id is not derived from the public key: %q", cfg.Peers[0].ID)
	}
	if cfg.Peers[0].HasPrivateKey {
		t.Errorf("imported peer must not claim a stored private key")
	}
	// Re-importing the same file keeps the ids stable, so per-peer actions resolve.
	again := parseWireGuardConfig(raw, "wg0", &domain.RemoteHostConfig{ID: "rhc-test"})
	if again.Peers[0].ID != cfg.Peers[0].ID {
		t.Errorf("peer id changed between imports: %q != %q", again.Peers[0].ID, cfg.Peers[0].ID)
	}
}

func TestValidateWireGuardPublicKey(t *testing.T) {
	_, pub, err := generateWireGuardKeypair()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateWireGuardPublicKey(pub); err != nil {
		t.Errorf("generated public key rejected: %v", err)
	}
	for _, bad := range []string{"", "not-base64", "c2hvcnQ="} {
		if err := validateWireGuardPublicKey(bad); err == nil {
			t.Errorf("expected %q to be rejected", bad)
		}
	}
}

func TestValidatePeerAddress(t *testing.T) {
	peers := []domain.WireGuardPeer{{Name: "laptop", Address: "10.20.3.7/32"}}
	ok := []struct{ in, want string }{
		{"10.20.3.45", "10.20.3.45/32"},
		{"10.20.3.45/24", "10.20.3.45/32"},
	}
	for _, tc := range ok {
		got, err := validatePeerAddress("10.20.3.1/24", peers, tc.in)
		if err != nil || got != tc.want {
			t.Errorf("validatePeerAddress(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{
		"",            // missing
		"10.20.4.5",   // outside subnet
		"10.20.3.0",   // network address
		"10.20.3.255", // broadcast
		"10.20.3.1",   // server address
		"10.20.3.7",   // already used
		"10.20.3.300", // invalid
	} {
		if _, err := validatePeerAddress("10.20.3.1/24", peers, bad); err == nil {
			t.Errorf("expected %q to be rejected", bad)
		}
	}
	if _, err := validatePeerAddress("10.8.0.1/31", nil, "10.8.0.2"); err == nil {
		t.Errorf("expected /31 subnet to be rejected")
	}
}

func TestWireGuardKeypairDerivation(t *testing.T) {
	priv, pub, err := generateWireGuardKeypair()
	if err != nil {
		t.Fatal(err)
	}
	derived, err := wireGuardPublicKey(priv)
	if err != nil {
		t.Fatalf("derive public key: %v", err)
	}
	if derived != pub {
		t.Errorf("derived public key %q != generated %q", derived, pub)
	}
}

func TestValidateWireGuardServerLimits(t *testing.T) {
	base := domain.WireGuardConfig{
		Interface: "wg0", Address: "10.8.0.1/24", ListenPort: 51820,
		Endpoint: "vpn.example.com:51820", DNS: "1.1.1.1",
	}
	if err := validateWireGuardServer(&base); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	for _, tc := range []struct {
		name string
		mtu  int
		ka   int
		ips  string
	}{
		{"mtu too small", 500, 25, ""},
		{"mtu too large", 9001, 25, ""},
		{"keepalive negative", 0, -1, ""},
		{"bad client allowed ips", 0, 25, "not-a-cidr"},
	} {
		cfg := base
		cfg.MTU, cfg.Keepalive, cfg.ClientAllowedIPs = tc.mtu, tc.ka, tc.ips
		if err := validateWireGuardServer(&cfg); err == nil {
			t.Errorf("%s: expected rejection", tc.name)
		}
	}
}

func TestRenderWireGuardConfigIncludesMTU(t *testing.T) {
	cfg := &domain.WireGuardConfig{
		Interface: "wg0", Address: "10.8.0.1/24", ListenPort: 51820,
		ServerPrivateKey: "PRIV", MTU: 1420,
	}
	out := renderWireGuardConfig(cfg)
	if !strings.Contains(out, "MTU = 1420") {
		t.Errorf("rendered config missing MTU line:\n%s", out)
	}
}

func TestNormalizeEndpoint(t *testing.T) {
	s := &WireGuardService{}
	host := &domain.RemoteHostConfig{Host: "10.20.3.1"}
	cases := []struct {
		in, want string
		port     int
	}{
		{"10.20.3.1:51820", "10.20.3.1:24998", 24998},
		{"vpn.example.com:51820", "vpn.example.com:24998", 24998},
		{"", "10.20.3.1:24998", 24998},
	}
	for _, tc := range cases {
		cfg := &domain.WireGuardConfig{Endpoint: tc.in, ListenPort: tc.port}
		if !s.normalizeEndpoint(cfg, host) {
			t.Fatalf("%q: expected a change", tc.in)
		}
		if cfg.Endpoint != tc.want {
			t.Errorf("%q: got %q, want %q", tc.in, cfg.Endpoint, tc.want)
		}
	}
	// A public endpoint on the right port is left untouched (no SSH lookup).
	cfg := &domain.WireGuardConfig{Endpoint: "203.0.113.7:24998", ListenPort: 24998}
	if s.normalizeEndpoint(cfg, host) {
		t.Errorf("public endpoint should not change")
	}
}

func TestPrivateEndpointHost(t *testing.T) {
	for ip, want := range map[string]bool{
		"10.1.2.3": true, "192.168.1.1": true, "172.16.0.1": true, "127.0.0.1": true,
		"203.0.113.7": false, "vpn.example.com": false,
	} {
		if got := privateEndpointHost(ip); got != want {
			t.Errorf("privateEndpointHost(%q) = %v, want %v", ip, got, want)
		}
	}
}

func TestWireGuardClientDNSLine(t *testing.T) {
	for _, tc := range []struct{ allowed, dns, want string }{
		{"10.20.3.0/24, fd00::/64", "1.1.1.1", ""},
		{"10.20.3.0/24, 0.0.0.0/0", "1.1.1.1", "DNS = 1.1.1.1\n"},
		{"::/0", "1.1.1.1", "DNS = 1.1.1.1\n"},
		{"0.0.0.0/0, ::/0", "", ""},
	} {
		if got := wireGuardClientDNSLine(tc.dns, tc.allowed); got != tc.want {
			t.Errorf("routes %q, DNS %q: got %q, want %q", tc.allowed, tc.dns, got, tc.want)
		}
	}
}

func TestClientAllowedIPsDefaultToVpnSubnet(t *testing.T) {
	if got := clientAllowedIPsFromAddress("10.20.3.6/24"); got != "10.20.3.0/24" {
		t.Errorf("client allowed IPs = %q, want the server subnet", got)
	}
	if got := clientAllowedIPsFromAddress("bogus"); got != "0.0.0.0/0, ::/0" {
		t.Errorf("unparsable address = %q, want full tunnel fallback", got)
	}
	// A wg-quick server file carries no client route, so the import must not
	// leave the old full-tunnel default behind.
	raw := "[Interface]\nAddress = 10.20.3.1/24\nListenPort = 24998\nPrivateKey = AAAA\n"
	cfg := parseWireGuardConfig(raw, "wg0", &domain.RemoteHostConfig{})
	if cfg.ClientAllowedIPs != "10.20.3.0/24" {
		t.Errorf("imported client allowed IPs = %q, want 10.20.3.0/24", cfg.ClientAllowedIPs)
	}
}

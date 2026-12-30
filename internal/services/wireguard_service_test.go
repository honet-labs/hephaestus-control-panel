package services

import (
	"fmt"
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

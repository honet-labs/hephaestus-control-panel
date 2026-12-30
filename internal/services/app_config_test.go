package services

import (
	"encoding/base64"
	"strings"
	"testing"

	"go-hephaestus/internal/core/domain"
)

func TestRenderHAProxyConfig(t *testing.T) {
	cfg := &domain.HAProxyConfig{
		Mode: "form",
		Backends: []domain.HAProxyBackend{{
			Name: "app", Balance: "roundrobin",
			Servers: []domain.HAProxyBackendServer{{Name: "s1", Address: "10.0.0.11:8080", Options: "check"}},
		}},
		Frontends: []domain.HAProxyFrontend{{Name: "fe_web", Bind: ":80", DefaultBackend: "app"}},
	}
	out := renderHAProxyConfig(cfg)
	for _, want := range []string{"frontend fe_web", "bind :80", "default_backend app", "backend app", "server s1 10.0.0.11:8080 check"} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered config missing %q:\n%s", want, out)
		}
	}

	raw := &domain.HAProxyConfig{Mode: "raw", Raw: "global\n    daemon"}
	if got := renderHAProxyConfig(raw); got != "global\n    daemon\n" {
		t.Errorf("raw passthrough = %q", got)
	}
}

func TestValidateHAProxyConfig(t *testing.T) {
	ok := &domain.HAProxyConfig{
		Mode:      "form",
		Backends:  []domain.HAProxyBackend{{Name: "be1", Balance: "leastconn", Servers: []domain.HAProxyBackendServer{{Name: "s1", Address: "10.0.0.5:80"}}}},
		Frontends: []domain.HAProxyFrontend{{Name: "fe1", Bind: ":80", DefaultBackend: "be1"}},
	}
	if err := validateHAProxyConfig(ok); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	bad := []*domain.HAProxyConfig{
		{Mode: "form", Backends: []domain.HAProxyBackend{{Name: "be 1"}}},
		{Mode: "form", Backends: []domain.HAProxyBackend{{Name: "be1", Servers: []domain.HAProxyBackendServer{{Name: "s", Address: "10.0.0.5"}}}}},
		{Mode: "form", Backends: []domain.HAProxyBackend{{Name: "be1"}}, Frontends: []domain.HAProxyFrontend{{Name: "fe1", Bind: ":80\nserver evil"}}},
		{Mode: "form", Backends: []domain.HAProxyBackend{{Name: "be1"}}, Frontends: []domain.HAProxyFrontend{{Name: "fe1", Bind: ":80", DefaultBackend: "missing"}}},
		{Mode: "raw", Raw: "   "},
		{Mode: "nope"},
	}
	for i, cfg := range bad {
		if err := validateHAProxyConfig(cfg); err == nil {
			t.Errorf("bad config %d accepted: %+v", i, cfg)
		}
	}
}

func TestNextFreeWireGuardAddress(t *testing.T) {
	peers := []domain.WireGuardPeer{{Address: "10.8.0.2/32"}, {Address: "10.8.0.3/32"}}
	got, err := nextFreeAddress("10.8.0.1/24", peers)
	if err != nil {
		t.Fatal(err)
	}
	if got != "10.8.0.4/32" {
		t.Errorf("nextFreeAddress = %q, want 10.8.0.4/32", got)
	}
	if _, err := nextFreeAddress("10.8.0.1/31", nil); err == nil {
		t.Errorf("expected an error when the subnet has no room")
	}
}

func TestWireGuardKeysAndSecrets(t *testing.T) {
	priv, pub, err := generateWireGuardKeypair()
	if err != nil {
		t.Fatal(err)
	}
	privRaw, err := base64.StdEncoding.DecodeString(priv)
	if err != nil || len(privRaw) != 32 {
		t.Fatalf("private key is not 32 base64 bytes: %v", err)
	}
	if priv == pub {
		t.Fatalf("public key equals private key")
	}
	psk, err := generateWireGuardPSK()
	if err != nil {
		t.Fatal(err)
	}
	pskRaw, err := base64.StdEncoding.DecodeString(psk)
	if err != nil || len(pskRaw) != 32 {
		t.Fatalf("preshared key is not 32 base64 bytes: %v", err)
	}

	secret := "WG-SECRET-VALUE"
	enc, err := encryptSecret(secret)
	if err != nil {
		t.Fatalf("encryptSecret: %v", err)
	}
	got, err := decryptSecret(enc)
	if err != nil || got != secret {
		t.Errorf("secret roundtrip = %q (err %v) want %q", got, err, secret)
	}
	if got, err := decryptSecret("not-encrypted"); err != nil || got != "not-encrypted" {
		t.Errorf("plaintext fallback = %q (err %v)", got, err)
	}
}

func TestRenderWireGuardConfig(t *testing.T) {
	cfg := &domain.WireGuardConfig{
		Interface: "wg0", Address: "10.8.0.1/24", ListenPort: 51820,
		ServerPrivateKey: "PRIV", NatEnabled: true, NatInterface: "ens3",
		Peers: []domain.WireGuardPeer{{Name: "phone", PublicKey: "PUB", PresharedKey: "PSK", AllowedIPs: "10.8.0.2/32"}},
	}
	out := renderWireGuardConfig(cfg)
	for _, want := range []string{"Address = 10.8.0.1/24", "ListenPort = 51820", "PrivateKey = PRIV", "POSTROUTING -o ens3", "# phone", "PublicKey = PUB", "PresharedKey = PSK", "AllowedIPs = 10.8.0.2/32"} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered wireguard config missing %q:\n%s", want, out)
		}
	}
}

func TestValidateAllowedIPsRejectsInjection(t *testing.T) {
	if err := validateAllowedIPs("10.0.0.0/24, 192.168.1.0/24"); err != nil {
		t.Fatalf("valid list rejected: %v", err)
	}
	for _, bad := range []string{"", "10.0.0.1", "10.0.0.0/24\nPostUp = evil", "10.0.0.0/24, evil"} {
		if err := validateAllowedIPs(bad); err == nil {
			t.Errorf("bad allowed IP list accepted: %q", bad)
		}
	}
}

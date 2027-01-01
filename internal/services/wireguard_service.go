package services

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"
	"go-hephaestus/internal/repository"
)

var (
	wireguardNamePattern  = regexp.MustCompile(`^[A-Za-z0-9_. -]{1,40}$`)
	wireguardIfacePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,15}$`)
	wireguardDNSPattern   = regexp.MustCompile(`^[A-Za-z0-9.,: _-]*$`)
	errWireGuardNoConfig  = errors.New("no wireguard config found")
)

type WireGuardService struct {
	hosts      *repository.SSHConnectionRepository
	sshService *SSHService
}

func NewWireGuardService(hosts *repository.SSHConnectionRepository, sshService *SSHService) *WireGuardService {
	return &WireGuardService{hosts: hosts, sshService: sshService}
}

// Persistence shape: secrets are encrypted with the app key before they reach the DB.
type wireGuardStored struct {
	Interface        string                `json:"interface"`
	Address          string                `json:"address"`
	ListenPort       int                   `json:"listenPort"`
	Endpoint         string                `json:"endpoint"`
	DNS              string                `json:"dns"`
	NatEnabled       bool                  `json:"natEnabled"`
	NatInterface     string                `json:"natInterface"`
	MTU              int                   `json:"mtu"`
	ClientAllowedIPs string                `json:"clientAllowedIps"`
	Keepalive        int                   `json:"keepalive"`
	ServerPrivateKey string                `json:"serverPrivateKey"`
	ServerPublicKey  string                `json:"serverPublicKey"`
	Peers            []wireGuardPeerStored `json:"peers"`
}

type wireGuardPeerStored struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	PublicKey    string    `json:"publicKey"`
	PrivateKey   string    `json:"privateKey"`
	PresharedKey string    `json:"presharedKey"`
	Address      string    `json:"address"`
	AllowedIPs   string    `json:"allowedIps"`
	CreatedAt    time.Time `json:"createdAt"`
}

func generateWireGuardKeypair() (privB64, pubB64 string, err error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(priv.Bytes()), base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

func generateWireGuardPSK() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}

// wireGuardPeerID derives a stable peer id from its public key. Imports of the
// same server config then keep the same ids, so per-peer actions still resolve.
func wireGuardPeerID(publicKey string) string {
	sum := sha256.Sum256([]byte(publicKey))
	return "wgp-" + hex.EncodeToString(sum[:8])
}

// validateWireGuardPublicKey accepts a base64 32-byte X25519 key (also used
// for preshared keys, which share the same wire format).
func validateWireGuardPublicKey(value string) error {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(raw) != 32 {
		return fmt.Errorf("key must be a base64 encoded 32-byte WireGuard key")
	}
	return nil
}

func encryptSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	enc, err := config.EncryptText(plain)
	if err != nil {
		return "", fmt.Errorf("encrypt secret: %w", err)
	}
	return enc, nil
}

func decryptSecret(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	plain, err := config.DecryptText(value)
	if err != nil {
		return "", fmt.Errorf("decrypt secret (check APP_ENCRYPTION_KEY): %w", err)
	}
	return plain, nil
}

// publicIP asks the host itself for its public address. It is only called when
// the stored endpoint points at a private address, so hosts with a public
// endpoint never pay this round trip.
func (s *WireGuardService) publicIP(hostCfg *domain.RemoteHostConfig) string {
	const cmd = "curl -fsS --max-time 5 https://api.ipify.org 2>/dev/null || curl -fsS --max-time 5 https://ifconfig.me/ip 2>/dev/null"
	out, _, _, err := s.sshService.ExecuteCommand(hostCfg, cmd)
	if err != nil {
		return ""
	}
	ip := strings.TrimSpace(out)
	if net.ParseIP(ip) == nil {
		return ""
	}
	return ip
}

func privateEndpointHost(host string) bool {
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false // a hostname is intentional, keep it
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
}

// normalizeEndpoint keeps the client endpoint usable: the public address of
// the server and the port WireGuard actually listens on. The SSH connection
// host is often a private IP and the listen port can differ from 51820.
func (s *WireGuardService) normalizeEndpoint(cfg *domain.WireGuardConfig, hostCfg *domain.RemoteHostConfig) bool {
	host, port, err := net.SplitHostPort(cfg.Endpoint)
	if err != nil {
		host, port = "", ""
	}
	wantPort := strconv.Itoa(cfg.ListenPort)
	needsIP := host == "" || privateEndpointHost(host)
	needsPort := cfg.ListenPort > 0 && port != wantPort
	if !needsIP && !needsPort {
		return false
	}
	if needsIP {
		if pub := s.publicIP(hostCfg); pub != "" {
			host = pub
		} else if host == "" {
			host = hostCfg.Host
		}
	}
	if cfg.ListenPort > 0 {
		port = wantPort
	}
	if host == "" || port == "" {
		return false
	}
	cfg.Endpoint = net.JoinHostPort(host, port)
	return true
}

func defaultWireGuardConfig(hostCfg *domain.RemoteHostConfig) *domain.WireGuardConfig {
	endpoint := hostCfg.Host
	if hostCfg.Port != 0 && hostCfg.Port != 22 {
		endpoint = hostCfg.Host
	}
	cfg := &domain.WireGuardConfig{
		HostID:       hostCfg.ID,
		Interface:    "wg0",
		Address:      "10.8.0.1/24",
		ListenPort:   51820,
		Endpoint:     fmt.Sprintf("%s:51820", endpoint),
		DNS:          "1.1.1.1",
		NatInterface: "eth0",
		Keepalive:    25,
	}
	cfg.ClientAllowedIPs = clientAllowedIPsFromAddress(cfg.Address)
	return cfg
}

// clientAllowedIPsFromAddress defaults a client config to the VPN subnet only,
// so joining the VPN is not the same as routing all internet traffic through it.
// A full tunnel (0.0.0.0/0, ::/0) has to be typed in explicitly.
func clientAllowedIPsFromAddress(address string) string {
	_, ipnet, err := net.ParseCIDR(strings.TrimSpace(address))
	if err != nil {
		return "0.0.0.0/0, ::/0"
	}
	return ipnet.String()
}

// importWireGuardConfig reads the running /etc/wireguard/<iface>.conf when the
// panel has no saved config yet, so an existing VPN shows up instead of defaults.
func (s *WireGuardService) importWireGuardConfig(ctx context.Context, hostCfg *domain.RemoteHostConfig) (*domain.WireGuardConfig, string, error) {
	lsOut, err := runElevatedCommand(s.sshService, hostCfg, "ls -1 /etc/wireguard/*.conf 2>/dev/null | head -n 1")
	if err != nil {
		return nil, "", err
	}
	path := strings.TrimSpace(lsOut)
	if path == "" {
		return nil, "", errWireGuardNoConfig
	}
	base := path[strings.LastIndex(path, "/")+1:]
	iface := strings.TrimSuffix(base, ".conf")
	if !wireguardIfacePattern.MatchString(iface) {
		return nil, "", fmt.Errorf("unsupported interface file %q", base)
	}
	content, err := runElevatedCommand(s.sshService, hostCfg, "cat "+shellQuote(path))
	if err != nil {
		return nil, iface, err
	}
	cfg := parseWireGuardConfig(content, iface, hostCfg)
	s.normalizeEndpoint(cfg, hostCfg)
	return cfg, iface, nil
}

// parseWireGuardConfig parses a wg-quick config into the panel model. Secrets stay
// in memory only; the caller decides whether to adopt the config.
func parseWireGuardConfig(raw, iface string, hostCfg *domain.RemoteHostConfig) *domain.WireGuardConfig {
	cfg := defaultWireGuardConfig(hostCfg)
	cfg.Interface = iface
	cfg.Address = ""
	cfg.ListenPort = 0
	cfg.ServerPrivateKey = ""
	cfg.ServerPublicKey = ""
	cfg.Peers = nil

	section := ""
	var peer *domain.WireGuardPeer
	peerCount := 0
	flush := func() {
		if peer == nil {
			return
		}
		peerCount++
		if peer.ID == "" && peer.PublicKey != "" {
			peer.ID = wireGuardPeerID(peer.PublicKey)
		}
		if peer.ID == "" {
			peer.ID = fmt.Sprintf("wgp-import-%d-%d", time.Now().UnixNano(), peerCount)
		}
		if peer.Name == "" {
			peer.Name = fmt.Sprintf("peer-%d", peerCount)
		}
		if peer.Address == "" {
			peer.Address = peerAddressFromAllowedIPs(peer.AllowedIPs)
		}
		if peer.AllowedIPs == "" {
			peer.AllowedIPs = peer.Address
		}
		cfg.Peers = append(cfg.Peers, *peer)
		peer = nil
	}

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if section == "peer" && peer != nil && peer.Name == "" {
				peer.Name = strings.TrimSpace(strings.TrimPrefix(line, "#"))
			}
			continue
		}
		if strings.HasPrefix(line, "[") {
			flush()
			switch strings.ToLower(strings.Trim(line, "[] ")) {
			case "interface":
				section = "interface"
			case "peer":
				section = "peer"
				peer = &domain.WireGuardPeer{}
			}
			continue
		}
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		val := strings.TrimSpace(line[idx+1:])
		switch section {
		case "interface":
			switch key {
			case "address":
				cfg.Address = firstCSV(val)
			case "listenport":
				cfg.ListenPort, _ = strconv.Atoi(val)
			case "mtu":
				cfg.MTU, _ = strconv.Atoi(val)
			case "persistentkeepalive":
				cfg.Keepalive, _ = strconv.Atoi(val)
			case "privatekey":
				cfg.ServerPrivateKey = val
			case "dns":
				cfg.DNS = val
			case "postup":
				if strings.Contains(strings.ToLower(val), "masquerade") {
					cfg.NatEnabled = true
					if iface := natInterfaceFromPostUp(val); iface != "" {
						cfg.NatInterface = iface
					}
				}
			}
		case "peer":
			if peer == nil {
				continue
			}
			switch key {
			case "publickey":
				peer.PublicKey = val
			case "presharedkey":
				peer.PresharedKey = val
			case "allowedips":
				peer.AllowedIPs = val
			}
		}
	}
	flush()

	if cfg.ServerPrivateKey != "" {
		if pub, err := wireGuardPublicKey(cfg.ServerPrivateKey); err == nil {
			cfg.ServerPublicKey = pub
		}
	}
	if cfg.ListenPort == 0 {
		cfg.ListenPort = 51820
	}
	if cfg.Address == "" {
		cfg.Address = "10.8.0.1/24"
	}
	// wg-quick server files have no client-route setting, so derive it from the
	// imported server address instead of inheriting the old full-tunnel default.
	cfg.ClientAllowedIPs = clientAllowedIPsFromAddress(cfg.Address)
	return cfg
}

func wireGuardPublicKey(privateB64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(privateB64))
	if err != nil {
		return "", err
	}
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

func firstCSV(value string) string {
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			return part
		}
	}
	return ""
}

func peerAddressFromAllowedIPs(value string) string {
	first := ""
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if first == "" {
			first = part
		}
		if part == "0.0.0.0/0" || part == "::/0" {
			continue
		}
		if _, _, err := net.ParseCIDR(part); err == nil {
			return part
		}
	}
	return first
}

var wireGuardNatIface = regexp.MustCompile(`-o\s+(\S+)`)

func natInterfaceFromPostUp(value string) string {
	if m := wireGuardNatIface.FindStringSubmatch(value); len(m) > 1 {
		return strings.Trim(m[1], `"'`)
	}
	return ""
}

func (s *WireGuardService) load(ctx context.Context, hostID string) (*domain.WireGuardConfig, *wireGuardStored, *domain.RemoteHostConfig, error) {
	hostCfg, err := s.hosts.GetRawByID(ctx, hostID)
	if err != nil {
		return nil, nil, nil, err
	}
	if hostCfg == nil {
		return nil, nil, nil, fmt.Errorf("remote host '%s' not found", hostID)
	}

	stored := &wireGuardStored{}
	pool, err := database.GetPool()
	if err != nil {
		return nil, nil, nil, err
	}
	var raw json.RawMessage
	err = pool.QueryRow(ctx, `SELECT config FROM wireguard_configs WHERE host_id = $1`, hostID).Scan(&raw)
	if err == nil {
		if err := json.Unmarshal(raw, stored); err != nil {
			return nil, nil, nil, fmt.Errorf("stored WireGuard config is invalid: %w", err)
		}
	}

	cfg := &domain.WireGuardConfig{
		HostID:           hostID,
		Interface:        stored.Interface,
		Address:          stored.Address,
		ListenPort:       stored.ListenPort,
		Endpoint:         stored.Endpoint,
		DNS:              stored.DNS,
		NatEnabled:       stored.NatEnabled,
		NatInterface:     stored.NatInterface,
		MTU:              stored.MTU,
		ClientAllowedIPs: stored.ClientAllowedIPs,
		Keepalive:        stored.Keepalive,
		ServerPublicKey:  stored.ServerPublicKey,
		ServerPrivateKey: "",
	}
	if cfg.ServerPrivateKey, err = decryptSecret(stored.ServerPrivateKey); err != nil {
		return nil, nil, nil, err
	}
	if cfg.Interface == "" {
		def := defaultWireGuardConfig(hostCfg)
		cfg.Interface, cfg.Address, cfg.ListenPort = def.Interface, def.Address, def.ListenPort
		cfg.Endpoint, cfg.DNS, cfg.NatInterface = def.Endpoint, def.DNS, def.NatInterface
	}
	for _, p := range stored.Peers {
		private, err := decryptSecret(p.PrivateKey)
		if err != nil {
			return nil, nil, nil, err
		}
		psk, err := decryptSecret(p.PresharedKey)
		if err != nil {
			return nil, nil, nil, err
		}
		cfg.Peers = append(cfg.Peers, domain.WireGuardPeer{
			ID:            p.ID,
			Name:          p.Name,
			PublicKey:     p.PublicKey,
			PrivateKey:    private,
			PresharedKey:  psk,
			Address:       p.Address,
			AllowedIPs:    p.AllowedIPs,
			CreatedAt:     p.CreatedAt,
			HasPrivateKey: private != "",
		})
	}
	return cfg, stored, hostCfg, nil
}

func (s *WireGuardService) save(ctx context.Context, cfg *domain.WireGuardConfig, userID int) error {
	stored := wireGuardStored{
		Interface:        cfg.Interface,
		Address:          cfg.Address,
		ListenPort:       cfg.ListenPort,
		Endpoint:         cfg.Endpoint,
		DNS:              cfg.DNS,
		NatEnabled:       cfg.NatEnabled,
		NatInterface:     cfg.NatInterface,
		MTU:              cfg.MTU,
		ClientAllowedIPs: cfg.ClientAllowedIPs,
		Keepalive:        cfg.Keepalive,
		ServerPublicKey:  cfg.ServerPublicKey,
	}
	var err error
	if stored.ServerPrivateKey, err = encryptSecret(cfg.ServerPrivateKey); err != nil {
		return err
	}
	for _, p := range cfg.Peers {
		priv, err := encryptSecret(p.PrivateKey)
		if err != nil {
			return err
		}
		psk, err := encryptSecret(p.PresharedKey)
		if err != nil {
			return err
		}
		stored.Peers = append(stored.Peers, wireGuardPeerStored{
			ID:           p.ID,
			Name:         p.Name,
			PublicKey:    p.PublicKey,
			PrivateKey:   priv,
			PresharedKey: psk,
			Address:      p.Address,
			AllowedIPs:   p.AllowedIPs,
			CreatedAt:    p.CreatedAt,
		})
	}
	payload, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO wireguard_configs (host_id, config, updated_by, updated_at)
		VALUES ($1, $2, NULLIF($3, 0), NOW())
		ON CONFLICT (host_id) DO UPDATE
		SET config = EXCLUDED.config, updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		cfg.HostID, payload, userID)
	if err != nil {
		return err
	}
	cfg.UpdatedAt = time.Now()
	return nil
}

// validateAllowedIPs accepts a comma separated CIDR list only, so a peer value
// can never smuggle a new line or a directive into the rendered config.
func validateAllowedIPs(value string) error {
	parts := strings.Split(value, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return fmt.Errorf("allowed IPs must be a comma separated CIDR list")
		}
		if _, _, err := net.ParseCIDR(part); err != nil {
			return fmt.Errorf("invalid allowed IP %q", part)
		}
	}
	if len(parts) == 0 {
		return fmt.Errorf("allowed IPs must be a comma separated CIDR list")
	}
	return nil
}

func validateWireGuardServer(cfg *domain.WireGuardConfig) error {
	if !wireguardIfacePattern.MatchString(cfg.Interface) {
		return fmt.Errorf("invalid interface name %q", cfg.Interface)
	}
	if _, _, err := net.ParseCIDR(cfg.Address); err != nil {
		return fmt.Errorf("server address must be a CIDR such as 10.8.0.1/24")
	}
	if cfg.ListenPort < 1 || cfg.ListenPort > 65535 {
		return fmt.Errorf("listen port must be between 1 and 65535")
	}
	if cfg.Endpoint != "" {
		if _, _, err := net.SplitHostPort(cfg.Endpoint); err != nil {
			return fmt.Errorf("endpoint must be host:port, for example vpn.example.com:51820")
		}
	}
	if !wireguardDNSPattern.MatchString(cfg.DNS) {
		return fmt.Errorf("invalid DNS value")
	}
	if cfg.NatEnabled && !wireguardIfacePattern.MatchString(cfg.NatInterface) {
		return fmt.Errorf("invalid NAT interface name")
	}
	if cfg.MTU != 0 && (cfg.MTU < 576 || cfg.MTU > 9000) {
		return fmt.Errorf("MTU must be between 576 and 9000, or 0 for the interface default")
	}
	if cfg.Keepalive < 0 || cfg.Keepalive > 65535 {
		return fmt.Errorf("persistent keepalive must be between 0 and 65535 seconds")
	}
	if cfg.ClientAllowedIPs != "" {
		if err := validateAllowedIPs(cfg.ClientAllowedIPs); err != nil {
			return fmt.Errorf("client allowed IPs: %w", err)
		}
	}
	for _, p := range cfg.Peers {
		if _, _, err := net.ParseCIDR(p.Address); err != nil {
			return fmt.Errorf("peer %q address must be a CIDR", p.Name)
		}
		if err := validateAllowedIPs(p.AllowedIPs); err != nil {
			return fmt.Errorf("peer %q: %w", p.Name, err)
		}
	}
	return nil
}

// loadOrImport returns the saved config, adopting the live /etc/wireguard file
// on first use. Read and write paths share it so a host that already runs
// WireGuard never shows an empty config in one request and peers in another.
func (s *WireGuardService) loadOrImport(ctx context.Context, hostID string) (*domain.WireGuardConfig, *wireGuardStored, *domain.RemoteHostConfig, error) {
	cfg, stored, hostCfg, err := s.load(ctx, hostID)
	if err != nil {
		return nil, nil, nil, err
	}
	if stored.Interface != "" {
		// Older imports kept the SSH host (often 10.x) and port 51820 even when
		// the server listened elsewhere; fix it once and persist the result.
		if s.normalizeEndpoint(cfg, hostCfg) {
			_ = s.save(ctx, cfg, 0)
		}
		return cfg, stored, hostCfg, nil
	}
	imported, _, importErr := s.importWireGuardConfig(ctx, hostCfg)
	switch {
	case importErr == nil && imported != nil:
		cfg = imported
		if err := s.save(ctx, cfg, 0); err != nil {
			cfg.StatusMessage = "could not persist the imported WireGuard config: " + err.Error()
		}
	case importErr != nil && !errors.Is(importErr, errWireGuardNoConfig):
		cfg.StatusMessage = "could not import existing WireGuard config: " + importErr.Error()
	}
	return cfg, stored, hostCfg, nil
}

// Get returns the saved config with live interface and peer state from the host.
func (s *WireGuardService) Get(ctx context.Context, hostID string) (*domain.WireGuardConfig, error) {
	cfg, _, hostCfg, err := s.loadOrImport(ctx, hostID)
	if err != nil {
		return nil, err
	}

	for i := range cfg.Peers {
		if list, err := s.ListClientConfigs(ctx, hostID, cfg.Peers[i].ID); err == nil {
			cfg.Peers[i].ClientConfigs = list
		}
	}

	live, liveErr := s.livePeers(ctx, hostCfg, cfg.Interface)
	if liveErr != nil {
		cfg.StatusMessage = liveErr.Error()
	} else {
		cfg.Active = live.active
		cfg.Installed = live.installed
		for i := range cfg.Peers {
			if state, ok := live.peers[cfg.Peers[i].PublicKey]; ok {
				cfg.Peers[i].Endpoint = state.endpoint
				cfg.Peers[i].LatestHandshake = state.latestHandshake
				cfg.Peers[i].TransferRx = state.rx
				cfg.Peers[i].TransferTx = state.tx
				cfg.Peers[i].Connected = state.latestHandshake > 0 && time.Now().Unix()-state.latestHandshake < 180
			}
		}
	}
	return cfg, nil
}

type livePeerState struct {
	endpoint        string
	latestHandshake int64
	rx              int64
	tx              int64
}

type liveState struct {
	installed bool
	active    bool
	peers     map[string]livePeerState
}

func (s *WireGuardService) livePeers(ctx context.Context, hostCfg *domain.RemoteHostConfig, iface string) (liveState, error) {
	state := liveState{peers: map[string]livePeerState{}}
	if !wireguardIfacePattern.MatchString(iface) {
		return state, fmt.Errorf("invalid interface name")
	}
	cmd := fmt.Sprintf("command -v wg >/dev/null 2>&1 && echo INSTALLED; ip link show %s >/dev/null 2>&1 && echo ACTIVE; _run_sudo wg show %s dump 2>/dev/null", shellQuote(iface), shellQuote(iface))
	stdout, _, _, err := s.sshService.ExecuteElevatedCommand(hostCfg, cmd)
	if err != nil {
		return state, fmt.Errorf("failed to query WireGuard: %w", err)
	}
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "INSTALLED":
			state.installed = true
		case line == "ACTIVE":
			state.active = true
		case strings.Contains(line, "\t"):
			fields := strings.Split(line, "\t")
			if len(fields) < 8 {
				continue
			}
			hs, _ := strconv.ParseInt(fields[4], 10, 64)
			rx, _ := strconv.ParseInt(fields[5], 10, 64)
			tx, _ := strconv.ParseInt(fields[6], 10, 64)
			state.peers[strings.TrimSpace(fields[0])] = livePeerState{
				endpoint:        strings.TrimSpace(fields[2]),
				latestHandshake: hs,
				rx:              rx,
				tx:              tx,
			}
		}
	}
	return state, nil
}

func (s *WireGuardService) SaveServer(ctx context.Context, hostID string, req domain.WireGuardConfig, userID int) (*domain.WireGuardConfig, error) {
	cfg, _, _, err := s.load(ctx, hostID)
	if err != nil {
		return nil, err
	}

	ifaceChanged := req.Interface != "" && req.Interface != cfg.Interface
	cfg.Interface = req.Interface
	cfg.Address = strings.TrimSpace(req.Address)
	cfg.ListenPort = req.ListenPort
	cfg.Endpoint = strings.TrimSpace(req.Endpoint)
	cfg.DNS = strings.TrimSpace(req.DNS)
	cfg.NatEnabled = req.NatEnabled
	cfg.NatInterface = strings.TrimSpace(req.NatInterface)
	if cfg.NatInterface == "" {
		cfg.NatInterface = "eth0"
	}
	cfg.MTU = req.MTU
	cfg.ClientAllowedIPs = strings.TrimSpace(req.ClientAllowedIPs)
	if cfg.ClientAllowedIPs == "" {
		cfg.ClientAllowedIPs = clientAllowedIPsFromAddress(cfg.Address)
	}
	cfg.Keepalive = req.Keepalive
	if ifaceChanged && len(cfg.Peers) > 0 {
		return nil, fmt.Errorf("cannot rename the interface while peers exist; remove peers first")
	}

	if cfg.ServerPrivateKey == "" {
		priv, pub, err := generateWireGuardKeypair()
		if err != nil {
			return nil, fmt.Errorf("failed to generate server keys: %w", err)
		}
		cfg.ServerPrivateKey = priv
		cfg.ServerPublicKey = pub
	}
	if err := validateWireGuardServer(cfg); err != nil {
		return nil, err
	}
	if err := s.save(ctx, cfg, userID); err != nil {
		return nil, err
	}
	return s.Get(ctx, hostID)
}

// nextFreeAddress picks the first unused /32 host in the server subnet.
func nextFreeAddress(serverAddress string, peers []domain.WireGuardPeer) (string, error) {
	ip, ipnet, err := net.ParseCIDR(serverAddress)
	if err != nil {
		return "", fmt.Errorf("server address is not a CIDR")
	}
	// Always allocate from the IPv4 view; /32 peers inside an IPv4 subnet.
	base := ip.To4()
	if base == nil {
		return "", fmt.Errorf("server address must be IPv4 for automatic peer addressing")
	}
	used := map[string]bool{base.String(): true}
	for _, p := range peers {
		if pip, _, err := net.ParseCIDR(p.Address); err == nil {
			used[pip.String()] = true
		}
	}
	for host := 2; host < 65534; host++ {
		candidate := make(net.IP, len(base))
		copy(candidate, base)
		candidate[3] = byte(host)
		if !ipnet.Contains(candidate) {
			break
		}
		if !used[candidate.String()] {
			return fmt.Sprintf("%s/32", candidate.String()), nil
		}
	}
	return "", fmt.Errorf("no free address left in %s", ipnet.String())
}

// validatePeerAddress normalizes a peer address to /32 and checks it is a free
// host inside the server subnet, following the reference provisioning script:
// no network/broadcast address, no server address, no duplicate.
func validatePeerAddress(serverAddress string, peers []domain.WireGuardPeer, address string) (string, error) {
	serverIP, ipnet, err := net.ParseCIDR(strings.TrimSpace(serverAddress))
	if err != nil || ipnet.IP.To4() == nil {
		return "", fmt.Errorf("server address must be an IPv4 CIDR before adding peers")
	}
	if ones, _ := ipnet.Mask.Size(); ones > 30 {
		return "", fmt.Errorf("server subnet %s is too small for client addresses", ipnet.String())
	}
	address = strings.TrimSpace(address)
	if address == "" {
		return "", fmt.Errorf("address is required")
	}
	if !strings.Contains(address, "/") {
		ones, _ := ipnet.Mask.Size()
		address = fmt.Sprintf("%s/%d", address, ones)
	}
	pip, _, err := net.ParseCIDR(address)
	if err != nil || pip.To4() == nil {
		return "", fmt.Errorf("peer address must be an IPv4 address or CIDR such as 10.8.0.2/32")
	}
	host := pip.To4()
	base := ipnet.IP.To4()
	bcast := make(net.IP, 4)
	for i := 0; i < 4; i++ {
		bcast[i] = base[i] | ^ipnet.Mask[i]
	}
	switch {
	case !ipnet.Contains(host):
		return "", fmt.Errorf("peer address %s is outside the server subnet %s", host, ipnet.String())
	case host.Equal(base):
		return "", fmt.Errorf("peer address %s is the subnet network address", host)
	case host.Equal(bcast):
		return "", fmt.Errorf("peer address %s is the subnet broadcast address", host)
	case host.Equal(serverIP.To4()):
		return "", fmt.Errorf("peer address %s is already used by the server", host)
	}
	for _, p := range peers {
		if existing, _, err := net.ParseCIDR(p.Address); err == nil && existing.Equal(host) {
			return "", fmt.Errorf("peer address %s is already used by %q", host, p.Name)
		}
	}
	return host.String() + "/32", nil
}

// AddPeerRequest carries the add-peer form. PSKMode is none, generate or
// existing; PresharedKey is only read for existing.
type AddPeerRequest struct {
	Name         string
	Address      string
	AllowedIPs   string
	PublicKey    string
	PrivateKey   string
	PresharedKey string
	PSKMode      string
}

func (s *WireGuardService) AddPeer(ctx context.Context, hostID string, req AddPeerRequest, userID int) (*domain.WireGuardPeer, error) {
	name := strings.TrimSpace(req.Name)
	if !wireguardNamePattern.MatchString(name) {
		return nil, fmt.Errorf("invalid peer name")
	}
	cfg, _, _, err := s.load(ctx, hostID)
	if err != nil {
		return nil, err
	}
	if cfg.ServerPrivateKey == "" {
		// Keys are generated on first use so adding a peer never depends on
		// clicking Save server first.
		priv, pub, err := generateWireGuardKeypair()
		if err != nil {
			return nil, fmt.Errorf("failed to generate server keys: %w", err)
		}
		cfg.ServerPrivateKey = priv
		cfg.ServerPublicKey = pub
	} else if cfg.ServerPublicKey == "" {
		if pub, err := wireGuardPublicKey(cfg.ServerPrivateKey); err == nil {
			cfg.ServerPublicKey = pub
		}
	}
	address := strings.TrimSpace(req.Address)
	if address == "" {
		address, err = nextFreeAddress(cfg.Address, cfg.Peers)
		if err != nil {
			return nil, err
		}
	} else {
		address, err = validatePeerAddress(cfg.Address, cfg.Peers, address)
		if err != nil {
			return nil, err
		}
	}
	allowedIPs := strings.TrimSpace(req.AllowedIPs)
	if allowedIPs == "" {
		allowedIPs = address
	}
	if err := validateAllowedIPs(allowedIPs); err != nil {
		return nil, err
	}

	publicKey := strings.TrimSpace(req.PublicKey)
	privateKey := strings.TrimSpace(req.PrivateKey)
	var priv string
	switch {
	case privateKey != "":
		// Callers may paste a full client keypair or only the private key; the
		// public half is always derived here so the pair cannot drift.
		if err := validateWireGuardPublicKey(privateKey); err != nil {
			return nil, fmt.Errorf("client private key: %w", err)
		}
		derived, err := wireGuardPublicKey(privateKey)
		if err != nil {
			return nil, fmt.Errorf("client private key: %w", err)
		}
		if publicKey != "" && publicKey != derived {
			return nil, fmt.Errorf("client public key does not match the supplied private key")
		}
		if derived == cfg.ServerPublicKey {
			return nil, fmt.Errorf("client public key must differ from the server public key")
		}
		priv, publicKey = privateKey, derived
	case publicKey != "":
		if err := validateWireGuardPublicKey(publicKey); err != nil {
			return nil, err
		}
		if publicKey == cfg.ServerPublicKey {
			return nil, fmt.Errorf("client public key must differ from the server public key")
		}
	default:
		priv, publicKey, err = generateWireGuardKeypair()
		if err != nil {
			return nil, fmt.Errorf("failed to generate peer keys: %w", err)
		}
	}
	psk := ""
	switch req.PSKMode {
	case "", "none":
	case "generate":
		psk, err = generateWireGuardPSK()
		if err != nil {
			return nil, fmt.Errorf("failed to generate preshared key: %w", err)
		}
	case "existing":
		psk = strings.TrimSpace(req.PresharedKey)
		if psk == "" {
			return nil, fmt.Errorf("a preshared key is required when using an existing key")
		}
		if err := validateWireGuardPublicKey(psk); err != nil {
			return nil, fmt.Errorf("preshared key: %w", err)
		}
	default:
		return nil, fmt.Errorf("unknown preshared key mode %q", req.PSKMode)
	}
	for _, existing := range cfg.Peers {
		if existing.PublicKey == publicKey {
			return nil, fmt.Errorf("a peer with this public key already exists")
		}
		if existing.Name == name {
			return nil, fmt.Errorf("a peer named %q already exists", name)
		}
	}

	peer := domain.WireGuardPeer{
		ID:            wireGuardPeerID(publicKey),
		Name:          name,
		PublicKey:     publicKey,
		PrivateKey:    priv,
		PresharedKey:  psk,
		Address:       address,
		AllowedIPs:    allowedIPs,
		CreatedAt:     time.Now(),
		HasPrivateKey: priv != "",
	}
	cfg.Peers = append(cfg.Peers, peer)
	if err := s.save(ctx, cfg, userID); err != nil {
		return nil, err
	}
	_, _ = s.SyncLive(ctx, hostID, userID)
	peer.PrivateKey, peer.PresharedKey = "", ""
	return &peer, nil
}

// SyncLive pushes the saved config to a running interface so a new peer is
// usable without a manual Apply. It is a no-op when the interface is down,
// because starting a VPN the operator has not brought up is surprising.
func (s *WireGuardService) SyncLive(ctx context.Context, hostID string, userID int) (string, error) {
	cfg, _, hostCfg, err := s.load(ctx, hostID)
	if err != nil {
		return "", err
	}
	live, err := s.livePeers(ctx, hostCfg, cfg.Interface)
	if err != nil || !live.installed || !live.active {
		return "", nil
	}
	out, err := s.Apply(ctx, hostID, userID)
	if err != nil {
		return out, fmt.Errorf("saved, but the live interface was not updated: %w", err)
	}
	return "Live interface updated.", nil
}

// UpdatePeerRequest edits the mutable fields of an existing peer. Keys are not
// editable: changing them creates a different peer, so remove and re-add.
type UpdatePeerRequest struct {
	Name       string
	Address    string
	AllowedIPs string
}

func (s *WireGuardService) UpdatePeer(ctx context.Context, hostID, peerID string, req UpdatePeerRequest, userID int) (*domain.WireGuardPeer, error) {
	cfg, _, _, err := s.loadOrImport(ctx, hostID)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i := range cfg.Peers {
		if cfg.Peers[i].ID == peerID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("peer not found")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("a peer name is required")
	}
	others := make([]domain.WireGuardPeer, 0, len(cfg.Peers)-1)
	for i := range cfg.Peers {
		if i == idx {
			continue
		}
		if cfg.Peers[i].Name == name {
			return nil, fmt.Errorf("a peer named %q already exists", name)
		}
		others = append(others, cfg.Peers[i])
	}

	peer := cfg.Peers[idx]
	address := strings.TrimSpace(req.Address)
	if address == "" {
		address = peer.Address
	}
	if address != peer.Address {
		address, err = validatePeerAddress(cfg.Address, others, address)
		if err != nil {
			return nil, err
		}
	}
	allowedIPs := strings.TrimSpace(req.AllowedIPs)
	if allowedIPs == "" {
		allowedIPs = peer.AllowedIPs
	}
	if allowedIPs == "" {
		allowedIPs = address
	}
	if err := validateAllowedIPs(allowedIPs); err != nil {
		return nil, fmt.Errorf("peer %q: %w", name, err)
	}

	cfg.Peers[idx].Name = name
	cfg.Peers[idx].Address = address
	cfg.Peers[idx].AllowedIPs = allowedIPs
	if err := s.save(ctx, cfg, userID); err != nil {
		return nil, err
	}
	_, _ = s.SyncLive(ctx, hostID, userID)
	updated := cfg.Peers[idx]
	updated.PrivateKey, updated.PresharedKey = "", ""
	return &updated, nil
}

func (s *WireGuardService) DeletePeer(ctx context.Context, hostID, peerID string, userID int) error {
	cfg, _, hostCfg, err := s.loadOrImport(ctx, hostID)
	if err != nil {
		return err
	}
	kept := cfg.Peers[:0]
	var removed *domain.WireGuardPeer
	for i := range cfg.Peers {
		if cfg.Peers[i].ID == peerID {
			p := cfg.Peers[i]
			removed = &p
			continue
		}
		kept = append(kept, cfg.Peers[i])
	}
	if removed == nil {
		return fmt.Errorf("peer not found")
	}
	cfg.Peers = kept
	if err := s.save(ctx, cfg, userID); err != nil {
		return err
	}
	// One targeted `wg set ... remove` drops the live session without rewriting
	// the whole interface; a full apply here made deletion take several seconds.
	// Best effort: the saved state is already final.
	if wireguardIfacePattern.MatchString(cfg.Interface) && removed.PublicKey != "" {
		cmd := "_run_sudo wg set " + shellQuote(cfg.Interface) + " peer " + shellQuote(removed.PublicKey) + " remove 2>/dev/null || true"
		_, _, _, _ = s.sshService.ExecuteElevatedCommand(hostCfg, cmd)
	}
	return nil
}

// ClientConfig renders the peer .conf and a QR code with the same text. For a
// peer without a stored private key it renders the same template the reference
// provisioning script writes, with a placeholder for the client private key.
func (s *WireGuardService) ClientConfig(ctx context.Context, hostID, peerID string) (conf string, publicKey string, template bool, err error) {
	cfg, _, _, err := s.loadOrImport(ctx, hostID)
	if err != nil {
		return "", "", false, err
	}
	if cfg.ServerPublicKey == "" {
		if pub, err := wireGuardPublicKey(cfg.ServerPrivateKey); err == nil {
			cfg.ServerPublicKey = pub
		}
	}
	if cfg.ServerPublicKey == "" {
		return "", "", false, fmt.Errorf("server keys are missing; save server settings first")
	}
	if cfg.Endpoint == "" {
		return "", "", false, fmt.Errorf("server endpoint is empty; set it in the server settings first")
	}
	for _, p := range cfg.Peers {
		if p.ID != peerID {
			continue
		}
		template = p.PrivateKey == ""
		privateLine := p.PrivateKey
		if template {
			privateLine = "<PASTE_CLIENT_PRIVATE_KEY>"
		}
		allowed := cfg.ClientAllowedIPs
		if allowed == "" {
			allowed = clientAllowedIPsFromAddress(cfg.Address)
		}
		keepalive := cfg.Keepalive
		if keepalive <= 0 {
			keepalive = 25
		}
		var b strings.Builder
		b.WriteString("[Interface]\n")
		b.WriteString("PrivateKey = " + privateLine + "\n")
		b.WriteString("Address = " + p.Address + "\n")
		b.WriteString(wireGuardClientDNSLine(cfg.DNS, allowed))
		b.WriteString("\n[Peer]\n")
		b.WriteString("PublicKey = " + cfg.ServerPublicKey + "\n")
		if p.PresharedKey != "" {
			b.WriteString("PresharedKey = " + p.PresharedKey + "\n")
		}
		b.WriteString("Endpoint = " + cfg.Endpoint + "\n")
		b.WriteString("AllowedIPs = " + allowed + "\n")
		b.WriteString("PersistentKeepalive = " + strconv.Itoa(keepalive) + "\n")
		return b.String(), p.PublicKey, template, nil
	}
	return "", "", false, fmt.Errorf("peer not found")
}

func wireGuardClientDNSLine(dns, allowed string) string {
	if dns == "" {
		return ""
	}
	for _, route := range strings.Split(allowed, ",") {
		_, network, err := net.ParseCIDR(strings.TrimSpace(route))
		if err == nil {
			if prefix, _ := network.Mask.Size(); prefix == 0 {
				return "DNS = " + dns + "\n"
			}
		}
	}
	return ""
}

func renderWireGuardConfig(cfg *domain.WireGuardConfig) string {
	var b strings.Builder
	b.WriteString("# Managed by Hephaestus Control Panel\n")
	b.WriteString("[Interface]\n")
	b.WriteString("Address = " + cfg.Address + "\n")
	b.WriteString("ListenPort = " + strconv.Itoa(cfg.ListenPort) + "\n")
	b.WriteString("PrivateKey = " + cfg.ServerPrivateKey + "\n")
	if cfg.MTU > 0 {
		b.WriteString("MTU = " + strconv.Itoa(cfg.MTU) + "\n")
	}
	if cfg.NatEnabled {
		b.WriteString("PostUp = iptables -A FORWARD -i %i -j ACCEPT; iptables -t nat -A POSTROUTING -o " + cfg.NatInterface + " -j MASQUERADE\n")
		b.WriteString("PostDown = iptables -D FORWARD -i %i -j ACCEPT; iptables -t nat -D POSTROUTING -o " + cfg.NatInterface + " -j MASQUERADE\n")
	}
	for _, p := range cfg.Peers {
		b.WriteString("\n[Peer]\n# " + p.Name + "\n")
		b.WriteString("PublicKey = " + p.PublicKey + "\n")
		if p.PresharedKey != "" {
			b.WriteString("PresharedKey = " + p.PresharedKey + "\n")
		}
		b.WriteString("AllowedIPs = " + p.AllowedIPs + "\n")
	}
	return b.String()
}

// Apply writes /etc/wireguard/<iface>.conf and brings the interface in sync.
func (s *WireGuardService) Apply(ctx context.Context, hostID string, userID int) (string, error) {
	cfg, stored, hostCfg, err := s.load(ctx, hostID)
	if err != nil {
		return "", err
	}
	if err := validateWireGuardServer(cfg); err != nil {
		return "", err
	}
	if cfg.ServerPrivateKey == "" {
		return "", fmt.Errorf("server keys are missing; save server settings first")
	}
	if stored.Interface == "" {
		existing, readErr := s.sshService.ReadFile(hostCfg, "/etc/wireguard/"+cfg.Interface+".conf")
		if readErr == nil && strings.TrimSpace(existing) != "" {
			return "", fmt.Errorf("this server already has /etc/wireguard/%s.conf which this panel did not create; import or remove it manually first", cfg.Interface)
		}
	}

	confPath := "/etc/wireguard/" + cfg.Interface + ".conf"
	content := renderWireGuardConfig(cfg)
	if err := s.sshService.WriteFile(hostCfg, confPath, content); err != nil {
		return "", fmt.Errorf("failed to write %s: %w", confPath, err)
	}

	quotedIface := shellQuote(cfg.Interface)
	perr := ""
	if cfg.NatEnabled {
		if out, err := runElevatedCommand(s.sshService, hostCfg, "sysctl -w net.ipv4.ip_forward=1"); err != nil {
			perr += "\nip_forward: " + out
		}
	}
	if _, err := runElevatedCommand(s.sshService, hostCfg, "chmod 600 "+shellQuote(confPath)); err != nil {
		return "", err
	}

	script := "systemctl enable wg-quick@" + cfg.Interface + " >/dev/null 2>&1 || true; " +
		"if ip link show " + quotedIface + " >/dev/null 2>&1; then " +
		"bash -c 'wg syncconf " + cfg.Interface + " <(wg-quick strip " + cfg.Interface + ")' || true; " +
		"else wg-quick up " + cfg.Interface + "; fi; " +
		"ip link show " + quotedIface + " >/dev/null 2>&1 && echo WG_UP"
	out, err := runElevatedCommand(s.sshService, hostCfg, script)
	if err != nil {
		return out + perr, fmt.Errorf("failed to apply WireGuard: %s", out)
	}
	if !strings.Contains(out, "WG_UP") {
		return out + perr, fmt.Errorf("interface %s did not come up: %s", cfg.Interface, out)
	}
	return strings.TrimSpace(out + perr), nil
}

// ListClientConfigs returns the saved .conf snapshots for a peer without their
// content, so list responses never carry a client private key.
func (s *WireGuardService) ListClientConfigs(ctx context.Context, hostID, peerID string) ([]domain.WireGuardClientConfig, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT id, name, created_at FROM wireguard_client_configs
		WHERE host_id = $1 AND peer_id = $2 ORDER BY created_at DESC`, hostID, peerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.WireGuardClientConfig{}
	for rows.Next() {
		var c domain.WireGuardClientConfig
		if err := rows.Scan(&c.ID, &c.Name, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaveClientConfig renders the peer .conf and stores an encrypted snapshot.
// Templates (peers without a stored private key) are refused because their
// placeholder cannot produce a working client file.
func (s *WireGuardService) SaveClientConfig(ctx context.Context, hostID, peerID, name string) (*domain.WireGuardClientConfig, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("a name for the saved client config is required")
	}
	if len(name) > 80 {
		return nil, fmt.Errorf("client config name is too long")
	}
	conf, _, template, err := s.ClientConfig(ctx, hostID, peerID)
	if err != nil {
		return nil, err
	}
	if template {
		return nil, fmt.Errorf("this peer has no stored private key; its .conf can only be downloaded as a template")
	}
	enc, err := encryptSecret(conf)
	if err != nil {
		return nil, err
	}
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	id := fmt.Sprintf("wgc-%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, `INSERT INTO wireguard_client_configs (id, host_id, peer_id, name, content)
		VALUES ($1, $2, $3, $4, $5)`, id, hostID, peerID, name, enc); err != nil {
		return nil, err
	}
	return &domain.WireGuardClientConfig{ID: id, Name: name, CreatedAt: time.Now()}, nil
}

// ClientConfigContent decrypts one stored snapshot for download.
func (s *WireGuardService) ClientConfigContent(ctx context.Context, hostID, peerID, configID string) (string, error) {
	pool, err := database.GetPool()
	if err != nil {
		return "", err
	}
	var enc string
	if err := pool.QueryRow(ctx, `SELECT content FROM wireguard_client_configs
		WHERE id = $1 AND host_id = $2 AND peer_id = $3`, configID, hostID, peerID).Scan(&enc); err != nil {
		return "", fmt.Errorf("saved client config not found")
	}
	return decryptSecret(enc)
}

func (s *WireGuardService) DeleteClientConfig(ctx context.Context, hostID, peerID, configID string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	res, err := pool.Exec(ctx, `DELETE FROM wireguard_client_configs
		WHERE id = $1 AND host_id = $2 AND peer_id = $3`, configID, hostID, peerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("saved client config not found")
	}
	return nil
}

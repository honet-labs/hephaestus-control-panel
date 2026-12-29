package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"
	"go-hephaestus/internal/repository"
)

const (
	haproxyConfigPath = "/etc/haproxy/haproxy.cfg"
	haproxyTempPath   = "/tmp/hcp-haproxy.cfg"
)

var (
	haproxyNamePattern    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	haproxyBindPattern    = regexp.MustCompile(`^[A-Za-z0-9_.:*\[\]/ +#-]+$`)
	haproxyBackendPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	haproxyAddressPattern = regexp.MustCompile(`^[A-Za-z0-9_.:\[\]-]+$`)
	haproxyOptionPattern  = regexp.MustCompile(`^[A-Za-z0-9_.:=,/ -]*$`)
	haproxyBalance        = regexp.MustCompile(`^[a-z-]{1,32}$`)
)

type HAProxyService struct {
	remoteRepo *repository.RemoteHostRepository
	sshService *SSHService
}

func NewHAProxyService(remoteRepo *repository.RemoteHostRepository, sshService *SSHService) *HAProxyService {
	return &HAProxyService{remoteRepo: remoteRepo, sshService: sshService}
}

// runElevatedCommand runs one shell command as root on the remote host.
func runElevatedCommand(ssh *SSHService, cfg *domain.RemoteHostConfig, command string) (string, error) {
	stdout, stderr, code, err := ssh.ExecuteElevatedCommand(cfg, "_run_sudo sh -c "+shellQuote(command))
	out := strings.TrimSpace(strings.TrimSpace(stdout) + "\n" + strings.TrimSpace(stderr))
	if err != nil || code != 0 {
		if out == "" {
			out = fmt.Sprintf("command exited with code %d", code)
		}
		return out, fmt.Errorf("%s", out)
	}
	return out, nil
}

func (s *HAProxyService) hostConfig(ctx context.Context, hostID string) (*domain.RemoteHostConfig, error) {
	cfg, err := s.remoteRepo.GetRawByID(ctx, hostID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, fmt.Errorf("remote host '%s' not found", hostID)
	}
	return cfg, nil
}

// GetConfig returns the saved model, or imports the current file when nothing was saved yet.
func (s *HAProxyService) GetConfig(ctx context.Context, hostID string) (*domain.HAProxyConfig, error) {
	hostCfg, err := s.hostConfig(ctx, hostID)
	if err != nil {
		return nil, err
	}

	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	var raw json.RawMessage
	var updatedAt time.Time
	err = pool.QueryRow(ctx, `SELECT config, updated_at FROM haproxy_configs WHERE host_id = $1`, hostID).Scan(&raw, &updatedAt)
	if err == nil {
		var cfg domain.HAProxyConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("stored HAProxy config is invalid: %w", err)
		}
		cfg.HostID = hostID
		cfg.UpdatedAt = updatedAt
		return &cfg, nil
	}

	cfg := &domain.HAProxyConfig{HostID: hostID, Mode: "form"}
	if content, readErr := s.sshService.ReadFile(hostCfg, haproxyConfigPath); readErr == nil && strings.TrimSpace(content) != "" {
		cfg.Mode = "raw"
		cfg.Raw = content
	}
	return cfg, nil
}

func validateHAProxyConfig(cfg *domain.HAProxyConfig) error {
	if cfg.Mode != "form" && cfg.Mode != "raw" {
		return fmt.Errorf("mode must be 'form' or 'raw'")
	}
	if strings.ContainsRune(cfg.Raw, 0) {
		return fmt.Errorf("config contains a NUL byte")
	}
	if cfg.Mode == "raw" {
		if strings.TrimSpace(cfg.Raw) == "" {
			return fmt.Errorf("raw config is empty")
		}
		return nil
	}
	if len(cfg.Frontends) == 0 && len(cfg.Backends) == 0 && strings.TrimSpace(cfg.Raw) == "" {
		return fmt.Errorf("add at least one frontend or backend")
	}

	backends := map[string]bool{}
	for _, be := range cfg.Backends {
		if !haproxyNamePattern.MatchString(be.Name) {
			return fmt.Errorf("invalid backend name %q", be.Name)
		}
		if backends[be.Name] {
			return fmt.Errorf("duplicate backend name %q", be.Name)
		}
		backends[be.Name] = true
		if be.Mode != "" && be.Mode != "http" && be.Mode != "tcp" {
			return fmt.Errorf("backend %q: mode must be http or tcp", be.Name)
		}
		if be.Balance != "" && !haproxyBalance.MatchString(be.Balance) {
			return fmt.Errorf("backend %q: invalid balance algorithm %q", be.Name, be.Balance)
		}
		for _, srv := range be.Servers {
			if !haproxyNamePattern.MatchString(srv.Name) {
				return fmt.Errorf("backend %q: invalid server name %q", be.Name, srv.Name)
			}
			if !haproxyAddressPattern.MatchString(srv.Address) {
				return fmt.Errorf("backend %q: server %q address must be host:port", be.Name, srv.Name)
			}
			if _, _, err := net.SplitHostPort(srv.Address); err != nil {
				return fmt.Errorf("backend %q: server %q address must be host:port", be.Name, srv.Name)
			}
			if !haproxyOptionPattern.MatchString(srv.Options) {
				return fmt.Errorf("backend %q: server %q has unsupported characters in options", be.Name, srv.Name)
			}
		}
	}

	names := map[string]bool{}
	for _, fe := range cfg.Frontends {
		if !haproxyNamePattern.MatchString(fe.Name) {
			return fmt.Errorf("invalid frontend name %q", fe.Name)
		}
		if names[fe.Name] {
			return fmt.Errorf("duplicate frontend name %q", fe.Name)
		}
		names[fe.Name] = true
		if !haproxyBindPattern.MatchString(fe.Bind) {
			return fmt.Errorf("frontend %q: invalid bind %q", fe.Name, fe.Bind)
		}
		if fe.Mode != "" && fe.Mode != "http" && fe.Mode != "tcp" {
			return fmt.Errorf("frontend %q: mode must be http or tcp", fe.Name)
		}
		if fe.DefaultBackend != "" {
			if !haproxyBackendPattern.MatchString(fe.DefaultBackend) {
				return fmt.Errorf("frontend %q: invalid default backend %q", fe.Name, fe.DefaultBackend)
			}
			if !backends[fe.DefaultBackend] {
				return fmt.Errorf("frontend %q: default backend %q does not exist", fe.Name, fe.DefaultBackend)
			}
		}
	}
	return nil
}

// renderHAProxyConfig turns the model into an haproxy.cfg file.
func renderHAProxyConfig(cfg *domain.HAProxyConfig) string {
	if cfg.Mode == "raw" {
		raw := cfg.Raw
		if !strings.HasSuffix(raw, "\n") {
			raw += "\n"
		}
		return raw
	}

	var b strings.Builder
	b.WriteString("# Managed by Hephaestus Control Panel. Frontend/backend forms render this file.\n")
	b.WriteString("# Use raw mode to keep manual configuration.\n\n")
	b.WriteString("global\n    daemon\n    maxconn 2048\n\n")
	b.WriteString("defaults\n    mode http\n    timeout connect 5s\n    timeout client 30s\n    timeout server 30s\n")

	for _, be := range cfg.Backends {
		b.WriteString("\nbackend " + be.Name + "\n")
		if be.Mode != "" {
			b.WriteString("    mode " + be.Mode + "\n")
		}
		if be.Balance != "" {
			b.WriteString("    balance " + be.Balance + "\n")
		}
		for _, srv := range be.Servers {
			line := "    server " + srv.Name + " " + srv.Address
			if strings.TrimSpace(srv.Options) != "" {
				line += " " + strings.TrimSpace(srv.Options)
			}
			b.WriteString(line + "\n")
		}
	}

	for _, fe := range cfg.Frontends {
		b.WriteString("\nfrontend " + fe.Name + "\n    bind " + fe.Bind + "\n")
		if fe.Mode != "" {
			b.WriteString("    mode " + fe.Mode + "\n")
		}
		if fe.DefaultBackend != "" {
			b.WriteString("    default_backend " + fe.DefaultBackend + "\n")
		}
	}

	if extra := strings.TrimSpace(cfg.Raw); extra != "" {
		b.WriteString("\n# additional directives\n")
		b.WriteString(extra + "\n")
	}
	return b.String()
}

func (s *HAProxyService) SaveConfig(ctx context.Context, hostID string, cfg *domain.HAProxyConfig, userID int) (*domain.HAProxyConfig, error) {
	if _, err := s.hostConfig(ctx, hostID); err != nil {
		return nil, err
	}
	cfg.HostID = hostID
	if cfg.Mode == "" {
		cfg.Mode = "form"
	}
	if err := validateHAProxyConfig(cfg); err != nil {
		return nil, err
	}

	payload, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO haproxy_configs (host_id, mode, config, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, NOW())
		ON CONFLICT (host_id) DO UPDATE
		SET mode = EXCLUDED.mode, config = EXCLUDED.config, updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		hostID, cfg.Mode, payload, userID)
	if err != nil {
		return nil, err
	}
	cfg.UpdatedAt = time.Now()
	return cfg, nil
}

// Apply validates the rendered file with haproxy -c, backs up the live file, installs
// it and reloads the service. A bad file never reaches /etc/haproxy/haproxy.cfg.
func (s *HAProxyService) Apply(ctx context.Context, hostID string, userID int) (string, error) {
	cfg, err := s.GetConfig(ctx, hostID)
	if err != nil {
		return "", err
	}
	if err := validateHAProxyConfig(cfg); err != nil {
		return "", err
	}
	hostCfg, err := s.hostConfig(ctx, hostID)
	if err != nil {
		return "", err
	}

	content := renderHAProxyConfig(cfg)
	if err := s.sshService.WriteFile(hostCfg, haproxyTempPath, content); err != nil {
		return "", fmt.Errorf("failed to upload candidate config: %w", err)
	}

	stdout, stderr, code, err := s.sshService.ExecuteCommand(hostCfg, "haproxy -c -f "+haproxyTempPath)
	checkOut := strings.TrimSpace(strings.TrimSpace(stdout) + "\n" + strings.TrimSpace(stderr))
	if err != nil || code != 0 {
		if checkOut == "" {
			checkOut = fmt.Sprintf("haproxy -c exited with code %d", code)
		}
		return checkOut, fmt.Errorf("configuration check failed, nothing changed: %s", checkOut)
	}

	if _, err := runElevatedCommand(s.sshService, hostCfg, "cp -a "+haproxyConfigPath+" "+haproxyConfigPath+".hcp-backup 2>/dev/null || true"); err != nil {
		return "", fmt.Errorf("failed to back up current config: %w", err)
	}
	if err := s.sshService.WriteFile(hostCfg, haproxyConfigPath, content); err != nil {
		return "", fmt.Errorf("failed to install config: %w", err)
	}
	reloadOut, err := runElevatedCommand(s.sshService, hostCfg, "systemctl reload haproxy 2>/dev/null || systemctl restart haproxy")
	if err != nil {
		return checkOut + "\n" + reloadOut, fmt.Errorf("config installed but reload failed: %s", reloadOut)
	}
	return strings.TrimSpace(checkOut + "\n" + reloadOut), nil
}

func (s *HAProxyService) Status(ctx context.Context, hostID string) (map[string]string, error) {
	hostCfg, err := s.hostConfig(ctx, hostID)
	if err != nil {
		return nil, err
	}
	out, _ := runElevatedCommand(s.sshService, hostCfg, "command -v haproxy >/dev/null && haproxy -v 2>&1 | head -1; systemctl is-active haproxy 2>/dev/null")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	res := map[string]string{"version": "", "state": "unknown", "raw": strings.TrimSpace(out)}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		switch line {
		case "active", "inactive", "failed", "activating", "deactivating":
			res["state"] = line
		default:
			if strings.HasPrefix(line, "HAProxy version") || strings.Contains(line, "version") {
				res["version"] = line
			}
		}
	}
	return res, nil
}

package services

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"
	"go-hephaestus/internal/repository"

	"github.com/google/uuid"
)

type FirewallService struct {
	remoteRepo *repository.RemoteHostRepository
	sshService *SSHService
}

var firewallPortPattern = regexp.MustCompile(`^\d{1,5}(?:[-,:]\d{1,5})*$`)

// validateFirewallRule keeps every field that ends up in the remote shell command
// inside the small set of values a firewall rule can actually mean.
func validateFirewallRule(rule domain.RemoteHostFirewallRule) error {
	switch strings.ToUpper(strings.TrimSpace(rule.Protocol)) {
	case "ALL", "TCP", "UDP", "ICMP":
	default:
		return fmt.Errorf("invalid protocol %q", rule.Protocol)
	}
	switch strings.ToUpper(strings.TrimSpace(rule.Action)) {
	case "ALLOW", "DENY":
	default:
		return fmt.Errorf("invalid action %q", rule.Action)
	}
	port := strings.TrimSpace(rule.PortRange)
	if port != "" && !strings.EqualFold(port, "ALL") && !firewallPortPattern.MatchString(port) {
		return fmt.Errorf("invalid port range %q", rule.PortRange)
	}
	src := strings.TrimSpace(rule.SourceIP)
	if src != "" && !strings.EqualFold(src, "ALL") {
		if _, _, err := net.ParseCIDR(src); err != nil && net.ParseIP(src) == nil {
			return fmt.Errorf("invalid source IP %q", rule.SourceIP)
		}
	}
	return nil
}

func NewFirewallService(remoteRepo *repository.RemoteHostRepository, sshService *SSHService) *FirewallService {
	return &FirewallService{
		remoteRepo: remoteRepo,
		sshService: sshService,
	}
}

func (s *FirewallService) executeWithSudo(cfg *domain.RemoteHostConfig, innerCmd string) (string, string, int, error) {
	var escapedPass string
	if cfg.Password != nil && *cfg.Password != "" {
		escapedPass = strings.ReplaceAll(*cfg.Password, "'", "'\\''")
	}
	cmd := fmt.Sprintf(`_P='%s'; _s() { if [ -n "$_P" ]; then echo "$_P" | sudo -S -p '' "$@" 2>/dev/null || sudo -n "$@" 2>/dev/null || "$@" 2>/dev/null; else sudo -n "$@" 2>/dev/null || "$@" 2>/dev/null; fi; }; %s`, escapedPass, innerCmd)
	return s.sshService.ExecuteCommand(cfg, cmd)
}

func (s *FirewallService) GetFirewallStatus(ctx context.Context, hostID string) (map[string]interface{}, error) {
	cfg, err := s.remoteRepo.GetRawByID(ctx, hostID)
	if err != nil {
		return nil, err
	}

	cmd := `(_s ufw status verbose 2>/dev/null || ufw status verbose 2>/dev/null); echo "===FIREWALLD==="; (_s firewall-cmd --state 2>/dev/null || firewall-cmd --state 2>/dev/null); echo "===FWDALL==="; (_s firewall-cmd --list-all 2>/dev/null || firewall-cmd --list-all 2>/dev/null); echo "===IPTABLES==="; (_s iptables -S INPUT 2>/dev/null || iptables -S INPUT 2>/dev/null | head -n 50)`

	stdout, _, _, _ := s.executeWithSudo(cfg, cmd)

	active := false
	serviceName := "none"
	rawStatus := "Unknown status"

	parts := strings.Split(stdout, "===FIREWALLD===")
	ufwPart := strings.TrimSpace(parts[0])
	var fwdPart, fwdAllPart, iptPart string
	if len(parts) > 1 {
		p2 := strings.Split(parts[1], "===FWDALL===")
		fwdPart = strings.TrimSpace(p2[0])
		if len(p2) > 1 {
			p3 := strings.Split(p2[1], "===IPTABLES===")
			fwdAllPart = strings.TrimSpace(p3[0])
			if len(p3) > 1 {
				iptPart = strings.TrimSpace(p3[1])
			}
		}
	}

	ufwLower := strings.ToLower(ufwPart)
	if strings.Contains(ufwLower, "status: active") {
		active = true
		serviceName = "ufw"
		rawStatus = "Active (UFW is active and enabled)"
	} else if strings.Contains(ufwLower, "status: inactive") {
		active = false
		serviceName = "ufw"
		rawStatus = "Inactive (UFW is disabled)"
	} else if strings.Contains(strings.ToLower(fwdPart), "running") {
		active = true
		serviceName = "firewalld"
		rawStatus = "Active (Firewalld is running)"
	} else if strings.Contains(strings.ToLower(fwdPart), "not running") {
		active = false
		serviceName = "firewalld"
		rawStatus = "Inactive (Firewalld is stopped)"
	} else if iptPart != "" && (strings.Contains(iptPart, "-A INPUT") || strings.Contains(iptPart, "-P INPUT DROP") || strings.Contains(iptPart, "-P INPUT REJECT")) {
		serviceName = "iptables"
		active = true
		rawStatus = "Active (Iptables active packet filter)"
	} else {
		rawStatus = "No active firewall detected or root privileges required"
	}

	rules, err := s.ListRules(ctx, hostID)
	if err != nil {
		rules = []domain.RemoteHostFirewallRule{}
	}

	// First time we see this host, import the live firewall rules so the panel
	// reflects reality instead of showing an empty table for firewalld/iptables.
	if len(rules) == 0 && active {
		var discovered []domain.RemoteHostFirewallRule
		switch serviceName {
		case "ufw":
			if strings.Contains(ufwPart, "To") && strings.Contains(ufwPart, "Action") {
				discovered = parseUfwRules(ufwPart, hostID)
			}
		case "firewalld":
			discovered = parseFirewalldRules(fwdAllPart, hostID)
		case "iptables":
			discovered = parseIptablesRules(iptPart, hostID)
		}
		for _, r := range discovered {
			_ = s.SaveRuleToDB(ctx, r)
		}
		if len(discovered) > 0 {
			rules = discovered
		}
	}

	return map[string]interface{}{
		"active":    active,
		"service":   serviceName,
		"rawStatus": rawStatus,
		"rules":     rules,
	}, nil
}

func parseUfwRules(output string, hostID string) []domain.RemoteHostFirewallRule {
	var rules []domain.RemoteHostFirewallRule
	lines := strings.Split(output, "\n")
	start := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "--") {
			start = true
			continue
		}
		if !start || line == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}

		// e.g. "22/tcp ALLOW IN Anywhere" or "80 ALLOW IN 192.168.1.0/24"
		portProto := fields[0]
		action := "ALLOW"
		if strings.Contains(strings.ToUpper(line), "DENY") || strings.Contains(strings.ToUpper(line), "REJECT") {
			action = "DENY"
		}

		proto := "ALL"
		port := portProto
		if strings.Contains(portProto, "/") {
			pp := strings.Split(portProto, "/")
			port = pp[0]
			proto = strings.ToUpper(pp[1])
		}

		source := "0.0.0.0/0"
		for i := 1; i < len(fields); i++ {
			fUpper := strings.ToUpper(fields[i])
			if fUpper == "ANYWHERE" || fUpper == "ANYWHERE (V6)" {
				source = "0.0.0.0/0"
				break
			}
			if strings.Contains(fields[i], ".") || strings.Contains(fields[i], ":") {
				source = fields[i]
			}
		}

		rule := domain.RemoteHostFirewallRule{
			ID:          fmt.Sprintf("fwr-%s", uuid.New().String()[:8]),
			HostID:      hostID,
			Protocol:    proto,
			PortRange:   port,
			SourceIP:    source,
			Action:      action,
			Description: fmt.Sprintf("Imported from %s", portProto),
			IsActive:    true,
			CreatedAt:   time.Now(),
		}
		rules = append(rules, rule)
	}

	return rules
}

var firewalldServicePorts = map[string][2]string{
	"ssh":           {"22", "TCP"},
	"http":          {"80", "TCP"},
	"https":         {"443", "TCP"},
	"cockpit":       {"9090", "TCP"},
	"smtp":          {"25", "TCP"},
	"dhcp":          {"67", "UDP"},
	"dhcpv6-client": {"546", "UDP"},
	"dns":           {"53", "UDP"},
}

func newImportedRule(hostID, proto, port, source, action, desc string) domain.RemoteHostFirewallRule {
	if proto == "" {
		proto = "TCP"
	}
	if source == "" {
		source = "0.0.0.0/0"
	}
	return domain.RemoteHostFirewallRule{
		ID:          fmt.Sprintf("fwr-%s", uuid.New().String()[:8]),
		HostID:      hostID,
		Protocol:    proto,
		PortRange:   port,
		SourceIP:    source,
		Action:      action,
		Description: desc,
		IsActive:    true,
		CreatedAt:   time.Now(),
	}
}

func richAttr(line, key string) string {
	m := regexp.MustCompile(regexp.QuoteMeta(key) + `="([^"]*)"`).FindStringSubmatch(line)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

// parseFirewalldRules reads the output of `firewall-cmd --list-all`.
func parseFirewalldRules(output, hostID string) []domain.RemoteHostFirewallRule {
	var rules []domain.RemoteHostFirewallRule
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "services:"):
			for _, svc := range strings.Fields(strings.TrimPrefix(line, "services:")) {
				sp, ok := firewalldServicePorts[svc]
				if !ok {
					continue
				}
				rules = append(rules, newImportedRule(hostID, sp[1], sp[0], "0.0.0.0/0", "ALLOW", "Imported firewalld service "+svc))
			}
		case strings.HasPrefix(line, "ports:"):
			for _, p := range strings.Fields(strings.TrimPrefix(line, "ports:")) {
				pp := strings.SplitN(p, "/", 2)
				if len(pp) != 2 {
					continue
				}
				rules = append(rules, newImportedRule(hostID, strings.ToUpper(pp[1]), pp[0], "0.0.0.0/0", "ALLOW", "Imported firewalld port "+p))
			}
		case strings.HasPrefix(line, "rule "):
			if r, ok := parseFirewalldRichRule(line, hostID); ok {
				rules = append(rules, r)
			}
		}
	}
	return rules
}

func parseFirewalldRichRule(line, hostID string) (domain.RemoteHostFirewallRule, bool) {
	port := richAttr(line, "port port")
	proto := richAttr(line, "protocol")
	if port == "" {
		return domain.RemoteHostFirewallRule{}, false
	}
	if proto == "" {
		proto = "tcp"
	}
	src := richAttr(line, "source address")
	action := "ALLOW"
	low := strings.ToLower(line)
	if strings.Contains(low, " reject") || strings.Contains(low, " drop") {
		action = "DENY"
	}
	return newImportedRule(hostID, strings.ToUpper(proto), port, src, action, "Imported firewalld rich rule"), true
}

// parseIptablesRules reads the output of `iptables -S INPUT`.
func parseIptablesRules(output, hostID string) []domain.RemoteHostFirewallRule {
	var rules []domain.RemoteHostFirewallRule
	for _, raw := range strings.Split(output, "\n") {
		fields := strings.Fields(raw)
		if len(fields) < 2 || fields[0] != "-A" {
			continue
		}
		proto, port, src, target := "tcp", "", "0.0.0.0/0", "ACCEPT"
		for i := 1; i < len(fields); i++ {
			switch fields[i] {
			case "-p", "--protocol":
				if i+1 < len(fields) {
					proto = fields[i+1]
					i++
				}
			case "--dport", "--destination-port":
				if i+1 < len(fields) {
					port = fields[i+1]
					i++
				}
			case "-s", "--source":
				if i+1 < len(fields) {
					src = fields[i+1]
					i++
				}
			case "-j", "--jump":
				if i+1 < len(fields) {
					target = strings.ToUpper(fields[i+1])
					i++
				}
			}
		}
		if port == "" {
			continue
		}
		action := "ALLOW"
		switch target {
		case "ACCEPT":
		case "DROP", "REJECT":
			action = "DENY"
		default:
			continue
		}
		rules = append(rules, newImportedRule(hostID, strings.ToUpper(proto), port, src, action, "Imported iptables rule"))
	}
	return rules
}

// buildFirewallMutation renders the add/remove command for whichever firewall
// daemon the host runs. The chain tries ufw, then firewalld, then iptables.
func buildFirewallMutation(rule domain.RemoteHostFirewallRule, add bool) string {
	action := strings.ToUpper(rule.Action)
	actionLower := strings.ToLower(action)
	port := strings.TrimSpace(rule.PortRange)
	protoLower := strings.ToLower(rule.Protocol)
	anySrc := rule.SourceIP == "" || rule.SourceIP == "0.0.0.0/0" || strings.EqualFold(rule.SourceIP, "ALL")
	portAll := port == "" || strings.EqualFold(port, "ALL")

	ufwLead := actionLower
	iptVerb := "-A"
	fwVerb := "--add"
	if !add {
		ufwLead = "delete " + actionLower
		iptVerb = "-D"
		fwVerb = "--remove"
	}

	var ufwCmd string
	switch {
	case rule.Protocol == "ICMP" || portAll:
		if anySrc {
			ufwCmd = fmt.Sprintf("ufw %s proto icmp", ufwLead)
		} else {
			ufwCmd = fmt.Sprintf("ufw %s from %s", ufwLead, rule.SourceIP)
		}
	case anySrc:
		if protoLower == "all" {
			ufwCmd = fmt.Sprintf("ufw %s %s", ufwLead, port)
		} else {
			ufwCmd = fmt.Sprintf("ufw %s %s/%s", ufwLead, port, protoLower)
		}
	default:
		if protoLower == "all" {
			ufwCmd = fmt.Sprintf("ufw %s from %s to any port %s", ufwLead, rule.SourceIP, port)
		} else {
			ufwCmd = fmt.Sprintf("ufw %s proto %s from %s to any port %s", ufwLead, protoLower, rule.SourceIP, port)
		}
	}

	var iptCmd string
	switch {
	case rule.Protocol == "ICMP" || portAll:
		if anySrc {
			iptCmd = fmt.Sprintf("iptables %s INPUT -p icmp -j %s", iptVerb, action)
		} else {
			iptCmd = fmt.Sprintf("iptables %s INPUT -s %s -j %s", iptVerb, rule.SourceIP, action)
		}
	case protoLower == "all":
		iptCmd = fmt.Sprintf("iptables %s INPUT -p tcp --dport %s -j %s", iptVerb, port, action)
	default:
		if anySrc {
			iptCmd = fmt.Sprintf("iptables %s INPUT -p %s --dport %s -j %s", iptVerb, protoLower, port, action)
		} else {
			iptCmd = fmt.Sprintf("iptables %s INPUT -s %s -p %s --dport %s -j %s", iptVerb, rule.SourceIP, protoLower, port, action)
		}
	}

	var fwCmd string
	if !portAll && protoLower != "all" && rule.Protocol != "ICMP" {
		if anySrc {
			fwCmd = fmt.Sprintf("firewall-cmd %s-port=%s/%s --permanent", fwVerb, port, protoLower)
		} else {
			act := "accept"
			if action == "DENY" {
				act = "reject"
			}
			rich := fmt.Sprintf(`rule family="ipv4" source address="%s" port port="%s" protocol="%s" %s`, rule.SourceIP, port, protoLower, act)
			fwCmd = fmt.Sprintf(`firewall-cmd %s-rich-rule='%s' --permanent`, fwVerb, rich)
		}
	}

	cmds := []string{}
	if ufwCmd != "" {
		cmds = append(cmds, "_s "+ufwCmd)
	}
	if fwCmd != "" {
		cmds = append(cmds, "_s "+fwCmd)
	}
	if iptCmd != "" {
		cmds = append(cmds, "_s "+iptCmd)
	}
	out := strings.Join(cmds, " 2>/dev/null || ") + " 2>/dev/null"
	if fwCmd != "" {
		out += "; _s firewall-cmd --reload 2>/dev/null"
	}
	return out
}

func (s *FirewallService) ListRules(ctx context.Context, hostID string) ([]domain.RemoteHostFirewallRule, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	query := `
		SELECT id, host_id, protocol, port_range, source_ip, action, description, is_active, created_at
		FROM remote_host_firewall_rules
		WHERE host_id = $1
		ORDER BY created_at DESC
	`
	rows, err := pool.Query(ctx, query, hostID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []domain.RemoteHostFirewallRule
	for rows.Next() {
		var r domain.RemoteHostFirewallRule
		if err := rows.Scan(&r.ID, &r.HostID, &r.Protocol, &r.PortRange, &r.SourceIP, &r.Action, &r.Description, &r.IsActive, &r.CreatedAt); err != nil {
			continue
		}
		rules = append(rules, r)
	}

	return rules, nil
}

func (s *FirewallService) SaveRuleToDB(ctx context.Context, rule domain.RemoteHostFirewallRule) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	query := `
		INSERT INTO remote_host_firewall_rules (id, host_id, protocol, port_range, source_ip, action, description, is_active, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET
			protocol = EXCLUDED.protocol,
			port_range = EXCLUDED.port_range,
			source_ip = EXCLUDED.source_ip,
			action = EXCLUDED.action,
			description = EXCLUDED.description,
			is_active = EXCLUDED.is_active
	`
	_, err = pool.Exec(ctx, query, rule.ID, rule.HostID, rule.Protocol, rule.PortRange, rule.SourceIP, rule.Action, rule.Description, rule.IsActive, rule.CreatedAt)
	return err
}

func (s *FirewallService) AddFirewallRule(ctx context.Context, hostID string, rule domain.RemoteHostFirewallRule) (*domain.RemoteHostFirewallRule, error) {
	cfg, err := s.remoteRepo.GetRawByID(ctx, hostID)
	if err != nil {
		return nil, err
	}

	if rule.ID == "" {
		rule.ID = fmt.Sprintf("fwr-%s", uuid.New().String()[:8])
	}
	rule.HostID = hostID
	rule.CreatedAt = time.Now()
	rule.IsActive = true

	if rule.Protocol == "" {
		rule.Protocol = "TCP"
	}
	rule.Protocol = strings.ToUpper(rule.Protocol)
	if rule.Action == "" {
		rule.Action = "ALLOW"
	}
	rule.Action = strings.ToUpper(rule.Action)
	if rule.SourceIP == "" {
		rule.SourceIP = "0.0.0.0/0"
	}
	if rule.PortRange == "" {
		rule.PortRange = "ALL"
	}

	if err := validateFirewallRule(rule); err != nil {
		return nil, err
	}

	if err := s.SaveRuleToDB(ctx, rule); err != nil {
		return nil, fmt.Errorf("failed to save rule in database: %w", err)
	}

	// Apply on the remote host; the builder picks ufw, firewalld or iptables.
	_, _, _, _ = s.executeWithSudo(cfg, buildFirewallMutation(rule, true))
	return &rule, nil
}

func (s *FirewallService) DeleteFirewallRule(ctx context.Context, hostID string, ruleID string) error {
	cfg, err := s.remoteRepo.GetRawByID(ctx, hostID)
	if err != nil {
		return err
	}

	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	var r domain.RemoteHostFirewallRule
	query := `SELECT id, host_id, protocol, port_range, source_ip, action, description FROM remote_host_firewall_rules WHERE id = $1 AND host_id = $2`
	err = pool.QueryRow(ctx, query, ruleID, hostID).Scan(&r.ID, &r.HostID, &r.Protocol, &r.PortRange, &r.SourceIP, &r.Action, &r.Description)
	if err == nil && validateFirewallRule(r) == nil {
		_, _, _, _ = s.executeWithSudo(cfg, buildFirewallMutation(r, false))
	}

	delQuery := `DELETE FROM remote_host_firewall_rules WHERE id = $1 AND host_id = $2`
	_, err = pool.Exec(ctx, delQuery, ruleID, hostID)
	return err
}

func (s *FirewallService) ToggleFirewall(ctx context.Context, hostID string, enable bool) (string, error) {
	cfg, err := s.remoteRepo.GetRawByID(ctx, hostID)
	if err != nil {
		return "", err
	}

	var cmd string
	if enable {
		cmd = `_s ufw --force enable 2>/dev/null || _s systemctl start firewalld 2>/dev/null`
	} else {
		cmd = `_s ufw disable 2>/dev/null || _s systemctl stop firewalld 2>/dev/null`
	}

	stdout, stderr, _, err := s.executeWithSudo(cfg, cmd)
	if err != nil && stdout == "" {
		return stderr, err
	}
	return stdout + stderr, nil
}

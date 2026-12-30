package features

// Feature is one RBAC-controlled module. Add a new module here so the role
// bootstrap, permission checks and docs stay in sync. The frontend catalog
// (web/src/lib/appServices.ts) is checked against this list by a test.
type Feature struct {
	Key         string
	Label       string
	OperatorDef string // default permission for OPERATOR
	ViewerDef   string // default permission for VIEWER
}

const (
	PermManage = "manage"
	PermRead   = "read"
	PermNone   = "none"
)

// All is the single source of truth for feature permission keys.
var All = []Feature{
	{Key: "dashboard", Label: "Dashboard & Overview", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "remote_servers", Label: "Remote Servers & SSH", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "server_inventory", Label: "Server & Hardware Inventory", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "infrastructure", Label: "Management Containers", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "network_topology", Label: "Network Topology", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "ipam", Label: "IP Address Management", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "backup", Label: "Database Backups", OperatorDef: PermManage, ViewerDef: PermNone},
	{Key: "connections", Label: "Monitoring Profiles", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "security", Label: "Vaultwarden Credentials", OperatorDef: PermManage, ViewerDef: PermNone},
	{Key: "status_pages", Label: "Status Pages & Incidents", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "reports", Label: "Telemetry Reports", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "snmp", Label: "SNMP Browser & MIBs", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "opensearch", Label: "OpenSearch Cluster", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "grok_debugger", Label: "Grok Log Parser", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "dataprepper_config", Label: "Data Prepper Pipelines", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "prometheus_config", Label: "Prometheus & PromQL", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "opentelemetry_config", Label: "OpenTelemetry Remote Config", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "haproxy_config", Label: "HAProxy Configuration", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "wireguard_vpn", Label: "WireGuard VPN", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "monitoring_instances", Label: "Monitoring Instances", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "slideshow", Label: "Slideshow & Kiosk", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "events", Label: "Operational Events & Alerts", OperatorDef: PermManage, ViewerDef: PermRead},
	{Key: "settings", Label: "System & Audit Logs", OperatorDef: PermManage, ViewerDef: PermNone},
}

// Exists reports whether key is a known feature.
func Exists(key string) bool {
	for _, f := range All {
		if f.Key == key {
			return true
		}
	}
	return false
}

// DefaultsPerRole returns the permission map to merge into a stored role.
// Unknown roles get "none" so a new module is never silently exposed.
func DefaultsPerRole(role string) map[string]string {
	out := make(map[string]string, len(All))
	for _, f := range All {
		out[f.Key] = PermNone
		switch role {
		case "ADMIN":
			out[f.Key] = PermManage
		case "OPERATOR":
			out[f.Key] = f.OperatorDef
		case "VIEWER":
			out[f.Key] = f.ViewerDef
		}
	}
	return out
}

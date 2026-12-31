package domain

import (
	"strings"
	"time"
)

// ==================== AUTH & USER DOMAIN ====================

type User struct {
	ID                  int               `json:"id"`
	Username            string            `json:"username"`
	PasswordHash        string            `json:"-"`
	Role                string            `json:"role"`
	Permissions         map[string]string `json:"permissions"`
	ForcePasswordChange bool              `json:"forcePasswordChange"`
	Email               string            `json:"email"`
	EmailVerified       bool              `json:"emailVerified"`
	MFAEnabled          bool              `json:"mfaEnabled"`
	MFASecret           string            `json:"-"`
	MFALastStep         int64             `json:"-"`
	CreatedAt           time.Time         `json:"createdAt"`
}

// IsAdmin is role-based. A username must never confer privileges.
func (u *User) IsAdmin() bool {
	if u == nil {
		return false
	}
	return IsAdminRole(u.Role)
}

func (u *User) Can(feature, action string) bool {
	if u == nil {
		return false
	}
	if u.IsAdmin() || strings.EqualFold(u.Permissions["*"], "manage") {
		return true
	}
	permission := strings.ToLower(u.Permissions[feature])
	return permission == "manage" || (action == "read" && permission == "read")
}

// IsAdminRole checks if a role string represents an administrator role
func IsAdminRole(role string) bool {
	r := strings.ToLower(strings.TrimSpace(role))
	return r == "admin" || r == "administrator" || r == "superadmin" || r == "super_admin" || r == "root" || r == "owner"
}

type UserSession struct {
	ID        int       `json:"id"`
	UserID    int       `json:"userId"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

type SystemRole struct {
	ID          int               `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Permissions map[string]string `json:"permissions"`
	IsDefault   bool              `json:"isDefault"`
	CreatedAt   time.Time         `json:"createdAt"`
}

type ActivityLog struct {
	ID        int       `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Module    string    `json:"module"`
	Action    string    `json:"action"`
	Details   string    `json:"details"`
	Status    string    `json:"status"`
	UserID    *int      `json:"userId"`
	Username  *string   `json:"username,omitempty"`
	IPAddress string    `json:"ipAddress"`
}

// ==================== CONFIG & MONITORING DOMAIN ====================

type AppConfig struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type GrafanaConfig struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Host           string    `json:"host"`
	Token          string    `json:"token"`
	DatasourceUID  string    `json:"datasourceUid"`
	IsActive       bool      `json:"isActive"`
	UserID         *int      `json:"userId,omitempty"`
	OwnerUsername  string    `json:"ownerUsername,omitempty"`
	Visibility     string    `json:"visibility"`
	IsOwner        bool      `json:"isOwner"`
	UserPermission string    `json:"userPermission,omitempty"`
	SharesCount    int       `json:"sharesCount"`
	CreatedAt      time.Time `json:"createdAt"`
}

type ZabbixConfig struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Host           string    `json:"host"`
	APIToken       string    `json:"apiToken"`
	IsActive       bool      `json:"isActive"`
	UserID         *int      `json:"userId,omitempty"`
	OwnerUsername  string    `json:"ownerUsername,omitempty"`
	Visibility     string    `json:"visibility"`
	IsOwner        bool      `json:"isOwner"`
	UserPermission string    `json:"userPermission,omitempty"`
	SharesCount    int       `json:"sharesCount"`
	CreatedAt      time.Time `json:"createdAt"`
}

type ZabbixHost struct {
	ID   string `json:"hostId"`
	Name string `json:"name"`
	Host string `json:"host"`
	IP   string `json:"ip"`
}

type ZabbixItem struct {
	ID        string `json:"itemId"`
	Name      string `json:"name"`
	Key       string `json:"key"`
	Units     string `json:"units"`
	ValueType int    `json:"valueType"`
}

type PrometheusConfig struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Mode           string    `json:"mode"`
	Path           string    `json:"path"`
	ReloadURL      string    `json:"reloadUrl"`
	SSHHost        *string   `json:"sshHost,omitempty"`
	SSHPort        *int      `json:"sshPort,omitempty"`
	SSHUser        *string   `json:"sshUser,omitempty"`
	SSHAuth        *string   `json:"sshAuth,omitempty"`
	SSHPassword    *string   `json:"sshPassword,omitempty"`
	SSHKey         *string   `json:"sshKey,omitempty"`
	IsActive       bool      `json:"isActive"`
	UserID         *int      `json:"userId,omitempty"`
	OwnerUsername  string    `json:"ownerUsername,omitempty"`
	Visibility     string    `json:"visibility"`
	IsOwner        bool      `json:"isOwner"`
	UserPermission string    `json:"userPermission,omitempty"`
	SharesCount    int       `json:"sharesCount"`
	CreatedAt      time.Time `json:"createdAt"`
}

type OpenTelemetryConfig struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Tags           []string  `json:"tags"`
	SSHHost        string    `json:"sshHost"`
	SSHPort        int       `json:"sshPort"`
	SSHUser        string    `json:"sshUser"`
	SSHAuth        string    `json:"sshAuth"`
	SSHPassword    *string   `json:"sshPassword,omitempty"`
	SSHKey         *string   `json:"sshKey,omitempty"`
	ConfigPath     string    `json:"configPath"`
	ServiceName    string    `json:"serviceName"`
	ReloadMode     string    `json:"reloadMode"`
	LastStatus     string    `json:"lastStatus"`
	IsActive       bool      `json:"isActive"`
	UserID         *int      `json:"userId,omitempty"`
	OwnerUsername  string    `json:"ownerUsername,omitempty"`
	Visibility     string    `json:"visibility"`
	IsOwner        bool      `json:"isOwner"`
	UserPermission string    `json:"userPermission,omitempty"`
	SharesCount    int       `json:"sharesCount"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type OpenTelemetryConfigHistory struct {
	ID            string    `json:"id"`
	OTelConfigID  string    `json:"otelConfigId"`
	Content       string    `json:"content"`
	CreatedBy     *string   `json:"createdBy,omitempty"`
	ChangeSummary *string   `json:"changeSummary,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

type MonitoringView struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Interval    int       `json:"interval"`
	Mode        string    `json:"mode"`
	Panels      any       `json:"panels"`
	CreatedAt   time.Time `json:"createdAt"`
}

type QueryPanel struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	DatasourceType string    `json:"datasourceType"`
	DatasourceUID  string    `json:"datasourceUid"`
	TimeRangeFrom  string    `json:"timeRangeFrom"`
	TimeRangeTo    string    `json:"timeRangeTo"`
	Step           string    `json:"step"`
	Columns        any       `json:"columns"`
	CreatedAt      time.Time `json:"createdAt"`
}

type UptimeKumaConfig struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Username  string    `json:"username"`
	Password  string    `json:"password"`
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
}

type DataPrepperConfig struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Mode           string    `json:"mode"`
	PipelinesDir   string    `json:"pipelinesDir"`
	ReloadURL      *string   `json:"reloadUrl,omitempty"`
	SSHHost        *string   `json:"sshHost,omitempty"`
	SSHPort        *int      `json:"sshPort,omitempty"`
	SSHUser        *string   `json:"sshUser,omitempty"`
	SSHAuth        *string   `json:"sshAuth,omitempty"`
	SSHPassword    *string   `json:"sshPassword,omitempty"`
	SSHKey         *string   `json:"sshKey,omitempty"`
	IsActive       bool      `json:"isActive"`
	UserID         *int      `json:"userId,omitempty"`
	OwnerUsername  string    `json:"ownerUsername,omitempty"`
	Visibility     string    `json:"visibility"`
	IsOwner        bool      `json:"isOwner"`
	UserPermission string    `json:"userPermission,omitempty"`
	SharesCount    int       `json:"sharesCount"`
	CreatedAt      time.Time `json:"createdAt"`
}

type OpenSearchConfig struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Host           string    `json:"host"`
	Port           int       `json:"port"`
	Username       string    `json:"username"`
	Password       string    `json:"password"`
	UseSSL         bool      `json:"useSsl"`
	VerifySSL      bool      `json:"verifySsl"`
	IsActive       bool      `json:"isActive"`
	UserID         *int      `json:"userId,omitempty"`
	OwnerUsername  string    `json:"ownerUsername,omitempty"`
	Visibility     string    `json:"visibility"`
	IsOwner        bool      `json:"isOwner"`
	UserPermission string    `json:"userPermission,omitempty"`
	SharesCount    int       `json:"sharesCount"`
	CreatedAt      time.Time `json:"createdAt"`
}

type OpenSearchQueryResult struct {
	StatusCode int               `json:"statusCode"`
	StatusText string            `json:"statusText"`
	LatencyMs  int64             `json:"latencyMs"`
	Headers    map[string]string `json:"headers,omitempty"`
	Data       interface{}       `json:"data"`
	Raw        string            `json:"raw"`
}

// ==================== SNMP DOMAIN ====================

type ImportedMib struct {
	Name       string    `json:"name"`
	NodeCount  int       `json:"nodeCount"`
	ImportedAt time.Time `json:"importedAt"`
}

type OidRegistry struct {
	OID         string    `json:"oid"`
	Name        string    `json:"name"`
	MibName     string    `json:"mibName"`
	Syntax      *string   `json:"syntax,omitempty"`
	Access      *string   `json:"access,omitempty"`
	Description *string   `json:"description,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

type SnmpQueryResult struct {
	OID   string `json:"oid"`
	Name  string `json:"name"`
	Value string `json:"value"`
	Type  string `json:"type"`
}

type SnmpDeviceIdentity struct {
	IPAddress   string `json:"ipAddress"`
	Hostname    string `json:"hostname"`
	Vendor      string `json:"vendor"`
	SysObjectID string `json:"sysObjectId"`
	SysDescr    string `json:"sysDescr"`
	SysUptime   string `json:"sysUptime"`
	SysContact  string `json:"sysContact,omitempty"`
	SysLocation string `json:"sysLocation,omitempty"`
	Version     string `json:"version"`
	Port        int    `json:"port"`
	Status      string `json:"status"` // "online", "unreachable", "error"
}

type SnmpDiscoveredSensor struct {
	SensorClass     string                 `json:"sensorClass"` // "system", "processor", "memory", "interface", "optical_dom", "temperature", "voltage", "fan", "power", "gpon", "storage", "printer", "rectifier", "misc"
	SensorName      string                 `json:"sensorName"`  // Descriptive name e.g. "GigabitEthernet0/0/1 - RX Power (dBm)"
	SensorType      string                 `json:"sensorType"`  // "rx_power", "tx_power", "temperature", "cpu_usage", "memory_usage", "oper_status", "in_octets", "out_octets", etc.
	InterfaceIndex  *int                   `json:"interfaceIndex,omitempty"`
	InterfaceName   string                 `json:"interfaceName,omitempty"`
	EntityIndex     *int                   `json:"entityIndex,omitempty"`
	OID             string                 `json:"oid"`
	OidName         string                 `json:"oidName,omitempty"`
	RawValue        string                 `json:"rawValue"`
	NormalizedValue *float64               `json:"normalizedValue,omitempty"`
	Unit            string                 `json:"unit"`
	Status          string                 `json:"status"` // "ok", "warning", "critical", "up", "down"
	Metadata        map[string]interface{} `json:"metadata,omitempty"`
}

type SnmpDiscoveryResult struct {
	Device      SnmpDeviceIdentity     `json:"device"`
	Vendor      string                 `json:"vendor"`
	Profile     string                 `json:"profile"`
	Sensors     []SnmpDiscoveredSensor `json:"sensors"`
	SensorCount int                    `json:"sensorCount"`
	DurationSec float64                `json:"durationSec"`
	Error       string                 `json:"error,omitempty"`
}

type SnmpDiscoveryProfileInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Modules     []string `json:"modules"`
}

type SnmpSubnetScanRequest struct {
	Subnet    string `json:"subnet" binding:"required"` // CIDR (e.g. 192.168.1.0/24) or range (e.g. 10.0.0.1-10.0.0.25)
	Community string `json:"community"`
	Version   string `json:"version"`
	Port      int    `json:"port"`
	Timeout   int    `json:"timeout"` // Timeout per probe in seconds
	Retries   int    `json:"retries"`
}

type SnmpSubnetHost struct {
	IPAddress string  `json:"ipAddress"`
	Reachable bool    `json:"reachable"`
	Hostname  string  `json:"hostname"`
	Vendor    string  `json:"vendor"`
	SysDescr  string  `json:"sysDescr"`
	SysUptime string  `json:"sysUptime"`
	LatencyMs float64 `json:"latencyMs"`
	Error     string  `json:"error,omitempty"`
}

type SnmpSubnetScanResult struct {
	Subnet      string           `json:"subnet"`
	TotalIPs    int              `json:"totalIps"`
	ScannedIPs  int              `json:"scannedIps"`
	ActiveHosts int              `json:"activeHosts"`
	DurationSec float64          `json:"durationSec"`
	Hosts       []SnmpSubnetHost `json:"hosts"`
}

// ==================== REMOTE HOST DOMAIN ====================

type RemoteHostConfig struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Host          string    `json:"host"`
	Port          int       `json:"port"`
	Username      string    `json:"username"`
	AuthType      string    `json:"authType"`
	Password      *string   `json:"password,omitempty"`
	SSHKey        *string   `json:"sshKey,omitempty"`
	GroupName     string    `json:"groupName"`
	Tags          []string  `json:"tags"`
	Protocol      string    `json:"protocol"`   // ssh, rdp, vnc, telnet
	DeviceType    string    `json:"deviceType"` // vm-linux, vm-windows, router, switch
	UserID        *int      `json:"userId,omitempty"`
	OwnerUsername string    `json:"ownerUsername,omitempty"`
	IsOwner       bool      `json:"isOwner"`
	SharedAccess  string    `json:"sharedAccess,omitempty"` // "owner", "admin", "read", "manage"
	SharesCount   int       `json:"sharesCount"`
	CreatedAt     time.Time `json:"createdAt"`
}

type RemoteHostShare struct {
	ID               string    `json:"id"`
	HostID           string    `json:"hostId"`
	UserID           int       `json:"userId"`
	Username         string    `json:"username"`
	Permission       string    `json:"permission"` // "read" or "manage"
	SharedBy         *int      `json:"sharedBy,omitempty"`
	SharedByUsername string    `json:"sharedByUsername,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}

type SftpFileEntry struct {
	Name        string    `json:"name"`
	IsDir       bool      `json:"isDir"`
	Size        int64     `json:"size"`
	ModTime     time.Time `json:"modTime"`
	Permissions string    `json:"permissions,omitempty"`
}

type WsTerminalMessage struct {
	Type          string `json:"type"`
	Data          string `json:"data,omitempty"`
	Cols          int    `json:"cols,omitempty"`
	Rows          int    `json:"rows,omitempty"`
	Token         string `json:"token,omitempty"`
	HostID        string `json:"hostId,omitempty"`
	HostConfigID  string `json:"hostConfigId,omitempty"`
	SessionID     string `json:"sessionId,omitempty"`
	Message       string `json:"message,omitempty"`
	ForceNew      bool   `json:"forceNew,omitempty"`
	Sequence      uint64 `json:"sequence,omitempty"`
	ResetSequence bool   `json:"resetSequence,omitempty"`
}

type RemoteHostFirewallRule struct {
	ID          string    `json:"id"`
	HostID      string    `json:"hostId"`
	Protocol    string    `json:"protocol"`    // ALL, TCP, UDP, ICMP
	PortRange   string    `json:"portRange"`   // ALL, 22, 80,443, 8000:8500
	SourceIP    string    `json:"sourceIp"`    // 0.0.0.0/0, CIDR, IP
	Action      string    `json:"action"`      // ALLOW, DENY
	Description string    `json:"description"` // User notes/remarks
	IsActive    bool      `json:"isActive"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ==================== TOPOLOGY DOMAIN ====================

type TopologySheet struct {
	ID             int       `json:"id"`
	Name           string    `json:"name"`
	SortOrder      int       `json:"sortOrder"`
	UserID         *int      `json:"userId,omitempty"`
	OwnerUsername  string    `json:"ownerUsername,omitempty"`
	Visibility     string    `json:"visibility"` // "public" or "private"
	IsOwner        bool      `json:"isOwner"`
	UserPermission string    `json:"userPermission,omitempty"` // "owner", "manage", "read", "public"
	SharesCount    int       `json:"sharesCount"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type TopologySheetShare struct {
	ID               string    `json:"id"`
	SheetID          int       `json:"sheetId"`
	UserID           int       `json:"userId"`
	Username         string    `json:"username"`
	Permission       string    `json:"permission"` // "read" or "manage"
	SharedBy         *int      `json:"sharedBy,omitempty"`
	SharedByUsername string    `json:"sharedByUsername,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}

type TopologyDevice struct {
	ID         string                 `json:"id"`
	Name       string                 `json:"name"`
	IPAddress  string                 `json:"ipAddress"`
	DeviceType string                 `json:"deviceType"`
	Status     string                 `json:"status"`
	Sources    []string               `json:"sources"`
	Labels     map[string]interface{} `json:"labels"`
	Interfaces []NetworkInterface     `json:"interfaces"`
	SheetID    *int                   `json:"sheetId,omitempty"`
	X          *float64               `json:"x,omitempty"`
	Y          *float64               `json:"y,omitempty"`
	CreatedAt  time.Time              `json:"createdAt"`
}

type NetworkInterface struct {
	Name     string `json:"name"`
	IP       string `json:"ip"`
	MAC      string `json:"mac"`
	Speed    int64  `json:"speed"`
	SpeedStr string `json:"speedStr"`
	Status   string `json:"status"`
}

type TopologyEdge struct {
	ID          int       `json:"id"`
	SourceID    string    `json:"sourceId"`
	TargetID    string    `json:"targetId"`
	Label       *string   `json:"label,omitempty"`
	SourceLabel *string   `json:"sourceLabel,omitempty"`
	TargetLabel *string   `json:"targetLabel,omitempty"`
	EdgeType    string    `json:"edgeType"`
	SheetID     *int      `json:"sheetId,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

type DevicePingResult struct {
	DeviceID  string    `json:"deviceId"`
	IP        string    `json:"ip"`
	Reachable bool      `json:"reachable"`
	LatencyMS *float64  `json:"latencyMs,omitempty"`
	CheckedAt time.Time `json:"checkedAt"`
}

// ==================== DATABASE BACKUP DOMAIN ====================

type BackupDbConfig struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	DBType       string    `json:"dbType"` // postgresql, mysql, mariadb, sqlserver
	Host         string    `json:"host"`
	Port         int       `json:"port"`
	Username     string    `json:"username"`
	Password     string    `json:"password"`
	DatabaseName string    `json:"databaseName"`
	SSHHost      *string   `json:"sshHost,omitempty"`
	SSHPort      *int      `json:"sshPort,omitempty"`
	SSHUser      *string   `json:"sshUser,omitempty"`
	SSHAuth      *string   `json:"sshAuth,omitempty"`
	SSHPassword  *string   `json:"sshPassword,omitempty"`
	SSHKey       *string   `json:"sshKey,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

type BackupDestination struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	DestType  string                 `json:"destType"` // local, r2, s3, gdrive, nas
	Config    map[string]interface{} `json:"config"`
	IsActive  bool                   `json:"isActive"`
	CreatedAt time.Time              `json:"createdAt"`
}

type BackupHistoryEntry struct {
	ID            string     `json:"id"`
	DBConfigID    *string    `json:"dbConfigId,omitempty"`
	DestinationID *string    `json:"destinationId,omitempty"`
	DBName        string     `json:"dbName"`
	DBType        string     `json:"dbType"`
	DestType      string     `json:"destType"`
	Filename      string     `json:"filename"`
	FileSize      int64      `json:"fileSize"`
	Status        string     `json:"status"` // running, success, failed, cancelled
	ErrorMessage  *string    `json:"errorMessage,omitempty"`
	StartedAt     time.Time  `json:"startedAt"`
	CompletedAt   *time.Time `json:"completedAt,omitempty"`
}

type BackupSchedule struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	ScheduleType       string     `json:"scheduleType"` // "database" or "container"
	DBConfigID         string     `json:"dbConfigId"`
	DBConfigIDs        []string   `json:"dbConfigIds"`
	DockerConnectionID string     `json:"dockerConnectionId"`
	ContainerIDs       []string   `json:"containerIds"`
	StopDuringBackup   bool       `json:"stopDuringBackup"`
	DestinationID      string     `json:"destinationId"`
	CronExpression     string     `json:"cronExpression"`
	IsActive           bool       `json:"isActive"`
	LastRun            *time.Time `json:"lastRun,omitempty"`
	NextRun            *time.Time `json:"nextRun,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
}

type ContainerBackupMetadata struct {
	ID                   string                `json:"id"`
	ContainerID          string                `json:"containerId"`
	ContainerName        string                `json:"containerName"`
	Image                string                `json:"image"`
	BackupTag            string                `json:"backupTag"`
	SourceConnectionID   string                `json:"sourceConnectionId"`
	SourceConnectionName string                `json:"sourceConnectionName"`
	Filename             string                `json:"filename"`
	FilePath             string                `json:"filePath"`
	FileSize             int64                 `json:"fileSize"`
	Status               string                `json:"status"` // success, failed
	CreatedAt            time.Time             `json:"createdAt"`
	Ports                []DockerPortMapping   `json:"ports"`
	Volumes              []DockerVolumeMapping `json:"volumes"`
	Env                  []DockerEnvMapping    `json:"env"`
	RestartPolicy        string                `json:"restartPolicy"`
	NetworkMode          string                `json:"networkMode"`
	Command              string                `json:"command"`
	CPULimit             float64               `json:"cpuLimit"`
	MemoryLimitMB        int64                 `json:"memoryLimitMb"`
}

type BackupContainerRunRequest struct {
	ConnectionID     string `json:"connectionId"`
	ContainerID      string `json:"containerId" binding:"required"`
	ContainerName    string `json:"containerName"`
	CustomName       string `json:"customName"`
	BackupName       string `json:"backupName"`
	StopDuringBackup bool   `json:"stopDuringBackup"`
}

type RestoreContainerRequest struct {
	Filename           string                `json:"filename" binding:"required"`
	TargetConnectionID string                `json:"targetConnectionId"`
	ContainerName      string                `json:"containerName"`
	NewContainerName   string                `json:"newContainerName"`
	Ports              []DockerPortMapping   `json:"ports"`
	PortBindings       map[string]string     `json:"portBindings"`
	Env                []DockerEnvMapping    `json:"env"`
	EnvStrings         []string              `json:"envStrings"`
	Volumes            []DockerVolumeMapping `json:"volumes"`
	RestartPolicy      string                `json:"restartPolicy"`
	StartAfter         *bool                 `json:"startAfter"`
	StartAfterRestore  *bool                 `json:"startAfterRestore"`
	ReplaceExisting    bool                  `json:"replaceExisting"`
}

// ==================== BACKGROUND JOB & QUEUE DOMAIN ====================

type JobStatus string

const (
	JobStatusPending   JobStatus = "pending"
	JobStatusRunning   JobStatus = "running"
	JobStatusCompleted JobStatus = "completed"
	JobStatusFailed    JobStatus = "failed"
	JobStatusCancelled JobStatus = "cancelled"
)

type Job struct {
	ID          string                 `json:"id"`
	Type        string                 `json:"type"` // backup, icmp_ping, topology_scan, snmp_sync, etc.
	Status      JobStatus              `json:"status"`
	Payload     map[string]interface{} `json:"payload"`
	Progress    int                    `json:"progress"` // 0-100%
	Message     string                 `json:"message"`
	Error       string                 `json:"error,omitempty"`
	Retries     int                    `json:"retries"`
	MaxRetries  int                    `json:"maxRetries"`
	CreatedAt   time.Time              `json:"createdAt"`
	StartedAt   *time.Time             `json:"startedAt,omitempty"`
	CompletedAt *time.Time             `json:"completedAt,omitempty"`
}

// ==================== VPS & SYSTEM TELEMETRY DOMAIN ====================

type SystemStats struct {
	AppVersion     string    `json:"appVersion"`
	UptimeSeconds  int64     `json:"uptimeSeconds"`
	GoroutineCount int       `json:"goroutineCount"`
	MemoryAllocMB  float64   `json:"memoryAllocMb"`
	MemoryTotalMB  float64   `json:"memoryTotalMb"`
	CPUUsagePct    float64   `json:"cpuUsagePct"`
	DatabaseStatus string    `json:"databaseStatus"`
	Timestamp      time.Time `json:"timestamp"`
}

type VpsMetrics struct {
	Hostname   string             `json:"hostname"`
	OS         string             `json:"os"`
	Kernel     string             `json:"kernel"`
	Arch       string             `json:"arch"`
	Uptime     string             `json:"uptime"`
	LoadAvg    []float64          `json:"loadAvg"`
	CPU        CpuInfo            `json:"cpu"`
	Memory     MemoryInfo         `json:"memory"`
	Disks      []DiskInfo         `json:"disks"`
	Processes  []ProcessInfo      `json:"processes"`
	Services   []ServiceInfo      `json:"services"`
	Interfaces []NetworkInterface `json:"interfaces"`
}

type CpuInfo struct {
	Model string  `json:"model"`
	Cores int     `json:"cores"`
	Usage float64 `json:"usage"`
}

type MemoryInfo struct {
	Total     int64   `json:"total"`
	Used      int64   `json:"used"`
	Free      int64   `json:"free"`
	Available int64   `json:"available"`
	Percent   float64 `json:"percent"`
}

type DiskInfo struct {
	Filesystem string  `json:"filesystem"`
	Mount      string  `json:"mount"`
	Total      string  `json:"total"`
	Used       string  `json:"used"`
	Available  string  `json:"available"`
	Percent    float64 `json:"percent"`
}

type ProcessInfo struct {
	PID     int     `json:"pid"`
	User    string  `json:"user"`
	CPU     float64 `json:"cpu"`
	Mem     float64 `json:"mem"`
	VSZ     int64   `json:"vsz"`
	RSS     int64   `json:"rss"`
	Command string  `json:"command"`
}

type ServiceInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
	ActiveState string `json:"activeState"`
	SubState    string `json:"subState"`
}

// ==================== NOTIFICATION DOMAIN ====================

type NotificationPayload struct {
	Title     string                 `json:"title"`
	Message   string                 `json:"message"`
	Level     string                 `json:"level"` // info, warning, error, success
	Module    string                 `json:"module"`
	Timestamp time.Time              `json:"timestamp"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// ==================== VAULTWARDEN / BITWARDEN DOMAIN ====================

type VaultwardenConfig struct {
	ID             string                `json:"id"`
	Name           string                `json:"name"`
	ServerURL      string                `json:"serverUrl"`
	Email          string                `json:"email"`
	MasterPassword string                `json:"masterPassword,omitempty"`
	IsActive       bool                  `json:"isActive"`
	LastSyncedAt   *time.Time            `json:"lastSyncedAt,omitempty"`
	CachedCiphers  []VaultCredentialItem `json:"cachedCiphers,omitempty"`
	CachedFolders  []VaultFolder         `json:"cachedFolders,omitempty"`
	UserID         *int                  `json:"userId,omitempty"`
	OwnerUsername  string                `json:"ownerUsername,omitempty"`
	Visibility     string                `json:"visibility"`
	IsOwner        bool                  `json:"isOwner"`
	UserPermission string                `json:"userPermission,omitempty"`
	SharesCount    int                   `json:"sharesCount"`
	CreatedAt      time.Time             `json:"createdAt"`
	UpdatedAt      time.Time             `json:"updatedAt"`
}

type ConnectionShare struct {
	ID               string    `json:"id"`
	ConfigID         string    `json:"configId"`
	UserID           int       `json:"userId"`
	Username         string    `json:"username,omitempty"`
	Permission       string    `json:"permission"` // "read" or "manage"
	SharedBy         *int      `json:"sharedBy,omitempty"`
	SharedByUsername string    `json:"sharedByUsername,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}

type VaultFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type CreateVaultFolderRequest struct {
	Name string `json:"name" binding:"required"`
}

type VaultCredentialItem struct {
	ID           string    `json:"id"`
	FolderID     *string   `json:"folderId,omitempty"`
	FolderName   string    `json:"folderName,omitempty"`
	Name         string    `json:"name"`
	Type         int       `json:"type"` // 1 = Login, 2 = Secure Note, 3 = Card, 4 = Identity
	TypeLabel    string    `json:"typeLabel"`
	Username     string    `json:"username"`
	Password     string    `json:"password"`
	Notes        string    `json:"notes,omitempty"`
	URIs         []string  `json:"uris,omitempty"`
	TOTP         string    `json:"totp,omitempty"`
	RevisionDate time.Time `json:"revisionDate"`
}

type VaultSyncResponse struct {
	Success      bool                  `json:"success"`
	Message      string                `json:"message"`
	TotalItems   int                   `json:"totalItems"`
	LoginsCount  int                   `json:"loginsCount"`
	NotesCount   int                   `json:"notesCount"`
	LastSyncedAt time.Time             `json:"lastSyncedAt"`
	Items        []VaultCredentialItem `json:"items"`
	Folders      []VaultFolder         `json:"folders,omitempty"`
}

type CreateVaultCipherRequest struct {
	Type     int     `json:"type"` // 1 = Login, 2 = Secure Note
	Name     string  `json:"name" binding:"required"`
	Username string  `json:"username"`
	Password string  `json:"password"`
	URI      string  `json:"uri"`
	Notes    string  `json:"notes"`
	FolderID *string `json:"folderId,omitempty"`
}

// ==================== DOCKER & CONTAINER INFRASTRUCTURE DOMAIN ====================

type DockerConnection struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	HostType       string    `json:"hostType"` // "local", "ssh", "tcp"
	Driver         string    `json:"driver"`   // "socket", "ssh", "tcp"
	SocketPath     string    `json:"socketPath"`
	TcpURL         string    `json:"tcpUrl,omitempty"`
	RemoteHostID   *string   `json:"remoteHostId,omitempty"`
	SSHHost        *string   `json:"sshHost,omitempty"`
	SSHPort        *int      `json:"sshPort,omitempty"`
	SSHUser        *string   `json:"sshUser,omitempty"`
	SSHAuth        *string   `json:"sshAuth,omitempty"`
	SSHPassword    *string   `json:"sshPassword,omitempty"`
	SSHKey         *string   `json:"sshKey,omitempty"`
	IsActive       bool      `json:"isActive"`
	IsDefault      bool      `json:"isDefault"`
	UserID         *int      `json:"userId,omitempty"`
	OwnerUsername  string    `json:"ownerUsername,omitempty"`
	Visibility     string    `json:"visibility"`
	IsOwner        bool      `json:"isOwner"`
	UserPermission string    `json:"userPermission,omitempty"`
	SharesCount    int       `json:"sharesCount"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type DockerContainerPort struct {
	IP          string `json:"ip,omitempty"`
	PrivatePort int    `json:"privatePort"`
	PublicPort  int    `json:"publicPort,omitempty"`
	Type        string `json:"type"` // tcp, udp
}

type DockerContainer struct {
	ID             string                `json:"id"`
	Names          []string              `json:"names"`
	Name           string                `json:"name"`
	Image          string                `json:"image"`
	ImageID        string                `json:"imageId"`
	Command        string                `json:"command"`
	Created        int64                 `json:"created"`
	State          string                `json:"state"` // running, exited, paused, restarting
	Status         string                `json:"status"`
	Ports          []DockerContainerPort `json:"ports"`
	Networks       []string              `json:"networks,omitempty"`
	IPAddress      string                `json:"ipAddress,omitempty"`
	Labels         map[string]string     `json:"labels,omitempty"`
	UserID         *int                  `json:"userId,omitempty"`
	OwnerUsername  string                `json:"ownerUsername,omitempty"`
	Visibility     string                `json:"visibility"` // "public" or "private"
	IsOwner        bool                  `json:"isOwner"`
	UserPermission string                `json:"userPermission,omitempty"` // "owner", "manage", "read", "public"
	SharesCount    int                   `json:"sharesCount"`
}

type DockerContainerShare struct {
	ID               string    `json:"id"`
	ConnectionID     string    `json:"connectionId"`
	ContainerID      string    `json:"containerId"`
	UserID           int       `json:"userId"`
	Username         string    `json:"username"`
	Permission       string    `json:"permission"` // "read" or "manage"
	SharedBy         *int      `json:"sharedBy,omitempty"`
	SharedByUsername string    `json:"sharedByUsername,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}

type ContainerMetadata struct {
	ConnectionID  string    `json:"connectionId"`
	ContainerID   string    `json:"containerId"`
	ContainerName string    `json:"containerName"`
	UserID        *int      `json:"userId,omitempty"`
	Username      string    `json:"username,omitempty"`
	Visibility    string    `json:"visibility"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type DockerContainerStats struct {
	ContainerID   string  `json:"containerId"`
	Name          string  `json:"name,omitempty"`
	CPUPercent    float64 `json:"cpuPercent"`
	MemoryUsageMB float64 `json:"memoryUsageMb"`
	MemoryLimitMB float64 `json:"memoryLimitMb"`
	MemoryPercent float64 `json:"memoryPercent"`
	NetworkRxMB   float64 `json:"networkRxMb"`
	NetworkTxMB   float64 `json:"networkTxMb"`

	// Frontend compatibility fields
	MemUsage   int64   `json:"memUsage"`
	MemLimit   int64   `json:"memLimit"`
	MemPercent float64 `json:"memPercent"`
	NetRx      int64   `json:"netRx"`
	NetTx      int64   `json:"netTx"`
	BlockRead  int64   `json:"blockRead"`
	BlockWrite int64   `json:"blockWrite"`
	Pids       int     `json:"pids"`
}

type DockerImage struct {
	ID          string   `json:"id"`
	RepoTags    []string `json:"repoTags"`
	Size        int64    `json:"size"`
	SizeMB      float64  `json:"sizeMb"`
	VirtualSize int64    `json:"virtualSize,omitempty"`
	Created     int64    `json:"created"`
	CreatedStr  string   `json:"createdStr,omitempty"`
	Containers  int      `json:"containers"`
}

type DockerNetwork struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Driver          string            `json:"driver"`
	Scope           string            `json:"scope"`
	Subnet          string            `json:"subnet,omitempty"`
	Gateway         string            `json:"gateway,omitempty"`
	Internal        bool              `json:"internal"`
	EnableIPv6      bool              `json:"enableIPv6"`
	ContainersCount int               `json:"containersCount"`
	Containers      map[string]string `json:"containers,omitempty"` // container ID/Name -> IP
	Created         string            `json:"created,omitempty"`
}

type CreateNetworkRequest struct {
	Name       string `json:"name"`
	Driver     string `json:"driver"`
	Subnet     string `json:"subnet,omitempty"`
	Gateway    string `json:"gateway,omitempty"`
	Internal   bool   `json:"internal"`
	EnableIPv6 bool   `json:"enableIPv6"`
}

type DeployContainerRequest struct {
	Name           string   `json:"name"`
	Image          string   `json:"image"`
	PortBindings   []string `json:"portBindings"`          // e.g. ["8080:80", "443:443"]
	Ports          []string `json:"ports,omitempty"`       // Frontend alias
	VolumeBindings []string `json:"volumeBindings"`        // e.g. ["/data:/app/data"]
	Volumes        []string `json:"volumes,omitempty"`     // Frontend alias
	EnvVars        []string `json:"envVars"`               // e.g. ["FOO=BAR"]
	Environment    []string `json:"environment,omitempty"` // Frontend alias
	RestartPolicy  string   `json:"restartPolicy"`         // "always", "unless-stopped", "no"
	Command        string   `json:"command,omitempty"`     // human-typed argv line, quote-aware split
	CommandArgs    []string `json:"commandArgs,omitempty"` // explicit argv; wins over Command
	NetworkMode    string   `json:"networkMode,omitempty"`
	CPULimit       float64  `json:"cpuLimit,omitempty"`      // Cores limit, 0 = unlimited
	MemoryLimitMB  int64    `json:"memoryLimitMb,omitempty"` // In MB, 0 = unlimited
	MemoryLimit    int64    `json:"memoryLimit,omitempty"`   // In bytes fallback
	AutoRemove     bool     `json:"autoRemove,omitempty"`
	StartAfter     *bool    `json:"startAfter,omitempty"` // Auto start container (default true)
	Visibility     string   `json:"visibility,omitempty"` // "public" or "private"
	UserID         *int     `json:"userId,omitempty"`
	OwnerUsername  string   `json:"ownerUsername,omitempty"`
}

func (r *DeployContainerRequest) Normalize() {
	if r.Visibility != "public" {
		r.Visibility = "private"
	}
	if len(r.PortBindings) == 0 && len(r.Ports) > 0 {
		r.PortBindings = r.Ports
	}
	if len(r.VolumeBindings) == 0 && len(r.Volumes) > 0 {
		r.VolumeBindings = r.Volumes
	}
	if len(r.EnvVars) == 0 && len(r.Environment) > 0 {
		r.EnvVars = r.Environment
	}
	// Clean and normalize env vars (strip accidental outer quotes around values)
	for i, e := range r.EnvVars {
		e = strings.TrimSpace(e)
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.TrimSpace(parts[1])
			if (strings.HasPrefix(v, "\"") && strings.HasSuffix(v, "\"")) ||
				(strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'")) {
				if len(v) >= 2 {
					v = v[1 : len(v)-1]
				}
			}
			r.EnvVars[i] = k + "=" + v
		} else {
			r.EnvVars[i] = e
		}
	}
	if r.MemoryLimitMB == 0 && r.MemoryLimit > 0 {
		r.MemoryLimitMB = r.MemoryLimit / (1024 * 1024)
	}
	if r.RestartPolicy == "" {
		r.RestartPolicy = "unless-stopped"
	}
}

type DockerPortMapping struct {
	HostPort      string `json:"hostPort"`
	ContainerPort string `json:"containerPort"`
	Protocol      string `json:"protocol"`
}

type DockerVolumeMapping struct {
	HostPath      string `json:"hostPath"`
	ContainerPath string `json:"containerPath"`
	ReadOnly      bool   `json:"readonly"`
}

type DockerEnvMapping struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type ContainerInspectDetails struct {
	ID            string                `json:"id"`
	Name          string                `json:"name"`
	Image         string                `json:"image"`
	Command       string                `json:"command"`
	State         string                `json:"state"` // running, exited, paused, etc.
	IsRunning     bool                  `json:"isRunning"`
	Ports         []DockerPortMapping   `json:"ports"`
	Volumes       []DockerVolumeMapping `json:"volumes"`
	Env           []DockerEnvMapping    `json:"env"`
	RestartPolicy string                `json:"restartPolicy"`
	NetworkMode   string                `json:"networkMode"`
	CPULimit      float64               `json:"cpuLimit"`      // 0 = unlimited
	MemoryLimitMB int64                 `json:"memoryLimitMb"` // in MB, 0 = unlimited
}

type DockerSystemInfo struct {
	ServerVersion     string  `json:"serverVersion"`
	Containers        int     `json:"containers"`
	ContainersRunning int     `json:"containersRunning"`
	ContainersPaused  int     `json:"containersPaused"`
	ContainersStopped int     `json:"containersStopped"`
	Images            int     `json:"images"`
	OperatingSystem   string  `json:"operatingSystem"`
	OSType            string  `json:"osType"`
	Architecture      string  `json:"architecture"`
	NCPU              int     `json:"ncpu"`
	MemTotalMB        float64 `json:"memTotalMb"`
}

// ==================== VISUAL REPORTS DOMAIN ====================

type VisualReportHeaderConfig struct {
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	ShowDate   bool   `json:"showDate"`
	LogoText   string `json:"logoText"`
	TotalPages int    `json:"totalPages,omitempty"`
}

type VisualReport struct {
	ID              string                   `json:"id"`
	Name            string                   `json:"name"`
	Description     string                   `json:"description"`
	Mode            string                   `json:"mode"`            // "document" (multi-page A4) or "grid" (dashboard)
	PageOrientation string                   `json:"pageOrientation"` // "portrait" or "landscape"
	HeaderConfig    VisualReportHeaderConfig `json:"headerConfig"`
	UserID          *int                     `json:"userId,omitempty"`
	Widgets         []VisualReportWidget     `json:"widgets,omitempty"`
	CreatedAt       time.Time                `json:"createdAt"`
	UpdatedAt       time.Time                `json:"updatedAt"`
}

type VisualReportWidget struct {
	ID           string                 `json:"id"`
	ReportID     string                 `json:"reportId"`
	PageNumber   int                    `json:"pageNumber"`
	Title        string                 `json:"title"`
	ChartType    string                 `json:"chartType"`  // "line", "bar", "area", "gauge", "table", "metric_card"
	SourceType   string                 `json:"sourceType"` // "opensearch", "grafana"
	SourceConfig map[string]interface{} `json:"sourceConfig"`
	TimeRange    string                 `json:"timeRange"` // "1h", "24h", "7d", "30d"
	Theme        string                 `json:"theme"`
	WidthPercent int                    `json:"widthPercent"` // 50 (Half Width), 100 (Full Width)
	SortOrder    int                    `json:"sortOrder"`
	CreatedAt    time.Time              `json:"createdAt"`
}

type ReportDataPoint struct {
	Timestamp string  `json:"timestamp"`
	Label     string  `json:"label"`
	Value     float64 `json:"value"`
}

type ReportWidgetSummary struct {
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Avg      float64 `json:"avg"`
	Current  float64 `json:"current"`
	Total    float64 `json:"total"`
	Count    int     `json:"count"`
	Unit     string  `json:"unit"`
	PeakTime string  `json:"peakTime,omitempty"`
}

type ReportQueryDataRequest struct {
	SourceType   string                 `json:"sourceType"` // "opensearch", "grafana"
	SourceConfig map[string]interface{} `json:"sourceConfig"`
	TimeRange    string                 `json:"timeRange"` // "1h", "24h", "7d", "30d"
	MetricKey    string                 `json:"metricKey,omitempty"`
}

type ReportSeries struct {
	Name    string              `json:"name"`
	Host    string              `json:"host,omitempty"`
	Points  []ReportDataPoint   `json:"points"`
	Summary ReportWidgetSummary `json:"summary,omitempty"`
}

type ReportQueryDataResponse struct {
	Title       string              `json:"title"`
	SourceType  string              `json:"sourceType"`
	Points      []ReportDataPoint   `json:"points"`
	Summary     ReportWidgetSummary `json:"summary"`
	Series      []ReportSeries      `json:"series,omitempty"`
	Categories  []string            `json:"categories,omitempty"`
	TableRows   []map[string]any    `json:"tableRows,omitempty"`
	IsConnected bool                `json:"isConnected"`
	Message     string              `json:"message,omitempty"`
}

// ==================== STATUS PAGES DOMAIN ====================

type StatusPage struct {
	ID              string               `json:"id"`
	Title           string               `json:"title"`
	Slug            string               `json:"slug"`
	Description     string               `json:"description"`
	FooterText      string               `json:"footerText"`
	Theme           string               `json:"theme"`           // "auto", "dark", "light"
	RefreshInterval int                  `json:"refreshInterval"` // in seconds, default 60
	IsPublic        bool                 `json:"isPublic"`
	IsPublished     bool                 `json:"isPublished"`
	ShowTags        bool                 `json:"showTags"`
	CustomCSS       string               `json:"customCss"`
	UserID          *int                 `json:"userId,omitempty"`
	Groups          []StatusPageGroup    `json:"groups,omitempty"`
	Items           []StatusPageItem     `json:"items,omitempty"`
	Incidents       []StatusPageIncident `json:"incidents,omitempty"`
	CreatedAt       time.Time            `json:"createdAt"`
	UpdatedAt       time.Time            `json:"updatedAt"`
}

type StatusPageGroup struct {
	ID        string           `json:"id"`
	PageID    string           `json:"pageId"`
	Name      string           `json:"name"`
	SortOrder int              `json:"sortOrder"`
	Items     []StatusPageItem `json:"items,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
}

type StatusPageItem struct {
	ID           string                 `json:"id"`
	PageID       string                 `json:"pageId"`
	GroupID      *string                `json:"groupId,omitempty"`
	Name         string                 `json:"name"`
	SourceType   string                 `json:"sourceType"` // "topology", "opensearch", "prometheus", "grafana", "remote_server"
	SourceID     *string                `json:"sourceId,omitempty"`
	SourceConfig map[string]interface{} `json:"sourceConfig"`
	Description  string                 `json:"description"`
	SortOrder    int                    `json:"sortOrder"`
	CreatedAt    time.Time              `json:"createdAt"`
}

type StatusPageIncident struct {
	ID        string    `json:"id"`
	PageID    string    `json:"pageId"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`   // "investigating", "identified", "monitoring", "resolved", "maintenance"
	Severity  string    `json:"severity"` // "info", "minor", "major", "critical"
	Message   string    `json:"message"`
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type StatusItemLiveResult struct {
	ItemID      string                 `json:"itemId"`
	Name        string                 `json:"name"`
	GroupID     *string                `json:"groupId,omitempty"`
	SourceType  string                 `json:"sourceType"`
	SourceID    *string                `json:"sourceId,omitempty"`
	Status      string                 `json:"status"` // "operational", "degraded", "down", "maintenance", "unknown"
	LatencyMs   *float64               `json:"latencyMs,omitempty"`
	Message     string                 `json:"message,omitempty"`
	Description string                 `json:"description,omitempty"`
	Details     map[string]interface{} `json:"details,omitempty"`
	CheckedAt   time.Time              `json:"checkedAt"`
}

type StatusPageGroupReport struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	SortOrder int                    `json:"sortOrder"`
	Items     []StatusItemLiveResult `json:"items"`
}

type StatusPageLiveReport struct {
	PageID          string                  `json:"pageId"`
	Title           string                  `json:"title"`
	Slug            string                  `json:"slug"`
	Description     string                  `json:"description"`
	FooterText      string                  `json:"footerText"`
	Theme           string                  `json:"theme"`
	RefreshInterval int                     `json:"refreshInterval"`
	IsPublic        bool                    `json:"isPublic"`
	OverallStatus   string                  `json:"overallStatus"` // "operational", "partial_outage", "major_outage", "maintenance"
	OverallMessage  string                  `json:"overallMessage"`
	ActiveIncidents []StatusPageIncident    `json:"activeIncidents"`
	Groups          []StatusPageGroupReport `json:"groups"`
	UngroupedItems  []StatusItemLiveResult  `json:"ungroupedItems,omitempty"`
	LastChecked     time.Time               `json:"lastChecked"`
}

type StatusPageSourceOption struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	SourceType string `json:"sourceType"` // "topology", "opensearch", "prometheus", "grafana", "remote_server"
	Detail     string `json:"detail,omitempty"`
	IPOrHost   string `json:"ipOrHost,omitempty"`
	Status     string `json:"status,omitempty"`
}

// ==================== MONITORING INSTANCES DOMAIN ====================

type MonitoringInstance struct {
	ID               string               `json:"id"`
	Name             string               `json:"name"`
	Host             string               `json:"host"`
	IPAddress        string               `json:"ipAddress"`
	Hostname         string               `json:"hostname,omitempty"`
	Port             int                  `json:"port"`
	InstanceType     string               `json:"instanceType"` // "vm", "docker", "server"
	GroupName        string               `json:"groupName"`
	Tags             []string             `json:"tags"`
	PrometheusTarget string               `json:"prometheusTarget"`
	RemoteHostID     *string              `json:"remoteHostId,omitempty"`
	MetricSource     string               `json:"metricSource"` // "ssh", "prometheus"
	LastMetricsAt    *time.Time           `json:"lastMetricsAt,omitempty"`
	UserID           *int                 `json:"userId,omitempty"`
	OwnerUsername    string               `json:"ownerUsername,omitempty"`
	Visibility       string               `json:"visibility"` // "public", "private"
	AlertEnabled     bool                 `json:"alertEnabled"`
	Notes            string               `json:"notes,omitempty"`
	IsOwner          bool                 `json:"isOwner"`
	UserPermission   string               `json:"userPermission,omitempty"` // "read", "manage"
	SharesCount      int                  `json:"sharesCount"`
	CreatedAt        time.Time            `json:"createdAt"`
	UpdatedAt        time.Time            `json:"updatedAt"`
	LiveMetrics      *InstanceLiveMetrics `json:"liveMetrics,omitempty"`
}

type MonitoringInstanceShare struct {
	ID               string    `json:"id"`
	InstanceID       string    `json:"instanceId"`
	UserID           int       `json:"userId"`
	Username         string    `json:"username,omitempty"`
	Permission       string    `json:"permission"` // "read", "manage"
	SharedBy         *int      `json:"sharedBy,omitempty"`
	SharedByUsername string    `json:"sharedByUsername,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}

type InstanceDiskMetric struct {
	Mountpoint string  `json:"mountpoint"`
	Device     string  `json:"device,omitempty"`
	FSType     string  `json:"fsType,omitempty"`
	UsagePct   float64 `json:"usagePct"`
	UsedBytes  float64 `json:"usedBytes"`
	TotalBytes float64 `json:"totalBytes"`
	FreeBytes  float64 `json:"freeBytes"`
	UsageHuman string  `json:"usageHuman"`
}

type InstanceLiveMetrics struct {
	IsOnline         bool                 `json:"isOnline"`
	DetectedHostname string               `json:"detectedHostname,omitempty"` // Real hostname from OpenTelemetry
	AgentVersion     string               `json:"agentVersion"`               // e.g. "0.159.0" or "N/A"
	HasOTel          bool                 `json:"hasOtel"`                    // true if OpenTelemetry data reported
	CPUPct           *float64             `json:"cpuPct"`                     // nil or float
	CPUCount         int                  `json:"cpuCount"`                   // vCPU count
	CPUPhysicalCount int                  `json:"cpuPhysicalCount,omitempty"` // physical cores count
	CPULoad1m        *float64             `json:"cpuLoad1m,omitempty"`        // 1m load avg
	CPULoad5m        *float64             `json:"cpuLoad5m,omitempty"`        // 5m load avg
	CPULoad15m       *float64             `json:"cpuLoad15m,omitempty"`       // 15m load avg
	MemPct           *float64             `json:"memPct"`
	MemUsedBytes     float64              `json:"memUsedBytes"`
	MemFreeBytes     float64              `json:"memFreeBytes"`
	MemTotalBytes    float64              `json:"memTotalBytes"`
	DiskPct          *float64             `json:"diskPct"` // overall disk %
	DiskUsedBytes    float64              `json:"diskUsedBytes"`
	DiskFreeBytes    float64              `json:"diskFreeBytes"`
	DiskTotalBytes   float64              `json:"diskTotalBytes"`
	Disks            []InstanceDiskMetric `json:"disks"`
	NetDownloadMB    float64              `json:"netDownloadMb"` // MB/s
	NetUploadMB      float64              `json:"netUploadMb"`   // MB/s
	NetTotalMB       float64              `json:"netTotalMb"`    // MB/s
	UptimeSeconds    *float64             `json:"uptimeSeconds,omitempty"`
	UptimeHuman      string               `json:"uptimeHuman,omitempty"`
	OSVersion        string               `json:"osVersion,omitempty"`
	Temperature      *float64             `json:"temperature,omitempty"`
	GPUUsagePct      *float64             `json:"gpuUsagePct,omitempty"`
	LastUpdated      time.Time            `json:"lastUpdated"`
}

type MetricHistoryPoint struct {
	Timestamp int64   `json:"timestamp"` // Unix timestamp in seconds
	Value     float64 `json:"value"`
}

type InstanceHistorySeries struct {
	MetricName string               `json:"metricName"`
	Unit       string               `json:"unit"`
	Points     []MetricHistoryPoint `json:"points"`
}

type InstanceHistoryResponse struct {
	InstanceID string               `json:"instanceId"`
	TimeRange  string               `json:"timeRange"` // "1h", "6h", "24h", "7d"
	CPU        []MetricHistoryPoint `json:"cpu"`
	Memory     []MetricHistoryPoint `json:"memory"`
	Disk       []MetricHistoryPoint `json:"disk"`
	NetIn      []MetricHistoryPoint `json:"netIn"`
	NetOut     []MetricHistoryPoint `json:"netOut"`
}

type DockerContainerMetric struct {
	ID                string    `json:"id"`
	ContainerID       string    `json:"containerId"`
	ContainerName     string    `json:"containerName"`
	ContainerHostname string    `json:"containerHostname"`
	ImageName         string    `json:"imageName"`
	Runtime           string    `json:"runtime"`
	Hostname          string    `json:"hostname"`
	IPAddress         string    `json:"ipAddress"`
	Environment       string    `json:"environment"`
	IsOnline          bool      `json:"isOnline"`
	CPUPct            *float64  `json:"cpuPct"`
	CPUTotalNs        float64   `json:"cpuTotalNs"`
	CPUKernelNs       float64   `json:"cpuKernelNs"`
	CPUUserNs         float64   `json:"cpuUserNs"`
	MemPct            *float64  `json:"memPct"`
	MemUsageBytes     float64   `json:"memUsageBytes"`
	MemLimitBytes     float64   `json:"memLimitBytes"`
	MemCacheBytes     float64   `json:"memCacheBytes"`
	NetRxBytes        float64   `json:"netRxBytes"`
	NetTxBytes        float64   `json:"netTxBytes"`
	NetRxRateMB       float64   `json:"netRxRateMb"`
	NetTxRateMB       float64   `json:"netTxRateMb"`
	NetRxDropped      float64   `json:"netRxDropped"`
	NetTxDropped      float64   `json:"netTxDropped"`
	BlockReadBytes    float64   `json:"blockReadBytes"`
	BlockWriteBytes   float64   `json:"blockWriteBytes"`
	BlockReadRateMB   float64   `json:"blockReadRateMb"`
	BlockWriteRateMB  float64   `json:"blockWriteRateMb"`
	LastUpdated       time.Time `json:"lastUpdated"`
}

type CreateMonitoringInstanceRequest struct {
	Name             string   `json:"name" binding:"required"`
	Host             string   `json:"host" binding:"required"`
	IPAddress        string   `json:"ipAddress"`
	Hostname         string   `json:"hostname"`
	Port             int      `json:"port"`
	InstanceType     string   `json:"instanceType"` // "vm", "docker", "server"
	GroupName        string   `json:"groupName"`
	Tags             []string `json:"tags"`
	PrometheusTarget string   `json:"prometheusTarget"`
	RemoteHostID     *string  `json:"remoteHostId"`
	MetricSource     string   `json:"metricSource,omitempty"` // "ssh", "prometheus"
	Visibility       string   `json:"visibility"`
	AlertEnabled     bool     `json:"alertEnabled"`
	Notes            string   `json:"notes"`
	SSHPort          int      `json:"sshPort,omitempty"`
	SSHUsername      string   `json:"sshUsername,omitempty"`
	SSHAuthType      string   `json:"sshAuthType,omitempty"`
	SSHPassword      string   `json:"sshPassword,omitempty"`
	SSHKey           string   `json:"sshKey,omitempty"`
}

type UpdateMonitoringInstanceRequest struct {
	Name             string   `json:"name" binding:"required"`
	Host             string   `json:"host" binding:"required"`
	IPAddress        string   `json:"ipAddress"`
	Hostname         string   `json:"hostname"`
	Port             int      `json:"port"`
	InstanceType     string   `json:"instanceType"`
	GroupName        string   `json:"groupName"`
	Tags             []string `json:"tags"`
	PrometheusTarget string   `json:"prometheusTarget"`
	RemoteHostID     *string  `json:"remoteHostId"`
	MetricSource     string   `json:"metricSource,omitempty"` // "ssh", "prometheus"
	Visibility       string   `json:"visibility"`
	AlertEnabled     bool     `json:"alertEnabled"`
	Notes            string   `json:"notes"`
	SSHPort          int      `json:"sshPort,omitempty"`
	SSHUsername      string   `json:"sshUsername,omitempty"`
	SSHAuthType      string   `json:"sshAuthType,omitempty"`
	SSHPassword      string   `json:"sshPassword,omitempty"`
	SSHKey           string   `json:"sshKey,omitempty"`
}

type SyncRemoteHostsRequest struct {
	HostIDs []string `json:"hostIds"`
}

type ShareMonitoringInstanceRequest struct {
	UserID     int    `json:"userId" binding:"required"`
	Permission string `json:"permission" binding:"required"` // "read", "manage"
}

// =========================================================================
// =========================================================================
// IPAM (IP Address Management) Domain Models
// =========================================================================

type IpamSubnet struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	CIDR           string     `json:"cidr"`
	IPVersion      string     `json:"ipVersion"` // "ipv4", "ipv6"
	Gateway        string     `json:"gateway"`
	VlanID         int        `json:"vlanId"`
	VRF            string     `json:"vrf"`
	Description    string     `json:"description"`
	ScanInterval   string     `json:"scanInterval"` // "manual", "6h", "12h", "1d", "3d"
	LastScannedAt  *time.Time `json:"lastScannedAt"`
	NextScanAt     *time.Time `json:"nextScanAt"`
	TotalIPs       int        `json:"totalIps"`
	TotalUsedIPs   int        `json:"totalUsedIps"`
	TotalUnusedIPs int        `json:"totalUnusedIps"`
	UserID         *int       `json:"userId"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

type IpamAddress struct {
	ID             string     `json:"id"`
	SubnetID       string     `json:"subnetId"`
	IPAddress      string     `json:"ipAddress"`
	IPVersion      string     `json:"ipVersion"` // "ipv4", "ipv6"
	Status         string     `json:"status"`    // "active", "reserved", "discovered", "offline"
	Hostname       string     `json:"hostname"`
	MACAddress     string     `json:"macAddress"`
	MACVendor      string     `json:"macVendor"`
	OSFamily       string     `json:"osFamily"`   // "Windows", "Linux", "Android", "Apple iOS/macOS", "Network Device", "Unknown"
	DeviceType     string     `json:"deviceType"` // "Server", "Workstation", "Mobile", "Router", "Switch", "Gateway", "Printer", "VM", "IoT Device", "Unknown"
	IsOnline       bool       `json:"isOnline"`
	ResponseTimeMS int        `json:"responseTimeMs"`
	LastSeenAt     *time.Time `json:"lastSeenAt"`
	Notes          string     `json:"notes"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

type IpamScanLog struct {
	ID           string    `json:"id"`
	SubnetID     string    `json:"subnetId"`
	StartedAt    time.Time `json:"startedAt"`
	FinishedAt   time.Time `json:"finishedAt"`
	DurationMS   int       `json:"durationMs"`
	ScannedIPs   int       `json:"scannedIps"`
	FoundActive  int       `json:"foundActive"`
	Status       string    `json:"status"` // "success", "failed"
	ErrorMessage string    `json:"errorMessage"`
}

type CreateIpamSubnetRequest struct {
	Name         string `json:"name" binding:"required"`
	CIDR         string `json:"cidr" binding:"required"`
	IPVersion    string `json:"ipVersion"` // "ipv4", "ipv6"
	Gateway      string `json:"gateway"`
	VlanID       int    `json:"vlanId"`
	VRF          string `json:"vrf"`
	Description  string `json:"description"`
	ScanInterval string `json:"scanInterval"` // "manual", "6h", "12h", "1d", "3d"
}

type UpdateIpamSubnetRequest struct {
	Name         string `json:"name" binding:"required"`
	Gateway      string `json:"gateway"`
	VlanID       int    `json:"vlanId"`
	VRF          string `json:"vrf"`
	Description  string `json:"description"`
	ScanInterval string `json:"scanInterval"` // "manual", "6h", "12h", "1d", "3d"
}

type SaveIpamAddressRequest struct {
	SubnetID   string `json:"subnetId" binding:"required"`
	IPAddress  string `json:"ipAddress" binding:"required"`
	IPVersion  string `json:"ipVersion"`
	Status     string `json:"status"` // "active", "reserved", "discovered"
	Hostname   string `json:"hostname"`
	MACAddress string `json:"macAddress"`
	MACVendor  string `json:"macVendor"`
	OSFamily   string `json:"osFamily"`
	DeviceType string `json:"deviceType"`
	Notes      string `json:"notes"`
}

type UpdateIpamAddressRequest struct {
	Status     string `json:"status"` // "active", "reserved", "discovered"
	Hostname   string `json:"hostname"`
	MACAddress string `json:"macAddress"`
	MACVendor  string `json:"macVendor"`
	OSFamily   string `json:"osFamily"`
	DeviceType string `json:"deviceType"`
	Notes      string `json:"notes"`
}

type IpamSummaryStats struct {
	TotalSubnets    int `json:"totalSubnets"`
	TotalMonitored  int `json:"totalMonitored"`
	TotalUsedIPs    int `json:"totalUsedIps"`
	TotalUnusedIPs  int `json:"totalUnusedIps"`
	TotalDiscovered int `json:"totalDiscovered"`
	TotalOnline     int `json:"totalOnline"`
}

type IpamScanAllResponse struct {
	TotalSubnets int           `json:"totalSubnets"`
	ScannedCount int           `json:"scannedCount"`
	TotalActive  int           `json:"totalActive"`
	Results      []IpamScanLog `json:"results"`
	Errors       []string      `json:"errors"`
}

// ==================== SERVER INVENTORY DOMAIN ====================

type ServerInventoryItem struct {
	ID                     string     `json:"id"`
	RemoteHostID           *string    `json:"remoteHostId,omitempty"`
	RemoteHostName         *string    `json:"remoteHostName,omitempty"`
	ServerName             string     `json:"serverName"`
	IPAddress              string     `json:"ipAddress"`
	OSVersion              string     `json:"osVersion"`
	OSType                 string     `json:"osType"`
	ArchitectureType       string     `json:"architectureType"`
	ProcessorModel         string     `json:"processorModel"`
	TotalCore              string     `json:"totalCore"`
	TotalMemory            string     `json:"totalMemory"`
	TotalDimmMemory        string     `json:"totalDimmMemory"`
	TotalStorageSize       string     `json:"totalStorageSize"`
	TotalDiskCount         string     `json:"totalDiskCount"`
	TotalNetworkInterfaces string     `json:"totalNetworkInterfaces"`
	GPUModel               string     `json:"gpuModel"`
	GPUType                string     `json:"gpuType"`
	TotalVRAM              string     `json:"totalVram"`
	Status                 string     `json:"status"` // "active", "maintenance", "offline"
	Notes                  string     `json:"notes"`
	UserID                 *int       `json:"userId,omitempty"`
	OwnerUsername          *string    `json:"ownerUsername,omitempty"`
	LastSyncedAt           *time.Time `json:"lastSyncedAt,omitempty"`
	CreatedAt              time.Time  `json:"createdAt"`
	UpdatedAt              time.Time  `json:"updatedAt"`
}

type CreateServerInventoryRequest struct {
	RemoteHostID           *string `json:"remoteHostId"`
	ServerName             string  `json:"serverName" binding:"required"`
	IPAddress              string  `json:"ipAddress" binding:"required"`
	OSVersion              string  `json:"osVersion"`
	OSType                 string  `json:"osType"`
	ArchitectureType       string  `json:"architectureType"`
	ProcessorModel         string  `json:"processorModel"`
	TotalCore              string  `json:"totalCore"`
	TotalMemory            string  `json:"totalMemory"`
	TotalDimmMemory        string  `json:"totalDimmMemory"`
	TotalStorageSize       string  `json:"totalStorageSize"`
	TotalDiskCount         string  `json:"totalDiskCount"`
	TotalNetworkInterfaces string  `json:"totalNetworkInterfaces"`
	GPUModel               string  `json:"gpuModel"`
	GPUType                string  `json:"gpuType"`
	TotalVRAM              string  `json:"totalVram"`
	Status                 string  `json:"status"`
	Notes                  string  `json:"notes"`
}

type UpdateServerInventoryRequest struct {
	RemoteHostID           *string `json:"remoteHostId"`
	ServerName             string  `json:"serverName" binding:"required"`
	IPAddress              string  `json:"ipAddress" binding:"required"`
	OSVersion              string  `json:"osVersion"`
	OSType                 string  `json:"osType"`
	ArchitectureType       string  `json:"architectureType"`
	ProcessorModel         string  `json:"processorModel"`
	TotalCore              string  `json:"totalCore"`
	TotalMemory            string  `json:"totalMemory"`
	TotalDimmMemory        string  `json:"totalDimmMemory"`
	TotalStorageSize       string  `json:"totalStorageSize"`
	TotalDiskCount         string  `json:"totalDiskCount"`
	TotalNetworkInterfaces string  `json:"totalNetworkInterfaces"`
	GPUModel               string  `json:"gpuModel"`
	GPUType                string  `json:"gpuType"`
	TotalVRAM              string  `json:"totalVram"`
	Status                 string  `json:"status"`
	Notes                  string  `json:"notes"`
}

type ServerInventoryStats struct {
	TotalServers     int `json:"totalServers"`
	ActiveServers    int `json:"activeServers"`
	SyncedFromRemote int `json:"syncedFromRemote"`
	ManualServers    int `json:"manualServers"`
	WithGPUCount     int `json:"withGpuCount"`
}

type BulkImportServerResult struct {
	TotalProcessed int      `json:"totalProcessed"`
	CreatedCount   int      `json:"createdCount"`
	UpdatedCount   int      `json:"updatedCount"`
	FailedCount    int      `json:"failedCount"`
	Errors         []string `json:"errors"`
}

// ==================== SYSTEM EVENTS & INCIDENT CENTER DOMAIN ====================

type SystemEvent struct {
	ID         string                 `json:"id"`
	SourceType string                 `json:"sourceType"` // "instance", "container", "opensearch", "backup"
	SourceID   string                 `json:"sourceId"`
	SourceName string                 `json:"sourceName"`
	EventType  string                 `json:"eventType"` // "cpu_threshold", "mem_threshold", "disk_threshold", "host_offline", "container_stopped", "cluster_health", "backup_failed"
	Severity   string                 `json:"severity"`  // "critical", "warning", "info"
	Title      string                 `json:"title"`
	Message    string                 `json:"message"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
	Status     string                 `json:"status"` // "active", "resolved", "acknowledged"
	StartedAt  time.Time              `json:"startedAt"`
	ResolvedAt *time.Time             `json:"resolvedAt,omitempty"`
	CreatedAt  time.Time              `json:"createdAt"`
	UpdatedAt  time.Time              `json:"updatedAt"`
}

type EventSummary struct {
	TotalActive   int                  `json:"totalActive"`
	CriticalCount int                  `json:"criticalCount"`
	WarningCount  int                  `json:"warningCount"`
	InfoCount     int                  `json:"infoCount"`
	StatusCounts  EventStatusCounts    `json:"statusCounts"`
	Instances     InstanceEventStats   `json:"instances"`
	Containers    ContainerEventStats  `json:"containers"`
	OpenSearch    OpenSearchEventStats `json:"openSearch"`
	Backups       BackupEventStats     `json:"backups"`
	ActiveEvents  []SystemEvent        `json:"activeEvents"`
	LastCheckedAt time.Time            `json:"lastCheckedAt"`
}

type EventStatusCounts struct {
	Total                int `json:"total"`
	Active               int `json:"active"`
	Acknowledged         int `json:"acknowledged"`
	Resolved             int `json:"resolved"`
	ActiveCritical       int `json:"activeCritical"`
	AcknowledgedCritical int `json:"acknowledgedCritical"`
	ResolvedCritical     int `json:"resolvedCritical"`
	ActiveWarning        int `json:"activeWarning"`
	AcknowledgedWarning  int `json:"acknowledgedWarning"`
	ResolvedWarning      int `json:"resolvedWarning"`
}

type InstanceEventStats struct {
	Total    int `json:"total"`
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Healthy  int `json:"healthy"`
	Offline  int `json:"offline"`
}

type ContainerEventStats struct {
	Total    int `json:"total"`
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Healthy  int `json:"healthy"`
	Stopped  int `json:"stopped"`
}

type OpenSearchEventStats struct {
	Status           string `json:"status"` // "green", "yellow", "red", "offline", "unconfigured"
	ClusterName      string `json:"clusterName"`
	ActiveNodes      int    `json:"activeNodes"`
	UnassignedShards int    `json:"unassignedShards"`
}

type BackupEventStats struct {
	Total24h   int `json:"total24h"`
	Failed24h  int `json:"failed24h"`
	Success24h int `json:"success24h"`
	Running    int `json:"running"`
}

// ==================== HAPROXY CONFIG ====================

type HAProxyFrontend struct {
	Name           string `json:"name"`
	Bind           string `json:"bind"`
	Mode           string `json:"mode"` // http or tcp
	DefaultBackend string `json:"defaultBackend"`
}

type HAProxyBackendServer struct {
	Name    string `json:"name"`
	Address string `json:"address"` // host:port
	Options string `json:"options"` // e.g. "check weight 10"
}

type HAProxyBackend struct {
	Name    string                 `json:"name"`
	Mode    string                 `json:"mode"` // http or tcp
	Balance string                 `json:"balance"`
	Servers []HAProxyBackendServer `json:"servers"`
}

type HAProxyConfig struct {
	HostID    string            `json:"hostId"`
	Mode      string            `json:"mode"` // "form" or "raw"
	Frontends []HAProxyFrontend `json:"frontends"`
	Backends  []HAProxyBackend  `json:"backends"`
	Raw       string            `json:"raw"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

// ==================== WIREGUARD VPN ====================

type WireGuardClientConfig struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

type WireGuardPeer struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	PublicKey    string    `json:"publicKey"`
	PrivateKey   string    `json:"-"`       // stored encrypted, only used to render the client file
	PresharedKey string    `json:"-"`       // stored encrypted, never sent in list responses
	Address      string    `json:"address"` // client address, e.g. 10.8.0.2/32
	AllowedIPs   string    `json:"allowedIps"`
	CreatedAt    time.Time `json:"createdAt"`
	// HasPrivateKey is false for peers imported from a server config or added
	// with an existing public key; their .conf/QR cannot be generated here.
	HasPrivateKey bool `json:"hasPrivateKey"`
	// ClientConfigs lists saved snapshots of the rendered client .conf.
	ClientConfigs []WireGuardClientConfig `json:"clientConfigs,omitempty"`
	// Live fields filled from wg show
	Endpoint        string `json:"endpoint,omitempty"`
	LatestHandshake int64  `json:"latestHandshake,omitempty"`
	TransferRx      int64  `json:"transferRx,omitempty"`
	TransferTx      int64  `json:"transferTx,omitempty"`
	Connected       bool   `json:"connected,omitempty"`
}

type WireGuardConfig struct {
	HostID           string          `json:"hostId"`
	Interface        string          `json:"interface"`
	Address          string          `json:"address"` // server address, e.g. 10.8.0.1/24
	ListenPort       int             `json:"listenPort"`
	Endpoint         string          `json:"endpoint"` // public host:port written into client configs
	DNS              string          `json:"dns"`
	NatEnabled       bool            `json:"natEnabled"`
	NatInterface     string          `json:"natInterface"`
	MTU              int             `json:"mtu"`
	ClientAllowedIPs string          `json:"clientAllowedIPs"`
	Keepalive        int             `json:"keepalive"`
	ServerPublicKey  string          `json:"serverPublicKey"`
	ServerPrivateKey string          `json:"-"` // stored encrypted
	Peers            []WireGuardPeer `json:"peers"`
	UpdatedAt        time.Time       `json:"updatedAt"`
	Installed        bool            `json:"installed"`
	Active           bool            `json:"active"`
	StatusMessage    string          `json:"statusMessage,omitempty"`
}

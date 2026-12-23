package store

import (
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
)

type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

type Tunnel struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	TokenHash     string     `json:"-"`
	TokenPrefix   string     `json:"token_prefix"`
	Status        string     `json:"status"` // online | offline
	TransportMode string     `json:"transport_mode"`
	ClientVersion string     `json:"client_version"`
	ClientHost    string     `json:"client_host"`
	RemoteIP           string     `json:"remote_ip"`
	LastSeenAt         *time.Time `json:"last_seen_at,omitempty"`
	RuleCount          int        `json:"rule_count"`
	RTTMs              int64      `json:"rtt_ms"`
	ActiveStreams      int64      `json:"active_streams"`
	BytesIn24h         int64      `json:"bytes_in_24h"`
	BytesOut24h        int64      `json:"bytes_out_24h"`
	LatestAgentVersion string     `json:"latest_agent_version,omitempty"`
	UpdateAvailable    bool       `json:"update_available"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type AccessPolicy struct {
	Mode         protocol.AccessMode `json:"mode"`
	BasicUser    string              `json:"basic_user,omitempty"`
	BasicPass    string              `json:"basic_pass,omitempty"`
	APIKey       string              `json:"api_key,omitempty"`
	IPAllowlist  []string            `json:"ip_allowlist,omitempty"`
	RateLimitRPS float64             `json:"rate_limit_rps,omitempty"`
}

type Rule struct {
	ID              string                `json:"id"`
	TunnelID        string                `json:"tunnel_id"`
	TunnelName      string                `json:"tunnel_name,omitempty"`
	Priority        int                   `json:"priority"`
	Hostname        string                `json:"hostname"`
	PathPrefix      string                `json:"path_prefix"`
	ServiceURL      string                `json:"service_url"`
	Protocol        protocol.RuleProtocol `json:"protocol"`
	PublicPort      int                   `json:"public_port"`
	ListenError     string                `json:"listen_error,omitempty"`
	HostOverride    string                `json:"host_override"`
	OriginTLSVerify bool                  `json:"origin_tls_verify"`
	Enabled         bool                  `json:"enabled"`
	Access          AccessPolicy          `json:"access"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

func (r Rule) ToProtocol() protocol.IngressRule {
	return protocol.IngressRule{
		ID:              r.ID,
		TunnelID:        r.TunnelID,
		Priority:        r.Priority,
		Hostname:        r.Hostname,
		PathPrefix:      r.PathPrefix,
		ServiceURL:      r.ServiceURL,
		Protocol:        r.Protocol,
		HostOverride:    r.HostOverride,
		OriginTLSVerify: r.OriginTLSVerify,
		Enabled:         r.Enabled,
	}
}

type TrafficPoint struct {
	Minute       string `json:"minute"`
	Requests     int64  `json:"requests"`
	BytesIn      int64  `json:"bytes_in"`
	BytesOut     int64  `json:"bytes_out"`
	Errors4xx    int64  `json:"errors_4xx"`
	Errors5xx    int64  `json:"errors_5xx"`
	AvgLatencyMs int64  `json:"avg_latency_ms"`
}

type DashboardStats struct {
	TotalTunnels  int   `json:"total_tunnels"`
	OnlineTunnels int   `json:"online_tunnels"`
	TotalRules    int   `json:"total_rules"`
	EnabledRules  int   `json:"enabled_rules"`
	Requests24h   int64 `json:"requests_24h"`
	BytesIn24h    int64 `json:"bytes_in_24h"`
	BytesOut24h   int64 `json:"bytes_out_24h"`
	Errors4xx24h  int64 `json:"errors_4xx_24h"`
	Errors5xx24h  int64 `json:"errors_5xx_24h"`
}

type RequestLog struct {
	ID         string    `json:"id"`
	Timestamp  time.Time `json:"timestamp"`
	TunnelID   string    `json:"tunnel_id"`
	TunnelName string    `json:"tunnel_name"`
	RuleID     string    `json:"rule_id"`
	Protocol   string    `json:"protocol"`
	Method     string    `json:"method"`
	Hostname   string    `json:"hostname"`
	Path       string    `json:"path"`
	Status     int       `json:"status"`
	LatencyMs  int64     `json:"latency_ms"`
	BytesIn    int64     `json:"bytes_in"`
	BytesOut   int64     `json:"bytes_out"`
	ClientIP   string    `json:"client_ip"`
	UserAgent  string    `json:"user_agent,omitempty"`
	Error      string    `json:"error,omitempty"`
}

type Settings struct {
	BaseDomain         string `json:"base_domain"`
	PanelHost          string `json:"panel_host"`
	PublicEdgeURL      string `json:"public_edge_url"`
	PublicTunnelAddr   string `json:"public_tunnel_addr"`
	ACMEEmail          string `json:"acme_email"`
	TLSMode            string `json:"tls_mode"` // http | self-signed | auto | manual
	DefaultNotFoundMsg string `json:"default_not_found_msg"`
}

type AuditLog struct {
	ID           string    `json:"id"`
	CreatedAt    time.Time `json:"created_at"`
	Actor        string    `json:"actor"`
	Action       string    `json:"action"`
	ResourceType string    `json:"resource_type"`
	ResourceID   string    `json:"resource_id"`
	Detail       string    `json:"detail"`
	ClientIP     string    `json:"client_ip"`
	Status       string    `json:"status"` // success | failed | blocked
}

type SchemaMigrationInfo struct {
	Version   int       `json:"version"`
	Name      string    `json:"name"`
	Checksum  string    `json:"checksum"`
	AppliedAt time.Time `json:"applied_at"`
}

type DBStats struct {
	Path                string                `json:"path"`
	FileSizeBytes       int64                 `json:"file_size_bytes"`
	WALSizeBytes        int64                 `json:"wal_size_bytes"`
	SHMSizeBytes        int64                 `json:"shm_size_bytes"`
	JournalMode         string                `json:"journal_mode"`
	PageSize            int64                 `json:"page_size"`
	PageCount           int64                 `json:"page_count"`
	FreelistCount       int64                 `json:"freelist_count"`
	SchemaVersion       int                   `json:"schema_version"`
	LatestSchemaVersion int                   `json:"latest_schema_version"`
	Migrations          []SchemaMigrationInfo `json:"migrations"`
	Tables              map[string]int64      `json:"tables"`
}

type VacuumResult struct {
	BeforeBytes    int64 `json:"before_bytes"`
	AfterBytes     int64 `json:"after_bytes"`
	ReclaimedBytes int64 `json:"reclaimed_bytes"`
}

type CleanupResult struct {
	DeletedMetrics   int64 `json:"deleted_metrics"`
	DeletedAuditLogs int64 `json:"deleted_audit_logs"`
}

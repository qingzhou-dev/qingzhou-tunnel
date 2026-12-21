package protocol

import "time"

const (
	// ProtocolVersion identifies the wire protocol spoken between agent and server.
	ProtocolVersion = 1
	// ALPN is negotiated during both QUIC and TLS+yamux handshakes.
	ALPN = "qingzhou-tunnel/1"
	// MaxFrameSize guards against oversized or corrupted length prefixes.
	MaxFrameSize = 4 * 1024 * 1024
	// TCPEndpointPath is the WebSocket endpoint used by `qingzhou-agent access tcp`.
	TCPEndpointPath = "/_qingzhou/tcp"
)

// TransportMode identifies the underlying multiplexed transport.
type TransportMode string

const (
	TransportAuto     TransportMode = "auto"
	TransportQUIC     TransportMode = "quic"
	TransportTLSYamux TransportMode = "tls-yamux"
)

// RuleProtocol defines the proxied application protocol.
type RuleProtocol string

const (
	RuleProtocolHTTP  RuleProtocol = "http"
	RuleProtocolHTTPS RuleProtocol = "https"
	RuleProtocolTCP   RuleProtocol = "tcp"
	RuleProtocolSSH   RuleProtocol = "ssh"
)

// AccessMode defines the edge access control policy for a route.
type AccessMode string

const (
	AccessNone        AccessMode = "none"
	AccessBasicAuth   AccessMode = "basic_auth"
	AccessAPIKey      AccessMode = "api_key"
	AccessIPAllowlist AccessMode = "ip_allowlist"
)

// StreamKind selects how a newly opened multiplexed stream should be handled.
type StreamKind string

const (
	StreamKindControl StreamKind = "control"
	StreamKindHTTP    StreamKind = "http"
	StreamKindTCP     StreamKind = "tcp"
)

// IngressRule is pushed to agents on auth and whenever rules change.
type IngressRule struct {
	ID              string       `json:"id"`
	TunnelID        string       `json:"tunnel_id"`
	Priority        int          `json:"priority"`
	Hostname        string       `json:"hostname"`
	PathPrefix      string       `json:"path_prefix"`
	ServiceURL      string       `json:"service_url"`
	Protocol        RuleProtocol `json:"protocol"`
	HostOverride    string       `json:"host_override,omitempty"`
	OriginTLSVerify bool         `json:"origin_tls_verify"`
	Enabled         bool         `json:"enabled"`
}

// StreamHeader precedes the payload of every multiplexed stream.
type StreamHeader struct {
	Kind            StreamKind `json:"kind"`
	TraceID         string     `json:"trace_id,omitempty"`
	RuleID          string     `json:"rule_id,omitempty"`
	Hostname        string     `json:"hostname,omitempty"`
	Target          string     `json:"target,omitempty"`
	HostOverride    string     `json:"host_override,omitempty"`
	OriginTLSVerify bool       `json:"origin_tls_verify,omitempty"`
	ClientIP        string     `json:"client_ip,omitempty"`
}

// StreamAck is sent by the agent after attempting to dial the local origin target.
type StreamAck struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// ControlMessageType enumerates control-plane messages exchanged on the control stream.
type ControlMessageType string

const (
	MsgAuthReq    ControlMessageType = "auth_req"
	MsgAuthResp   ControlMessageType = "auth_resp"
	MsgConfigSync ControlMessageType = "config_sync"
	MsgConfigAck  ControlMessageType = "config_ack"
	MsgPing       ControlMessageType = "ping"
	MsgPong       ControlMessageType = "pong"
	MsgKick       ControlMessageType = "kick"
)

// AuthRequest authenticates an agent session.
type AuthRequest struct {
	ProtocolVersion int           `json:"protocol_version"`
	Token           string        `json:"token"`
	Version         string        `json:"version"`
	Hostname        string        `json:"hostname"`
	OS              string        `json:"os"`
	Arch            string        `json:"arch"`
	TransportMode   TransportMode `json:"transport_mode"`
}

// AuthResponse replies to AuthRequest with initial routing configuration.
type AuthResponse struct {
	OK            bool          `json:"ok"`
	Error         string        `json:"error,omitempty"`
	TunnelID      string        `json:"tunnel_id,omitempty"`
	TunnelName    string        `json:"tunnel_name,omitempty"`
	ConfigVersion int64         `json:"config_version,omitempty"`
	Rules         []IngressRule `json:"rules,omitempty"`
}

// ConfigSync pushes the complete ingress rule set for a tunnel.
type ConfigSync struct {
	Version int64         `json:"version"`
	Rules   []IngressRule `json:"rules"`
}

// ConfigAck confirms receipt and validation of a ConfigSync message.
type ConfigAck struct {
	Version int64  `json:"version"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
}

// Ping carries heartbeat timing and agent health metrics.
type Ping struct {
	TimestampMs   int64 `json:"timestamp_ms"`
	ActiveStreams int64 `json:"active_streams"`
}

// Pong echoes the server ping timestamp for RTT calculation.
type Pong struct {
	TimestampMs int64 `json:"timestamp_ms"`
}

// Kick notifies an agent that the server is closing the session intentionally.
type Kick struct {
	Reason string `json:"reason"`
}

// Envelope wraps control-plane messages into a single frame.
type Envelope struct {
	Type       ControlMessageType `json:"type"`
	AuthReq    *AuthRequest       `json:"auth_req,omitempty"`
	AuthResp   *AuthResponse      `json:"auth_resp,omitempty"`
	ConfigSync *ConfigSync        `json:"config_sync,omitempty"`
	ConfigAck  *ConfigAck         `json:"config_ack,omitempty"`
	Ping       *Ping              `json:"ping,omitempty"`
	Pong       *Pong              `json:"pong,omitempty"`
	Kick       *Kick              `json:"kick,omitempty"`
	SentAt     time.Time          `json:"sent_at,omitzero"`
}

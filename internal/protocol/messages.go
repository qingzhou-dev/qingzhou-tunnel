package protocol

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

const (
	// ProtocolVersion identifies the wire protocol spoken between agent and server.
	ProtocolVersion = 1
	// ALPN is negotiated during both QUIC and TLS+yamux handshakes.
	ALPN = "qingzhou-tunnel/1"
	// MaxFrameSize guards against oversized or corrupted length prefixes.
	MaxFrameSize = 4 * 1024 * 1024
	// TCPEndpointPath is the WebSocket endpoint used by `qingzhou-agent access tcp`.
	TCPEndpointPath = "/_qingzhou/tcp"
	// AgentDownloadPrefix is the HTTP path prefix for downloading qingzhou-agent binaries.
	AgentDownloadPrefix = "/_qingzhou/agent/"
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
	MsgAuthChallenge ControlMessageType = "auth_challenge"
	MsgAuthReq       ControlMessageType = "auth_req"
	MsgAuthResp      ControlMessageType = "auth_resp"
	MsgConfigSync    ControlMessageType = "config_sync"
	MsgConfigAck     ControlMessageType = "config_ack"
	MsgPing          ControlMessageType = "ping"
	MsgPong          ControlMessageType = "pong"
	MsgKick          ControlMessageType = "kick"
	MsgAgentLog      ControlMessageType = "agent_log"
)

// AuthChallenge is sent by the server on a fresh control stream to prevent AuthRequest replay.
type AuthChallenge struct {
	Challenge   string `json:"challenge"`
	TimestampMs int64  `json:"timestamp_ms"`
}

// AuthRequest authenticates an agent session using challenge-response proof.
type AuthRequest struct {
	ProtocolVersion int           `json:"protocol_version"`
	Token           string        `json:"token"`
	Challenge       string        `json:"challenge"`
	Nonce           string        `json:"nonce"`
	TimestampMs     int64         `json:"timestamp_ms"`
	Proof           string        `json:"proof"`
	Version         string        `json:"version"`
	Hostname        string        `json:"hostname"`
	OS              string        `json:"os"`
	Arch            string        `json:"arch"`
	TransportMode   TransportMode `json:"transport_mode"`
}

// ComputeAuthProof computes HMAC-SHA256(SHA256(token), challenge|nonce|timestamp_ms).
func ComputeAuthProof(token, challenge, nonce string, timestampMs int64) string {
	key := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return computeAuthProofWithKey(key[:], challenge, nonce, timestampMs)
}

// VerifyAuthProof verifies an AuthRequest proof against the hex-encoded SHA-256 token hash.
func VerifyAuthProof(tokenHashHex, challenge, nonce string, timestampMs int64, proofHex string) bool {
	key, err := hex.DecodeString(strings.TrimSpace(tokenHashHex))
	if err != nil || len(key) == 0 {
		return false
	}
	got, err := hex.DecodeString(strings.TrimSpace(proofHex))
	if err != nil {
		return false
	}
	expectedHex := computeAuthProofWithKey(key, challenge, nonce, timestampMs)
	expected, _ := hex.DecodeString(expectedHex)
	return hmac.Equal(got, expected)
}

func computeAuthProofWithKey(key []byte, challenge, nonce string, timestampMs int64) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(challenge))
	_, _ = mac.Write([]byte("\n"))
	_, _ = mac.Write([]byte(nonce))
	_, _ = mac.Write([]byte("\n"))
	_, _ = mac.Write([]byte(strconv.FormatInt(timestampMs, 10)))
	return hex.EncodeToString(mac.Sum(nil))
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

// AgentLog carries warning/error diagnostics reported by an agent over the control stream.
type AgentLog struct {
	Level       string `json:"level"` // info | warn | error
	Message     string `json:"message"`
	Target      string `json:"target,omitempty"`
	TraceID     string `json:"trace_id,omitempty"`
	TimestampMs int64  `json:"timestamp_ms,omitempty"`
}

// Envelope wraps control-plane messages into a single frame.
type Envelope struct {
	Type          ControlMessageType `json:"type"`
	AuthChallenge *AuthChallenge     `json:"auth_challenge,omitempty"`
	AuthReq       *AuthRequest       `json:"auth_req,omitempty"`
	AuthResp      *AuthResponse      `json:"auth_resp,omitempty"`
	ConfigSync    *ConfigSync        `json:"config_sync,omitempty"`
	ConfigAck     *ConfigAck         `json:"config_ack,omitempty"`
	Ping          *Ping              `json:"ping,omitempty"`
	Pong          *Pong              `json:"pong,omitempty"`
	Kick          *Kick              `json:"kick,omitempty"`
	AgentLog      *AgentLog          `json:"agent_log,omitempty"`
	SentAt        time.Time          `json:"sent_at,omitzero"`
}

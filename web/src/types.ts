export interface User {
  id: string
  username: string
  role: string
}

export interface Tunnel {
  id: string
  name: string
  description: string
  token_prefix: string
  status: 'online' | 'offline'
  transport_mode: string
  client_version: string
  client_host: string
  remote_ip: string
  last_seen_at?: string
  rule_count: number
  rtt_ms: number
  active_streams: number
  bytes_in_24h?: number
  bytes_out_24h?: number
  latest_agent_version?: string
  update_available?: boolean
  created_at: string
  updated_at: string
}

export interface AgentCommands {
  cli: string
  service: string
  systemd: string
  download_linux_amd64: string
  download_linux_arm64: string
  download_darwin_arm64: string
  download_darwin_amd64: string
  download_windows: string
}

export interface AgentPlatformStatus {
  id: string
  label: string
  goos: string
  goarch: string
  filename: string
  available: boolean
  size_bytes: number
  sha256?: string
  download_path: string
}

export interface AuditLog {
  id: string
  created_at: string
  actor: string
  action: string
  resource_type: string
  resource_id: string
  detail: string
  client_ip: string
  status: 'success' | 'failed' | 'blocked'
}

export interface SchemaMigrationInfo {
  version: number
  name: string
  checksum: string
  applied_at: string
}

export interface DBStats {
  path: string
  file_size_bytes: number
  wal_size_bytes: number
  shm_size_bytes: number
  journal_mode: string
  page_size: number
  page_count: number
  freelist_count: number
  schema_version: number
  latest_schema_version: number
  migrations: SchemaMigrationInfo[]
  tables: Record<string, number>
}

export interface MigrateResult {
  applied_count: number
  schema_version: number
  latest_version: number
}

export interface VacuumResult {
  before_bytes: number
  after_bytes: number
  reclaimed_bytes: number
}

export interface CleanupResult {
  deleted_metrics: number
  deleted_audit_logs: number
}

export interface AccessPolicy {
  mode: 'none' | 'basic_auth' | 'api_key' | 'ip_allowlist'
  basic_user?: string
  basic_pass?: string
  api_key?: string
  ip_allowlist?: string[]
  rate_limit_rps?: number
}

export interface Rule {
  id: string
  tunnel_id: string
  tunnel_name?: string
  priority: number
  hostname: string
  path_prefix: string
  service_url: string
  protocol: 'http' | 'https' | 'tcp' | 'ssh'
  public_port?: number
  listen_error?: string
  host_override: string
  origin_tls_verify: boolean
  enabled: boolean
  access: AccessPolicy
  created_at: string
  updated_at: string
}

export interface DashboardStats {
  total_tunnels: number
  online_tunnels: number
  total_rules: number
  enabled_rules: number
  requests_24h: number
  bytes_in_24h: number
  bytes_out_24h: number
  errors_4xx_24h: number
  errors_5xx_24h: number
}

export interface TrafficPoint {
  minute: string
  requests: number
  bytes_in: number
  bytes_out: number
  errors_4xx: number
  errors_5xx: number
  avg_latency_ms: number
}

export interface RequestLog {
  id: string
  timestamp: string
  tunnel_id: string
  tunnel_name: string
  rule_id: string
  protocol: string
  method: string
  hostname: string
  path: string
  status: number
  latency_ms: number
  bytes_in: number
  bytes_out: number
  client_ip: string
  user_agent?: string
  error?: string
}

export interface Settings {
  base_domain: string
  panel_host: string
  public_edge_url: string
  public_tunnel_addr: string
  acme_email: string
  tls_mode: string
  default_not_found_msg: string
}

import type {
  AgentCommands,
  AgentPlatformStatus,
  AuditLog,
  CleanupResult,
  DashboardStats,
  DBStats,
  MigrateResult,
  RequestLog,
  Rule,
  Settings,
  TrafficPoint,
  Tunnel,
  User,
  VacuumResult,
} from '@/types'

export class ApiError extends Error {
  status: number
  retryAfter?: number

  constructor(message: string, status: number, retryAfter?: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.retryAfter = retryAfter
  }
}

let csrfTokenCache = ''
let unauthorizedHandler: (() => void) | null = null
let lastSessionCheckAt = 0

export function setUnauthorizedHandler(fn: () => void) {
  unauthorizedHandler = fn
}

function handleUnauthorized(path: string, force = false) {
  if (!force && (path.startsWith('/api/v1/auth/login') || path.startsWith('/api/v1/auth/me'))) {
    return
  }
  csrfTokenCache = ''
  unauthorizedHandler?.()
}

function randomNonce(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  const bytes = new Uint8Array(16)
  crypto.getRandomValues(bytes)
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
}

function getCsrfToken(): string {
  if (typeof document !== 'undefined') {
    const match = document.cookie.match(/(?:^|;\s*)qz_csrf=([^;]+)/)
    if (match) {
      return decodeURIComponent(match[1])
    }
  }
  return csrfTokenCache
}

function localizeErrorMessage(raw: string | undefined, status: number): string {
  if (!raw) return `请求失败 (${status})`
  const map: Record<string, string> = {
    'invalid username or password': '用户名或密码错误',
    'invalid request body': '请求参数格式无效',
    unauthorized: '登录状态已失效，请重新登录',
    'invalid or missing CSRF token': '安全令牌无效，请刷新页面后重试',
    'missing or invalid request replay headers': '请求安全校验头缺失或无效',
    'request timestamp expired or invalid': '请求时间戳已过期，请检查系统时间并重试',
    'replayed request nonce rejected': '检测到重复提交的请求，已被拦截',
    'current password is incorrect': '当前密码不正确',
    'new password must be at least 6 characters': '新密码长度不能少于 6 位',
    'username must be at least 3 characters': '用户名长度不能少于 3 个字符',
    'password must be at least 8 characters': '密码长度不能少于 8 个字符',
    'system is already initialized': '系统已完成初始化，请直接登录',
    'public_port must be between 1 and 65535': '公网直连端口必须在 1 到 65535 之间',
    'tunnel name is required': '请输入隧道名称',
    'invalid rule payload': '路由配置格式无效',
    'hostname and service_url are required': '公网域名与内网目标地址不能为空',
    'select at least one cleanup target': '请至少选择一项需要清理的历史数据',
    'externally configured TLS certificate cannot be rotated from dashboard': '当前使用的是外部指定证书，请手动替换证书文件后重启服务',
  }
  return map[raw] ?? raw
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const method = (init?.method ?? 'GET').toUpperCase()
  const isMutating = method === 'POST' || method === 'PUT' || method === 'PATCH' || method === 'DELETE'
  const securityHeaders: Record<string, string> = {}
  if (isMutating) {
    securityHeaders['X-Request-Timestamp'] = String(Date.now())
    securityHeaders['X-Request-Nonce'] = randomNonce()
    const csrf = getCsrfToken()
    if (csrf) {
      securityHeaders['X-CSRF-Token'] = csrf
    }
  }

  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...securityHeaders,
      ...(init?.headers ?? {}),
    },
    ...init,
  })
  const text = await res.text()
  const data = text ? JSON.parse(text) : {}
  if (typeof data.csrf_token === 'string' && data.csrf_token) {
    csrfTokenCache = data.csrf_token
  }
  if (!res.ok) {
    if (res.status === 401) {
      handleUnauthorized(path)
    }
    const retryAfter = typeof data.retry_after === 'number' ? data.retry_after : undefined
    throw new ApiError(localizeErrorMessage(data.error, res.status), res.status, retryAfter)
  }
  return data as T
}

export const api = {
  setupStatus: () =>
    request<{ initialized: boolean; defaults: Settings }>('/api/v1/setup/status'),
  completeSetup: (payload: {
    username: string
    password: string
    public_tunnel_addr: string
    public_edge_url: string
    base_domain?: string
    panel_host?: string
    acme_email?: string
    tls_mode?: string
  }) =>
    request<{ user: User; settings: Settings }>('/api/v1/setup/complete', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  me: () => request<{ user: User }>('/api/v1/auth/me'),
  verifySession: async (minIntervalMs = 0) => {
    const now = Date.now()
    if (minIntervalMs > 0 && now - lastSessionCheckAt < minIntervalMs) {
      return
    }
    lastSessionCheckAt = now
    try {
      const res = await fetch('/api/v1/auth/me', { credentials: 'include' })
      if (res.status === 401) {
        handleUnauthorized('/api/v1/auth/me', true)
      }
    } catch {
      // Ignore transient network errors.
    }
  },
  login: (username: string, password: string) =>
    request<{ user: User }>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  logout: async () => {
    try {
      return await request<{ ok: boolean }>('/api/v1/auth/logout', { method: 'POST' })
    } finally {
      csrfTokenCache = ''
    }
  },
  changePassword: (old_password: string, new_password: string) =>
    request<{ ok: boolean }>('/api/v1/auth/password', {
      method: 'POST',
      body: JSON.stringify({ old_password, new_password }),
    }),

  dashboardStats: (minutes = 60) =>
    request<DashboardStats>(`/api/v1/dashboard/stats?minutes=${minutes}`),
  dashboardTimeseries: (minutes = 60, tunnelId = '') => {
    const q = new URLSearchParams({ minutes: String(minutes) })
    if (tunnelId) q.set('tunnel_id', tunnelId)
    return request<{ points: TrafficPoint[] }>(`/api/v1/dashboard/timeseries?${q.toString()}`)
  },

  listTunnels: (minutes = 1440) =>
    request<{ tunnels: Tunnel[] }>(`/api/v1/tunnels?minutes=${minutes}`),
  getTunnel: (id: string) => request<{ tunnel: Tunnel }>(`/api/v1/tunnels/${id}`),
  createTunnel: (name: string, description: string) =>
    request<{ tunnel: Tunnel; token: string; commands: AgentCommands }>('/api/v1/tunnels', {
      method: 'POST',
      body: JSON.stringify({ name, description }),
    }),
  updateTunnel: (id: string, name: string, description: string) =>
    request<{ tunnel: Tunnel }>(`/api/v1/tunnels/${id}`, {
      method: 'PATCH',
      body: JSON.stringify({ name, description }),
    }),
  deleteTunnel: (id: string) =>
    request<{ ok: boolean }>(`/api/v1/tunnels/${id}`, { method: 'DELETE' }),
  getTunnelToken: (id: string) =>
    request<{ tunnel: Tunnel; token: string; token_available: boolean; commands?: AgentCommands }>(
      `/api/v1/tunnels/${id}/token`,
    ),
  rotateToken: (id: string) =>
    request<{ tunnel: Tunnel; token: string; commands: AgentCommands }>(
      `/api/v1/tunnels/${id}/rotate-token`,
      { method: 'POST' },
    ),
  kickTunnel: (id: string) =>
    request<{ kicked: boolean }>(`/api/v1/tunnels/${id}/kick`, { method: 'POST' }),

  listRules: (tunnelId = '') =>
    request<{ rules: Rule[] }>(`/api/v1/rules${tunnelId ? `?tunnel_id=${tunnelId}` : ''}`),
  createRule: (rule: Partial<Rule>) =>
    request<{ rule: Rule }>('/api/v1/rules', {
      method: 'POST',
      body: JSON.stringify(rule),
    }),
  updateRule: (id: string, rule: Partial<Rule>) =>
    request<{ rule: Rule }>(`/api/v1/rules/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(rule),
    }),
  deleteRule: (id: string) =>
    request<{ ok: boolean }>(`/api/v1/rules/${id}`, { method: 'DELETE' }),

  getSettings: () =>
    request<{ settings: Settings; server_fingerprint: string; cert_managed: boolean }>('/api/v1/settings'),
  saveSettings: (settings: Settings) =>
    request<{ settings: Settings }>('/api/v1/settings', {
      method: 'PATCH',
      body: JSON.stringify(settings),
    }),
  rotateTunnelCert: () =>
    request<{ server_fingerprint: string }>('/api/v1/system/tunnel-cert/rotate', {
      method: 'POST',
    }),

  inspectorLogs: (limit = 150, tunnelId = '', hostname = '') => {
    const q = new URLSearchParams({ limit: String(limit) })
    if (tunnelId) q.set('tunnel_id', tunnelId)
    if (hostname) q.set('hostname', hostname)
    return request<{ logs: RequestLog[] }>(`/api/v1/inspector/logs?${q.toString()}`)
  },

  auditLogs: (limit = 30, offset = 0, prefix = '', qText = '') => {
    const q = new URLSearchParams({ limit: String(limit), offset: String(offset) })
    if (prefix) q.set('prefix', prefix)
    if (qText) q.set('q', qText)
    return request<{ logs: AuditLog[]; total: number }>(`/api/v1/audit-logs?${q.toString()}`)
  },

  agentDownloads: () =>
    request<{
      edge_url: string
      admin_url?: string
      version: string
      commit: string
      build_time?: string
      platforms: AgentPlatformStatus[]
    }>('/api/v1/system/agent-downloads'),

  dbStats: () => request<DBStats>('/api/v1/system/db'),
  dbMigrate: () => request<MigrateResult>('/api/v1/system/db/migrate', { method: 'POST' }),
  dbVacuum: () => request<VacuumResult>('/api/v1/system/db/vacuum', { method: 'POST' }),
  dbCleanup: (retention_days: number, clean_metrics: boolean, clean_audit: boolean) =>
    request<CleanupResult>('/api/v1/system/db/cleanup', {
      method: 'POST',
      body: JSON.stringify({ retention_days, clean_metrics, clean_audit }),
    }),
  dbBackup: async (): Promise<{ blob: Blob; filename: string }> => {
    const headers: Record<string, string> = {
      'X-Request-Timestamp': String(Date.now()),
      'X-Request-Nonce': randomNonce(),
    }
    const csrf = getCsrfToken()
    if (csrf) {
      headers['X-CSRF-Token'] = csrf
    }
    const res = await fetch('/api/v1/system/db/backup', {
      method: 'POST',
      credentials: 'include',
      headers,
    })
    if (!res.ok) {
      if (res.status === 401) {
        handleUnauthorized('/api/v1/system/db/backup')
      }
      const text = await res.text()
      let msg = `备份下载失败 (${res.status})`
      try {
        const data = JSON.parse(text)
        if (data?.error) msg = data.error
      } catch {
        // ignore parse error
      }
      throw new ApiError(localizeErrorMessage(msg, res.status), res.status)
    }
    const disp = res.headers.get('Content-Disposition') || ''
    const match = disp.match(/filename="([^"]+)"/)
    const filename = match ? match[1] : 'qingzhou-backup.db'
    return { blob: await res.blob(), filename }
  },
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let v = bytes
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)} ${units[i]}`
}

export function formatRelative(iso?: string): string {
  if (!iso) return '从未连接'
  const diff = Math.floor((Date.now() - new Date(iso).getTime()) / 1000)
  if (diff < 10) return '刚刚'
  if (diff < 60) return `${diff} 秒前`
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`
  return `${Math.floor(diff / 86400)} 天前`
}

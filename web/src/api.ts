import type {
  AgentCommands,
  DashboardStats,
  RequestLog,
  Rule,
  Settings,
  TrafficPoint,
  Tunnel,
  User,
} from '@/types'

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  })
  const text = await res.text()
  const data = text ? JSON.parse(text) : {}
  if (!res.ok) {
    throw new Error(data.error || `请求失败 (${res.status})`)
  }
  return data as T
}

export const api = {
  me: () => request<{ user: User }>('/api/v1/auth/me'),
  login: (username: string, password: string) =>
    request<{ user: User }>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  logout: () => request<{ ok: boolean }>('/api/v1/auth/logout', { method: 'POST' }),
  changePassword: (old_password: string, new_password: string) =>
    request<{ ok: boolean }>('/api/v1/auth/password', {
      method: 'POST',
      body: JSON.stringify({ old_password, new_password }),
    }),

  dashboardStats: () => request<DashboardStats>('/api/v1/dashboard/stats'),
  dashboardTimeseries: (minutes = 60) =>
    request<{ points: TrafficPoint[] }>(`/api/v1/dashboard/timeseries?minutes=${minutes}`),

  listTunnels: () => request<{ tunnels: Tunnel[] }>('/api/v1/tunnels'),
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
    request<{ settings: Settings; server_fingerprint: string }>('/api/v1/settings'),
  saveSettings: (settings: Settings) =>
    request<{ settings: Settings }>('/api/v1/settings', {
      method: 'PATCH',
      body: JSON.stringify(settings),
    }),

  inspectorLogs: (limit = 150, tunnelId = '', hostname = '') => {
    const q = new URLSearchParams({ limit: String(limit) })
    if (tunnelId) q.set('tunnel_id', tunnelId)
    if (hostname) q.set('hostname', hostname)
    return request<{ logs: RequestLog[] }>(`/api/v1/inspector/logs?${q.toString()}`)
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

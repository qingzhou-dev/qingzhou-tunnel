<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Activity,
  ArrowLeft,
  ArrowRight,
  Check,
  ChevronRight,
  Copy,
  Download,
  ExternalLink,
  Eye,
  EyeOff,
  Globe,
  Info,
  Pause,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Server,
  Terminal,
  Trash2,
  Unplug,
  X,
} from 'lucide-vue-next'
import { api, formatBytes, formatRelative } from '@/api'
import type { AgentCommands, RequestLog, Rule, TrafficPoint, Tunnel } from '@/types'
import TunnelRouteFlow from '@/components/TunnelRouteFlow.vue'
import BandwidthChart from '@/components/BandwidthChart.vue'
import CommandModal from '@/components/CommandModal.vue'
import ConfirmModal from '@/components/ConfirmModal.vue'

const route = useRoute()
const router = useRouter()

const tunnelId = computed(() => String(route.params.id || ''))
const tab = ref<'overview' | 'routes' | 'logs'>('overview')

const tunnel = ref<Tunnel | null>(null)
const rules = ref<Rule[]>([])
const trafficPoints = ref<TrafficPoint[]>([])
const trafficMinutes = ref(60)
const trafficShortLabel = computed(() => {
  switch (trafficMinutes.value) {
    case 30:
      return '30m'
    case 60:
      return '1h'
    case 360:
      return '6h'
    default:
      return '24h'
  }
})
const windowBytesOut = computed(() => trafficPoints.value.reduce((acc, p) => acc + (p.bytes_out || 0), 0))
const windowBytesIn = computed(() => trafficPoints.value.reduce((acc, p) => acc + (p.bytes_in || 0), 0))
const edgeURL = ref('http://127.0.0.1:8000')
const tunnelHostOnly = ref('127.0.0.1')
const adminOrigin = computed(() => (typeof window !== 'undefined' ? window.location.origin : edgeURL.value))
const loading = ref(true)
const loadErr = ref('')

// Inline edit name & token in right rail
const editingName = ref(false)
const nameDraft = ref('')
const copiedKey = ref('')
const tokenValue = ref('')
const tokenAvailable = ref(true)
const tokenVisible = ref(false)
const tokenLoading = ref(false)
const tokenErr = ref('')

// Live logs scoped to this tunnel
const logs = ref<RequestLog[]>([])
const logsPaused = ref(false)
const logsConnected = ref(false)
let logSource: EventSource | null = null
let pollTimer: number | undefined

// Modals
const modalState = ref<{ title: string; token: string; commands: AgentCommands; notice?: string } | null>(null)
const confirmState = ref<{
  title: string
  message: string
  confirmLabel: string
  danger: boolean
  action: () => Promise<void>
} | null>(null)

const ruleDialogOpen = ref(false)
const editingRuleId = ref('')
const ruleFormErr = ref('')
const tcpModal = ref<{ hostname: string; protocol: string; publicPort: number; directAddr: string; cmd: string; sshCmd: string } | null>(null)

const emptyRuleForm = () => ({
  hostname: '',
  path_prefix: '',
  protocol: 'http' as 'http' | 'https' | 'tcp' | 'ssh',
  public_port: 0,
  service_url: 'http://127.0.0.1:3000',
  host_override: '',
  origin_tls_verify: true,
  enabled: true,
  priority: 100,
  access_mode: 'none' as 'none' | 'basic_auth' | 'api_key' | 'ip_allowlist',
  basic_user: '',
  basic_pass: '',
  api_key: '',
  ip_allowlist_text: '',
  rate_limit_rps: 0,
})
const ruleForm = ref(emptyRuleForm())

async function loadAll() {
  if (!tunnelId.value) return
  try {
    const [tRes, rRes, sRes, tsRes] = await Promise.all([
      api.getTunnel(tunnelId.value),
      api.listRules(tunnelId.value),
      api.getSettings(),
      api.dashboardTimeseries(trafficMinutes.value, tunnelId.value),
    ])
    tunnel.value = tRes.tunnel
    rules.value = rRes.rules
    trafficPoints.value = tsRes.points
    if (sRes.settings.public_edge_url) edgeURL.value = sRes.settings.public_edge_url
    if (sRes.settings.public_tunnel_addr) {
      tunnelHostOnly.value = sRes.settings.public_tunnel_addr.split(':')[0] || '127.0.0.1'
    }
    loadErr.value = ''
  } catch (e) {
    loadErr.value = e instanceof Error ? e.message : '加载隧道失败'
  } finally {
    loading.value = false
  }
}

async function copy(key: string, text: string) {
  await navigator.clipboard.writeText(text)
  copiedKey.value = key
  setTimeout(() => {
    if (copiedKey.value === key) copiedKey.value = ''
  }, 1500)
}

function startEditName() {
  if (!tunnel.value) return
  nameDraft.value = tunnel.value.name
  editingName.value = true
}

async function saveName() {
  if (!tunnel.value || !nameDraft.value.trim()) {
    editingName.value = false
    return
  }
  const res = await api.updateTunnel(tunnel.value.id, nameDraft.value.trim(), tunnel.value.description)
  tunnel.value = res.tunnel
  editingName.value = false
}

async function fetchToken(openModal = false) {
  if (!tunnel.value) return null
  tokenLoading.value = true
  tokenErr.value = ''
  try {
    const res = await api.getTunnelToken(tunnel.value.id)
    tokenAvailable.value = res.token_available
    tokenValue.value = res.token || ''
    if (!res.token_available) {
      tokenErr.value = '此隧道为旧版本创建，未保存明文令牌；点击下方「轮换令牌」一次后即可随时查看与复制。'
      return null
    }
    if (openModal && res.commands) {
      modalState.value = {
        title: `连接客户端：${tunnel.value.name}`,
        token: res.token,
        commands: res.commands,
        notice: '以下使用当前已有令牌生成部署命令，不会影响现有在线连接。',
      }
    }
    return res
  } catch (e) {
    tokenErr.value = e instanceof Error ? e.message : '获取令牌失败'
    return null
  } finally {
    tokenLoading.value = false
  }
}

async function toggleTokenVisible() {
  if (tokenVisible.value) {
    tokenVisible.value = false
    return
  }
  if (!tokenValue.value) {
    const res = await fetchToken(false)
    if (!res?.token_available) return
  }
  tokenVisible.value = true
}

async function copyToken() {
  let tok = tokenValue.value
  if (!tok) {
    const res = await fetchToken(false)
    if (!res?.token_available) return
    tok = res.token
  }
  await copy('token-copy', tok)
}

function askRotate() {
  if (!tunnel.value) return
  const t = tunnel.value
  confirmState.value = {
    title: '轮换隧道令牌',
    message: `确定轮换「${t.name}」的令牌吗？旧令牌将立即失效，当前在线实例会断开连接。`,
    confirmLabel: '确认轮换',
    danger: false,
    action: async () => {
      const res = await api.rotateToken(t.id)
      tokenValue.value = res.token
      tokenAvailable.value = true
      tokenErr.value = ''
      modalState.value = {
        title: `「${t.name}」的新令牌`,
        token: res.token,
        commands: res.commands,
        notice: '令牌已轮换，旧令牌已失效，请更新各客户端的启动参数。之后仍可随时在隧道详情页复制此令牌。',
      }
      await loadAll()
    },
  }
}

function askKick() {
  if (!tunnel.value) return
  const t = tunnel.value
  confirmState.value = {
    title: '断开当前连接',
    message: `确定断开「${t.name}」当前在线的客户端实例吗？客户端稍后会自动重连。`,
    confirmLabel: '确认断开',
    danger: false,
    action: async () => {
      await api.kickTunnel(t.id)
      await loadAll()
    },
  }
}

function askDeleteTunnel() {
  if (!tunnel.value) return
  const t = tunnel.value
  confirmState.value = {
    title: '删除隧道',
    message: `确定永久删除隧道「${t.name}」及其关联的全部路由吗？此操作不可撤销。`,
    confirmLabel: '删除隧道',
    danger: true,
    action: async () => {
      await api.deleteTunnel(t.id)
      router.push('/tunnels')
    },
  }
}

const DEFAULT_TARGETS: Record<'http' | 'https' | 'tcp' | 'ssh', string> = {
  http: 'http://127.0.0.1:3000',
  https: 'https://127.0.0.1:8443',
  tcp: 'tcp://127.0.0.1:3389',
  ssh: 'ssh://127.0.0.1:22',
}

function onProtocolChange() {
  const cur = ruleForm.value.service_url.trim()
  const isDefault = !cur || Object.values(DEFAULT_TARGETS).includes(cur)
  if (isDefault) {
    ruleForm.value.service_url = DEFAULT_TARGETS[ruleForm.value.protocol]
  } else if (/^(http|https|tcp|ssh):\/\//i.test(cur)) {
    ruleForm.value.service_url = cur.replace(/^(http|https|tcp|ssh):\/\//i, `${ruleForm.value.protocol}://`)
  } else {
    ruleForm.value.service_url = `${ruleForm.value.protocol}://${cur}`
  }
}

function openCreateRule() {
  editingRuleId.value = ''
  ruleFormErr.value = ''
  ruleForm.value = emptyRuleForm()
  ruleDialogOpen.value = true
}

function openEditRule(r: Rule) {
  editingRuleId.value = r.id
  ruleFormErr.value = ''
  ruleForm.value = {
    hostname: r.hostname,
    path_prefix: r.path_prefix,
    protocol: r.protocol,
    public_port: r.public_port || 0,
    service_url: r.service_url,
    host_override: r.host_override,
    origin_tls_verify: r.origin_tls_verify,
    enabled: r.enabled,
    priority: r.priority,
    access_mode: r.access.mode || 'none',
    basic_user: r.access.basic_user || '',
    basic_pass: r.access.basic_pass || '',
    api_key: r.access.api_key || '',
    ip_allowlist_text: (r.access.ip_allowlist || []).join('\n'),
    rate_limit_rps: r.access.rate_limit_rps || 0,
  }
  ruleDialogOpen.value = true
}

async function saveRule() {
  if (!tunnel.value) return
  ruleFormErr.value = ''
  const payload: Partial<Rule> = {
    tunnel_id: tunnel.value.id,
    hostname: ruleForm.value.hostname.trim(),
    path_prefix: ruleForm.value.path_prefix.trim(),
    protocol: ruleForm.value.protocol,
    public_port:
      ruleForm.value.protocol === 'tcp' || ruleForm.value.protocol === 'ssh'
        ? Number(ruleForm.value.public_port) || 0
        : 0,
    service_url: ruleForm.value.service_url.trim(),
    host_override: ruleForm.value.host_override.trim(),
    origin_tls_verify: ruleForm.value.origin_tls_verify,
    enabled: ruleForm.value.enabled,
    priority: Number(ruleForm.value.priority) || 100,
    access: {
      mode: ruleForm.value.access_mode,
      basic_user: ruleForm.value.basic_user,
      basic_pass: ruleForm.value.basic_pass,
      api_key: ruleForm.value.api_key,
      ip_allowlist: ruleForm.value.ip_allowlist_text
        .split(/[\n,]/)
        .map((s) => s.trim())
        .filter(Boolean),
      rate_limit_rps: Number(ruleForm.value.rate_limit_rps) || 0,
    },
  }
  try {
    if (editingRuleId.value) {
      await api.updateRule(editingRuleId.value, payload)
    } else {
      await api.createRule(payload)
    }
    ruleDialogOpen.value = false
    await loadAll()
  } catch (e) {
    ruleFormErr.value = e instanceof Error ? e.message : '保存失败'
  }
}

async function toggleRule(r: Rule) {
  await api.updateRule(r.id, { ...r, enabled: !r.enabled })
  await loadAll()
}

function askDeleteRule(r: Rule) {
  confirmState.value = {
    title: '删除路由',
    message: `确定删除路由 ${r.hostname}${r.path_prefix} 吗？删除后立即下发给在线客户端。`,
    confirmLabel: '删除',
    danger: true,
    action: async () => {
      await api.deleteRule(r.id)
      await loadAll()
    },
  }
}

function openTCPHelper(r: Rule) {
  const keyArg = r.access.mode === 'api_key' && r.access.api_key ? ` --api-key ${r.access.api_key}` : ''
  const cmd = `qingzhou-agent access tcp --edge ${edgeURL.value} --hostname ${r.hostname} --listen 127.0.0.1:13389${keyArg}`
  const sshCmd = `ssh -o ProxyCommand="qingzhou-agent access tcp --edge ${edgeURL.value} --hostname ${r.hostname} --stdio${keyArg}" user@${r.hostname}`
  const directAddr = r.public_port ? `${tunnelHostOnly.value}:${r.public_port}` : ''
  tcpModal.value = { hostname: r.hostname, protocol: r.protocol, publicPort: r.public_port || 0, directAddr, cmd, sshCmd }
}

function externalHref(r: Rule): string | null {
  if (r.protocol === 'tcp' || r.protocol === 'ssh') return null
  if (r.hostname.startsWith('*.')) return null
  const baseScheme = edgeURL.value?.startsWith('https://') ? 'https' : 'http'
  return `${baseScheme}://${r.hostname}${r.path_prefix || ''}`
}

function protocolBadge(p: string) {
  switch (p) {
    case 'ssh':
      return 'SSH 隧道'
    case 'tcp':
      return 'TCP 转发'
    case 'https':
      return 'HTTPS 应用'
    default:
      return '已发布的应用程序'
  }
}

function accessLabel(mode: string) {
  switch (mode) {
    case 'basic_auth':
      return 'Basic 密码'
    case 'api_key':
      return 'API Key'
    case 'ip_allowlist':
      return 'IP 白名单'
    default:
      return '公开'
  }
}

function statusClass(code: number) {
  if (code === 101) return 'bg-[#eff6ff] text-[#0051c3]'
  if (code >= 500) return 'bg-[#fef3f2] text-[#b42318]'
  if (code >= 400) return 'bg-[#fef3c7] text-[#b45309]'
  return 'bg-[#dcfce7] text-[#15803d]'
}

function fmtTime(iso: string) {
  return new Date(iso).toLocaleTimeString('zh-CN', { hour12: false })
}

async function runConfirm() {
  if (!confirmState.value) return
  const act = confirmState.value.action
  confirmState.value = null
  await act()
}

async function startLogsStream() {
  if (logSource) return
  const res = await api.inspectorLogs(100, tunnelId.value)
  logs.value = res.logs
  logSource = new EventSource('/api/v1/inspector/stream', { withCredentials: true })
  logSource.onopen = () => (logsConnected.value = true)
  logSource.onerror = () => (logsConnected.value = false)
  logSource.onmessage = (ev) => {
    if (logsPaused.value) return
    try {
      const payload = JSON.parse(ev.data)
      if (payload.type === 'request' && payload.data?.tunnel_id === tunnelId.value) {
        logs.value.unshift(payload.data)
        if (logs.value.length > 200) logs.value.pop()
      }
    } catch {
      // ignore
    }
  }
}

function stopLogsStream() {
  logSource?.close()
  logSource = null
  logsConnected.value = false
}

watch(tab, (next) => {
  if (next === 'logs') startLogsStream()
  else stopLogsStream()
})

watch(tunnelId, () => {
  stopLogsStream()
  loading.value = true
  loadAll()
  if (tab.value === 'logs') startLogsStream()
})

onMounted(() => {
  if (route.query.tab === 'routes' || route.query.tab === 'logs') {
    tab.value = route.query.tab
  }
  loadAll()
  pollTimer = window.setInterval(loadAll, 8000)
})

onBeforeUnmount(() => {
  if (pollTimer) window.clearInterval(pollTimer)
  stopLogsStream()
})
</script>

<template>
  <div class="min-h-screen flex flex-col">
    <!-- Top Sticky Tab Bar (matching Cloudflare screenshot) -->
    <div class="sticky top-14 md:top-0 z-10 bg-white border-b border-[#e5e5e5] px-4 sm:px-6 h-14 flex items-center justify-between gap-4">
      <div class="flex items-center gap-3 min-w-0">
        <router-link
          to="/tunnels"
          class="inline-flex items-center gap-1.5 text-[13px] text-[#595959] hover:text-[#1d1d1f] shrink-0 ui-transition"
        >
          <ArrowLeft class="w-4 h-4" />
          <span class="hidden sm:inline">Tunnels</span>
        </router-link>
        <span class="hidden sm:inline text-[#d4d4d8]">/</span>

        <!-- Segmented Tab Pill Switcher -->
        <div role="tablist" class="inline-flex items-center gap-1">
          <button
            v-for="item in [
              { k: 'overview', label: '概览' },
              { k: 'routes', label: '路由' },
              { k: 'logs', label: '实时日志' },
            ]"
            :key="item.k"
            role="tab"
            :aria-selected="tab === item.k"
            @click="tab = item.k as 'overview' | 'routes' | 'logs'"
            class="px-3 py-1.5 rounded-[7px] text-[13.5px] font-medium cursor-pointer ui-transition whitespace-nowrap"
            :class="
              tab === item.k
                ? 'bg-[#f4f4f5] text-[#1d1d1f] border border-[#e5e5e5]'
                : 'text-[#595959] hover:bg-[#f4f4f5]/60 hover:text-[#1d1d1f] border border-transparent'
            "
          >
            {{ item.label }}
            <span
              v-if="item.k === 'routes' && rules.length"
              class="ml-1 text-[11.5px] text-[#737373] tabular-nums"
            >
              {{ rules.length }}
            </span>
          </button>
        </div>
      </div>

      <div v-if="tunnel" class="hidden md:flex items-center gap-2 shrink-0">
        <span class="text-[13px] font-medium text-[#1d1d1f] truncate max-w-[200px]">{{ tunnel.name }}</span>
        <span
          class="inline-flex items-center px-2 py-0.5 rounded-md text-[12px] font-medium"
          :class="tunnel.status === 'online' ? 'bg-[#dcfce7] text-[#15803d]' : 'bg-[#f4f4f5] text-[#595959]'"
        >
          {{ tunnel.status === 'online' ? '健康' : '离线' }}
        </span>
      </div>
    </div>

    <!-- Loading / Error -->
    <div v-if="loading" class="p-8 text-[14px] text-[#737373]">正在加载隧道详情...</div>
    <div v-else-if="loadErr || !tunnel" class="p-8">
      <div class="cf-card p-6 max-w-md">
        <p class="text-[14px] text-[#b42318]">{{ loadErr || '未找到该隧道' }}</p>
        <router-link to="/tunnels" class="btn-secondary mt-4">返回 Tunnels 列表</router-link>
      </div>
    </div>

    <!-- Main 2-column Workbench -->
    <div v-else class="flex-1 p-4 sm:p-6 max-w-[1440px] w-full mx-auto">
      <!-- OVERVIEW TAB -->
      <div
        v-show="tab === 'overview'"
        class="grid grid-cols-1 lg:grid-cols-[minmax(0,1fr)_316px] xl:grid-cols-[minmax(0,1fr)_336px] gap-5 items-start"
      >
        <!-- Left Main Column -->
        <div class="space-y-5 min-w-0">
          <!-- 1. 指标卡片 -->
          <section class="cf-card overflow-hidden">
            <div class="px-5 py-3.5 border-b border-[#e5e5e5] bg-[#fafafa]/60">
              <h2 class="text-[14px] font-semibold text-[#1d1d1f]">指标</h2>
            </div>
            <div class="grid grid-cols-2 sm:grid-cols-4 divide-y sm:divide-y-0 sm:divide-x divide-[#e5e5e5]">
              <div class="p-5">
                <div class="flex items-center gap-1 text-[12.5px] text-[#595959]">
                  <span>在线实例</span>
                  <Info class="w-3.5 h-3.5 text-[#a1a1aa]" />
                </div>
                <div class="mt-2.5 text-[24px] font-semibold tracking-tight text-[#1d1d1f] tabular-nums">
                  {{ tunnel.status === 'online' ? 1 : 0 }}
                </div>
              </div>

              <div class="p-5">
                <div class="flex items-center gap-1 text-[12.5px] text-[#595959]">
                  <span>路由</span>
                  <Info class="w-3.5 h-3.5 text-[#a1a1aa]" />
                </div>
                <div class="mt-2.5 text-[24px] font-semibold tracking-tight text-[#1d1d1f] tabular-nums">
                  {{ rules.length }}
                </div>
              </div>

              <div class="p-5">
                <div class="text-[12.5px] text-[#595959]">状态</div>
                <div class="mt-3">
                  <span
                    class="inline-flex items-center px-2.5 py-0.5 rounded-[6px] text-[13px] font-medium"
                    :class="
                      tunnel.status === 'online'
                        ? 'bg-[#dcfce7] text-[#15803d]'
                        : 'bg-[#f4f4f5] text-[#595959]'
                    "
                  >
                    {{ tunnel.status === 'online' ? '健康' : '离线' }}
                  </span>
                </div>
              </div>

              <div class="p-5">
                <div class="text-[12.5px] text-[#595959]">{{ tunnel.status === 'online' ? '延迟 / 心跳' : '最近在线' }}</div>
                <div class="mt-2.5 text-[20px] font-semibold tracking-tight text-[#1d1d1f] tabular-nums">
                  {{ tunnel.status === 'online' ? `${tunnel.rtt_ms} ms` : formatRelative(tunnel.last_seen_at) }}
                </div>
              </div>
            </div>
          </section>

          <!-- 1.5 上下行流量卡片 -->
          <section class="cf-card p-5">
            <div class="flex flex-wrap items-center justify-between gap-3 mb-2">
              <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
                <h2 class="text-[14px] font-semibold text-[#1d1d1f]">上下行流量</h2>
                <span class="text-[12.5px] font-mono tabular-nums text-[#0051c3]">
                  {{ trafficShortLabel }} ↑ {{ formatBytes(windowBytesOut) }}
                </span>
                <span class="text-[12.5px] font-mono tabular-nums text-[#15803d]">
                  {{ trafficShortLabel }} ↓ {{ formatBytes(windowBytesIn) }}
                </span>
              </div>
              <div role="tablist" class="inline-flex items-center gap-0.5 bg-[#fafafa] border border-[#e5e5e5] rounded-[6px] p-0.5">
                <button
                  v-for="opt in [
                    { m: 30, label: '30m' },
                    { m: 60, label: '1h' },
                    { m: 360, label: '6h' },
                    { m: 1440, label: '24h' },
                  ]"
                  :key="opt.m"
                  type="button"
                  @click="trafficMinutes = opt.m; loadAll()"
                  class="px-2 py-0.5 rounded-[4px] text-[12px] font-medium cursor-pointer ui-transition"
                  :class="trafficMinutes === opt.m ? 'bg-white text-[#1d1d1f] shadow-xs' : 'text-[#595959] hover:text-[#1d1d1f]'"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>
            <BandwidthChart :points="trafficPoints" />
          </section>

          <!-- 2. 连接实例卡片 -->
          <section class="cf-card overflow-hidden">
            <div class="px-5 py-3.5 border-b border-[#e5e5e5] flex flex-wrap items-center justify-between gap-3">
              <div class="flex items-center gap-2">
                <h2 class="text-[14px] font-semibold text-[#1d1d1f]">连接实例</h2>
                <span class="text-[12px] text-[#737373] tabular-nums">{{ tunnel.status === 'online' ? '1 在线' : '0 在线' }}</span>
                <span class="hidden sm:inline text-[11.5px] text-[#a1a1aa]">· 同一隧道保持 1 条活跃连接</span>
              </div>
              <div class="flex items-center gap-2">
                <button
                  v-if="tunnel.status === 'online'"
                  @click="askKick"
                  class="btn-secondary text-[13px] py-1.5 px-3"
                >
                  <Unplug class="w-3.5 h-3.5" />
                  <span>断开连接</span>
                </button>
                <button
                  @click="fetchToken(true)"
                  :disabled="tokenLoading"
                  class="btn-secondary text-[13px] py-1.5 px-3"
                >
                  <Plus class="w-3.5 h-3.5" />
                  <span>部署客户端</span>
                </button>
              </div>
            </div>

            <div class="overflow-x-auto">
              <table class="w-full text-left border-collapse">
                <thead>
                  <tr class="bg-[#fafafa] text-[12.5px] text-[#595959] border-b border-[#e5e5e5] whitespace-nowrap">
                    <th class="py-2.5 px-5 font-medium">实例 ID</th>
                    <th class="py-2.5 px-3 font-medium">主机名</th>
                    <th class="py-2.5 px-3 font-medium">源站 IP</th>
                    <th class="py-2.5 px-3 font-medium">传输通道</th>
                    <th class="py-2.5 px-3 font-medium">版本</th>
                    <th class="py-2.5 px-3 font-medium">活跃流</th>
                    <th class="py-2.5 px-3 font-medium">最近心跳</th>
                    <th class="py-2.5 px-4 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-[#e5e5e5] text-[13px]">
                  <tr v-if="tunnel.status !== 'online'">
                    <td colspan="8" class="py-10 px-5 text-center text-[#737373]">
                      当前没有在线客户端实例。点击右上角「部署客户端」获取启动命令，或确认内网 <code class="font-mono text-[#1d1d1f]">qingzhou-agent</code> 是否正常运行。
                    </td>
                  </tr>
                  <tr v-else class="hover:bg-[#fafafa]">
                    <td class="py-3.5 px-5">
                      <div class="inline-flex items-center gap-1.5 font-mono text-[12px] text-[#1d1d1f]">
                        <span>{{ tunnel.id.slice(0, 12) }}...</span>
                        <button
                          @click="copy('replica-id', tunnel.id)"
                          class="text-[#a1a1aa] hover:text-[#1d1d1f] cursor-pointer"
                          title="复制完整 ID"
                        >
                          <Check v-if="copiedKey === 'replica-id'" class="w-3.5 h-3.5 text-[#15803d]" />
                          <Copy v-else class="w-3.5 h-3.5" />
                        </button>
                      </div>
                    </td>
                    <td class="py-3.5 px-3 text-[#1d1d1f] whitespace-nowrap">{{ tunnel.client_host || '-' }}</td>
                    <td class="py-3.5 px-3 font-mono text-[12.5px] text-[#1d1d1f] whitespace-nowrap">{{ tunnel.remote_ip || '-' }}</td>
                    <td class="py-3.5 px-3 whitespace-nowrap">
                      <span class="font-mono text-[12px] text-[#595959]">{{ tunnel.transport_mode || '-' }}</span>
                    </td>
                    <td class="py-3.5 px-3 whitespace-nowrap">
                      <div v-if="tunnel.client_version" class="inline-flex items-center gap-1.5">
                        <span
                          class="inline-flex items-center px-2 py-0.5 rounded-full font-mono text-[11.5px] font-medium"
                          :class="tunnel.update_available ? 'bg-[#fef3c7] text-[#b45309]' : 'bg-[#dcfce7] text-[#15803d]'"
                        >
                          v{{ tunnel.client_version.replace(/^v/, '') }}
                        </span>
                        <span v-if="tunnel.update_available" class="text-[11.5px] text-[#b45309] font-medium">
                          → v{{ tunnel.latest_agent_version }}
                        </span>
                      </div>
                      <span v-else class="text-[#a1a1aa]">-</span>
                    </td>
                    <td class="py-3.5 px-3 tabular-nums text-[#595959]">{{ tunnel.active_streams }}</td>
                    <td class="py-3.5 px-3 text-[#595959] whitespace-nowrap">{{ formatRelative(tunnel.last_seen_at) }}</td>
                    <td class="py-3.5 px-4 text-right">
                      <button
                        @click="askKick"
                        class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f] cursor-pointer"
                        title="断开此实例"
                      >
                        <Unplug class="w-3.5 h-3.5" />
                      </button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div
              v-if="tunnel.update_available && tunnel.latest_agent_version"
              class="px-5 py-3 bg-[#fef3c7]/45 border-t border-[#fde68a] flex flex-wrap items-center justify-between gap-2"
            >
              <span class="text-[12.5px] text-[#92400e]">
                检测到客户端版本可升级（v{{ tunnel.client_version?.replace(/^v/, '') }} → v{{ tunnel.latest_agent_version }}）：
                <code class="font-mono ml-1">qingzhou-agent upgrade --edge {{ adminOrigin }}</code>
              </span>
              <button
                @click="copy('upgrade-cmd', `qingzhou-agent upgrade --edge ${adminOrigin}`)"
                class="inline-flex items-center gap-1 text-[12.5px] font-medium text-[#b45309] hover:underline cursor-pointer"
              >
                <Check v-if="copiedKey === 'upgrade-cmd'" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copiedKey === 'upgrade-cmd' ? '已复制升级命令' : '复制升级命令' }}</span>
              </button>
            </div>
          </section>

          <!-- 3. 路由卡片（点阵画布拓扑图） -->
          <section class="cf-card overflow-hidden">
            <div class="px-5 py-3.5 border-b border-[#e5e5e5] flex items-center justify-between gap-3">
              <div class="flex items-center gap-2">
                <h2 class="text-[14px] font-semibold text-[#1d1d1f]">路由</h2>
                <span class="text-[12px] text-[#737373] tabular-nums">{{ rules.length }}</span>
              </div>
              <button
                @click="tab = 'routes'"
                class="inline-flex items-center gap-1 text-[13px] font-medium text-[#595959] hover:text-[#1d1d1f] cursor-pointer ui-transition"
              >
                <span class="underline underline-offset-4 decoration-[#d4d4d8]">查看全部</span>
                <ArrowRight class="w-3.5 h-3.5" />
              </button>
            </div>
            <TunnelRouteFlow
              :tunnel="tunnel"
              :rules="rules"
              :edge-url="edgeURL"
              @select-rule="openEditRule"
              @add-route="openCreateRule"
            />
          </section>
        </div>

        <!-- Right Rail -->
        <aside class="space-y-4">
          <!-- 隧道详情卡片 -->
          <section class="cf-card p-5 space-y-4">
            <h2 class="text-[15px] font-semibold text-[#1d1d1f]">隧道详情</h2>

            <div>
              <div class="text-[12px] text-[#737373] mb-1">名称</div>
              <div v-if="!editingName" class="flex items-center gap-2">
                <span class="text-[14px] font-medium text-[#1d1d1f]">{{ tunnel.name }}</span>
                <button
                  @click="startEditName"
                  class="p-1 rounded text-[#737373] hover:bg-[#f4f4f5] hover:text-[#1d1d1f] cursor-pointer"
                  title="重命名"
                >
                  <Pencil class="w-3.5 h-3.5" />
                </button>
              </div>
              <form v-else @submit.prevent="saveName" class="flex items-center gap-1.5">
                <input v-model="nameDraft" autofocus class="input-base py-1 px-2 text-[13px]" />
                <button type="submit" class="p-1.5 rounded bg-[#0051c3] text-white cursor-pointer" title="保存">
                  <Check class="w-3.5 h-3.5" />
                </button>
                <button type="button" @click="editingName = false" class="p-1.5 rounded border border-[#d4d4d8] text-[#595959] cursor-pointer" title="取消">
                  <X class="w-3.5 h-3.5" />
                </button>
              </form>
            </div>

            <div>
              <div class="text-[12px] text-[#737373] mb-1">隧道 ID</div>
              <div class="flex items-start justify-between gap-2">
                <span class="font-mono text-[12px] text-[#1d1d1f] break-all leading-relaxed">{{ tunnel.id }}</span>
                <button
                  @click="copy('tunnel-id', tunnel.id)"
                  class="p-1 rounded text-[#a1a1aa] hover:bg-[#f4f4f5] hover:text-[#1d1d1f] shrink-0 cursor-pointer"
                  title="复制隧道 ID"
                >
                  <Check v-if="copiedKey === 'tunnel-id'" class="w-3.5 h-3.5 text-[#15803d]" />
                  <Copy v-else class="w-3.5 h-3.5" />
                </button>
              </div>
            </div>

            <div>
              <div class="text-[12px] text-[#737373] mb-1">类型</div>
              <div class="font-mono text-[12.5px] text-[#1d1d1f]">qingzhou-agent</div>
            </div>

            <div v-if="tunnel.description">
              <div class="text-[12px] text-[#737373] mb-1">备注</div>
              <div class="text-[13px] text-[#595959]">{{ tunnel.description }}</div>
            </div>
          </section>

          <!-- 隧道令牌卡片 -->
          <section class="cf-card p-5 space-y-3.5">
            <h2 class="text-[15px] font-semibold text-[#1d1d1f]">隧道令牌</h2>

            <div>
              <div class="flex items-center justify-between mb-1.5">
                <span class="text-[12px] text-[#737373]">令牌</span>
                <div class="inline-flex items-center gap-2">
                  <button
                    type="button"
                    @click="toggleTokenVisible"
                    :disabled="tokenLoading"
                    class="inline-flex items-center gap-1 text-[12px] text-[#595959] hover:text-[#1d1d1f] cursor-pointer"
                  >
                    <EyeOff v-if="tokenVisible" class="w-3.5 h-3.5" />
                    <Eye v-else class="w-3.5 h-3.5" />
                    <span>{{ tokenVisible ? '隐藏' : '显示' }}</span>
                  </button>
                  <button
                    type="button"
                    @click="copyToken"
                    :disabled="tokenLoading"
                    class="inline-flex items-center gap-1 text-[12px] font-medium text-[#0051c3] hover:text-[#003c91] cursor-pointer"
                  >
                    <Check v-if="copiedKey === 'token-copy'" class="w-3.5 h-3.5 text-[#15803d]" />
                    <Copy v-else class="w-3.5 h-3.5" />
                    <span>{{ copiedKey === 'token-copy' ? '已复制' : '复制' }}</span>
                  </button>
                </div>
              </div>
              <div
                class="w-full font-mono text-[12px] px-3 py-2 rounded-[7px] bg-[#fafafa] border border-[#e5e5e5] text-[#1d1d1f] break-all select-all"
              >
                {{ tokenVisible && tokenValue ? tokenValue : '••••••••••••••••••••••••' }}
              </div>
              <p v-if="tokenErr" class="mt-2 text-[12px] text-[#b45309] leading-relaxed">
                {{ tokenErr }}
              </p>
            </div>

            <p class="text-[12.5px] leading-relaxed text-[#737373]">
              使用此令牌运行 <code class="font-mono text-[#595959]">qingzhou-agent</code>（命令行、Docker 或 systemd）。任何持有此令牌的人都可以接入该隧道。
            </p>

            <div class="grid grid-cols-2 gap-2">
              <button @click="fetchToken(true)" :disabled="tokenLoading" class="btn-secondary py-2 text-[12.5px]">
                <Terminal class="w-3.5 h-3.5" />
                <span>部署命令</span>
              </button>
              <button @click="askRotate" class="btn-secondary py-2 text-[12.5px]">
                <RefreshCw class="w-3.5 h-3.5" />
                <span>轮换令牌</span>
              </button>
            </div>
          </section>

          <!-- 快捷入口卡片（对应截图右下角卡片） -->
          <button
            type="button"
            @click="tab = 'logs'"
            class="cf-card w-full p-4 text-left flex items-center justify-between gap-3 hover:bg-[#fafafa] cursor-pointer ui-transition"
          >
            <div>
              <div class="text-[14px] font-semibold text-[#1d1d1f]">实时流量日志</div>
              <div class="text-[12.5px] text-[#737373] mt-0.5">实时观察经过该隧道的请求与异常</div>
            </div>
            <ChevronRight class="w-4 h-4 text-[#a1a1aa] shrink-0" />
          </button>

          <router-link
            to="/tunnels"
            class="cf-card w-full p-4 text-left flex items-center justify-between gap-3 hover:bg-[#fafafa] ui-transition"
          >
            <div class="flex items-center gap-2.5">
              <Download class="w-4 h-4 text-[#595959] shrink-0" />
              <div>
                <div class="text-[13.5px] font-semibold text-[#1d1d1f]">下载客户端</div>
                <div class="text-[12px] text-[#737373]">Linux / macOS / Windows</div>
              </div>
            </div>
            <ChevronRight class="w-4 h-4 text-[#a1a1aa] shrink-0" />
          </router-link>

          <button
            type="button"
            @click="askDeleteTunnel"
            class="w-full py-2 text-[13px] font-medium text-[#b42318] hover:underline cursor-pointer"
          >
            删除此隧道
          </button>
        </aside>
      </div>

      <!-- ROUTES TAB -->
      <div v-show="tab === 'routes'" class="space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 class="text-[16px] font-semibold text-[#1d1d1f]">{{ tunnel.name }} 的路由规则</h2>
            <p class="text-[13px] text-[#737373] mt-0.5">变更保存后实时热推送至在线客户端，无需重启 Agent</p>
          </div>
          <button @click="openCreateRule" class="btn-primary">
            <Plus class="w-4 h-4" />
            <span>添加路由</span>
          </button>
        </div>

        <section class="cf-card overflow-hidden">
          <div class="overflow-x-auto">
            <table class="w-full text-left border-collapse">
              <thead>
                <tr class="bg-[#fafafa] text-[12.5px] text-[#595959] border-b border-[#e5e5e5] whitespace-nowrap">
                  <th class="py-3 px-5 font-medium">主机名 / 路径</th>
                  <th class="py-3 px-4 font-medium">类型</th>
                  <th class="py-3 px-4 font-medium">内网目标</th>
                  <th class="py-3 px-4 font-medium">访问控制</th>
                  <th class="py-3 px-4 font-medium">状态</th>
                  <th class="py-3 px-5 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[#e5e5e5] text-[13.5px]">
                <tr v-if="!rules.length">
                  <td colspan="6" class="py-12 text-center text-[#737373]">
                    暂无路由规则，点击右上角「添加路由」暴露内网服务。
                  </td>
                </tr>
                <tr v-for="r in rules" :key="r.id" class="hover:bg-[#fafafa] ui-transition">
                  <td class="py-3.5 px-5 whitespace-nowrap">
                    <a
                      v-if="externalHref(r)"
                      :href="externalHref(r)!"
                      target="_blank"
                      rel="noopener noreferrer"
                      class="inline-flex items-center gap-1 font-mono text-[13px] font-medium text-[#0051c3] hover:underline"
                    >
                      <span>{{ r.hostname }}<span v-if="r.path_prefix" class="text-[#737373]">{{ r.path_prefix }}</span></span>
                      <ExternalLink class="w-3.5 h-3.5 opacity-75" />
                    </a>
                    <span v-else class="font-mono text-[13px] font-medium text-[#1d1d1f]">
                      {{ r.hostname }}<span v-if="r.path_prefix" class="text-[#737373]">{{ r.path_prefix }}</span>
                    </span>
                  </td>
                  <td class="py-3.5 px-4 whitespace-nowrap">
                    <span class="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full bg-[#f4f4f5] text-[#3f3f46] text-[12px] font-medium">
                      <Terminal v-if="r.protocol === 'tcp' || r.protocol === 'ssh'" class="w-3 h-3" />
                      <Globe v-else class="w-3 h-3" />
                      <span>{{ protocolBadge(r.protocol) }}</span>
                    </span>
                    <span
                      v-if="r.public_port"
                      class="ml-1.5 inline-flex items-center px-2 py-0.5 rounded-full font-mono text-[11.5px] font-medium"
                      :class="r.listen_error ? 'bg-[#fef3f2] text-[#b42318]' : 'bg-[#eff6ff] text-[#0051c3]'"
                      :title="r.listen_error || `公网直连端口 :${r.public_port}`"
                    >
                      {{ r.listen_error ? `端口异常 :${r.public_port}` : `直连 :${r.public_port}` }}
                    </span>
                  </td>
                  <td class="py-3.5 px-4 font-mono text-[12.5px] text-[#595959] whitespace-nowrap">{{ r.service_url }}</td>
                  <td class="py-3.5 px-4 text-[13px] text-[#595959] whitespace-nowrap">
                    {{ accessLabel(r.access.mode) }}
                    <span v-if="r.access.rate_limit_rps" class="text-[#737373]">· {{ r.access.rate_limit_rps }} rps</span>
                  </td>
                  <td class="py-3.5 px-4 whitespace-nowrap">
                    <button
                      type="button"
                      role="switch"
                      :aria-checked="r.enabled"
                      @click="toggleRule(r)"
                      class="inline-flex items-center gap-2 cursor-pointer"
                    >
                      <span
                        class="relative inline-flex h-4.5 w-8 shrink-0 rounded-full border-2 border-transparent ui-transition"
                        :class="r.enabled ? 'bg-[#0051c3]' : 'bg-[#d4d4d8]'"
                      >
                        <span
                          class="pointer-events-none inline-block h-3.5 w-3.5 rounded-full bg-white shadow-xs ui-transition"
                          :class="r.enabled ? 'translate-x-3.5' : 'translate-x-0'"
                        ></span>
                      </span>
                      <span class="text-[12.5px]" :class="r.enabled ? 'text-[#1d1d1f]' : 'text-[#737373]'">
                        {{ r.enabled ? '启用' : '停用' }}
                      </span>
                    </button>
                  </td>
                  <td class="py-3.5 px-5 text-right whitespace-nowrap">
                    <div class="inline-flex items-center gap-1">
                      <button
                        v-if="r.protocol === 'tcp' || r.protocol === 'ssh'"
                        @click="openTCPHelper(r)"
                        class="p-1.5 rounded text-[#0051c3] hover:bg-[#eff6ff] cursor-pointer"
                        title="查看客户端连接命令"
                      >
                        <Terminal class="w-4 h-4" />
                      </button>
                      <button
                        @click="openEditRule(r)"
                        class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f] cursor-pointer"
                        title="编辑"
                      >
                        <Pencil class="w-4 h-4" />
                      </button>
                      <button
                        @click="askDeleteRule(r)"
                        class="p-1.5 rounded text-[#595959] hover:bg-[#fef3f2] hover:text-[#b42318] cursor-pointer"
                        title="删除"
                      >
                        <Trash2 class="w-4 h-4" />
                      </button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </div>

      <!-- LOGS TAB -->
      <div v-show="tab === 'logs'" class="space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 class="text-[16px] font-semibold text-[#1d1d1f]">{{ tunnel.name }} 实时日志</h2>
            <p class="text-[13px] text-[#737373] mt-0.5">
              {{ logsPaused ? '已暂停接收' : logsConnected ? 'SSE 实时流已连接' : '正在连接...' }}
            </p>
          </div>
          <div class="flex items-center gap-2">
            <button @click="logsPaused = !logsPaused" class="btn-secondary">
              <Play v-if="logsPaused" class="w-3.5 h-3.5" />
              <Pause v-else class="w-3.5 h-3.5" />
              <span>{{ logsPaused ? '继续' : '暂停' }}</span>
            </button>
            <button @click="logs = []" class="btn-secondary">
              <Trash2 class="w-3.5 h-3.5" />
              <span>清空</span>
            </button>
          </div>
        </div>

        <section class="cf-card overflow-hidden">
          <div class="overflow-x-auto">
            <table class="w-full text-left border-collapse">
              <thead>
                <tr class="bg-[#fafafa] text-[12.5px] text-[#595959] border-b border-[#e5e5e5] whitespace-nowrap">
                  <th class="py-2.5 px-4 font-medium">时间</th>
                  <th class="py-2.5 px-3 font-medium">状态</th>
                  <th class="py-2.5 px-3 font-medium">方法</th>
                  <th class="py-2.5 px-4 font-medium">主机名与路径</th>
                  <th class="py-2.5 px-3 font-medium">耗时</th>
                  <th class="py-2.5 px-3 font-medium">流量</th>
                  <th class="py-2.5 px-4 font-medium">来源 IP</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[#e5e5e5] text-[13px]">
                <tr v-if="!logs.length">
                  <td colspan="7" class="py-12 text-center text-[#737373]">
                    <Activity class="w-5 h-5 mx-auto mb-2 text-[#a1a1aa]" />
                    等待流量进入此隧道...
                  </td>
                </tr>
                <tr v-for="l in logs" :key="l.id" class="hover:bg-[#fafafa]">
                  <td class="py-2.5 px-4 font-mono text-[12px] text-[#737373] tabular-nums whitespace-nowrap">{{ fmtTime(l.timestamp) }}</td>
                  <td class="py-2.5 px-3 whitespace-nowrap">
                    <span class="inline-flex px-2 py-0.5 rounded font-mono text-[12px] font-medium tabular-nums" :class="statusClass(l.status)">
                      {{ l.status }}
                    </span>
                  </td>
                  <td class="py-2.5 px-3 font-mono text-[12px] font-medium text-[#1d1d1f] whitespace-nowrap">{{ l.method }}</td>
                  <td class="py-2.5 px-4 font-mono text-[12px] text-[#1d1d1f] max-w-md">
                    <div class="truncate">
                      <span class="text-[#595959]">{{ l.hostname }}</span>{{ l.path ? ` ${l.path}` : '' }}
                    </div>
                    <div v-if="l.error" class="mt-0.5 font-sans text-[11.5px] text-[#b42318] break-all">
                      {{ l.error }}
                    </div>
                  </td>
                  <td class="py-2.5 px-3 tabular-nums text-[#595959] whitespace-nowrap">{{ l.latency_ms }} ms</td>
                  <td class="py-2.5 px-3 tabular-nums text-[#595959] whitespace-nowrap">{{ formatBytes(l.bytes_out) }}</td>
                  <td class="py-2.5 px-4 font-mono text-[12px] text-[#595959] whitespace-nowrap">{{ l.client_ip }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </div>

    <!-- Rule Create / Edit Modal -->
    <div
      v-if="ruleDialogOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4"
      @click.self="ruleDialogOpen = false"
    >
      <div class="w-full max-w-[36rem] bg-white rounded-[10px] border border-[#e5e5e5] shadow-xl overflow-hidden max-h-[90vh] flex flex-col">
        <div class="px-5 py-4 border-b border-[#e5e5e5] flex items-center justify-between shrink-0">
          <h3 class="text-[15px] font-semibold text-[#1d1d1f]">{{ editingRuleId ? '编辑路由' : '添加路由' }}</h3>
          <button @click="ruleDialogOpen = false" class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>

        <form @submit.prevent="saveRule" class="p-5 space-y-4 overflow-y-auto">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">协议类型</label>
              <select v-model="ruleForm.protocol" @change="onProtocolChange" class="input-base">
                <option value="http">网页服务 (HTTP / WebSocket)</option>
                <option value="https">加密源站 (HTTPS)</option>
                <option value="tcp">通用端口穿透 (TCP)</option>
                <option value="ssh">远程终端穿透 (SSH)</option>
              </select>
            </div>
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">优先级（越小越先匹配）</label>
              <input v-model.number="ruleForm.priority" type="number" class="input-base tabular-nums" />
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div class="sm:col-span-2">
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">公网主机名</label>
              <input v-model="ruleForm.hostname" required placeholder="app.example.com" class="input-base font-mono" />
            </div>
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">路径前缀</label>
              <input v-model="ruleForm.path_prefix" placeholder="/api" class="input-base font-mono" />
            </div>
          </div>

          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">内网目标地址</label>
            <input
              v-model="ruleForm.service_url"
              required
              :placeholder="ruleForm.protocol === 'ssh' ? 'ssh://127.0.0.1:22' : ruleForm.protocol === 'tcp' ? 'tcp://127.0.0.1:3389' : 'http://127.0.0.1:3000'"
              class="input-base font-mono"
            />
          </div>

          <div v-if="ruleForm.protocol === 'tcp' || ruleForm.protocol === 'ssh'" class="rounded-[8px] bg-[#fafafa] border border-[#e5e5e5] p-3.5 space-y-2">
            <div class="flex items-center justify-between gap-2">
              <label class="text-[12.5px] font-medium text-[#1d1d1f]">公网直连端口（可选）</label>
              <span class="text-[11.5px] text-[#737373]">留空则仅走 access tcp 安全代理</span>
            </div>
            <input
              v-model.number="ruleForm.public_port"
              type="number"
              min="0"
              max="65535"
              placeholder="例如：13389（RDP）/ 2222（SSH），0 表示不开启"
              class="input-base font-mono tabular-nums"
            />
            <p class="text-[12px] text-[#737373]">
              填写后可直接连接 <code class="font-mono text-[#1d1d1f]">{{ tunnelHostOnly }}:{{ ruleForm.public_port || '端口' }}</code>，无需在访问端安装客户端。
            </p>
            <p
              v-if="ruleForm.public_port > 0 && (ruleForm.access_mode === 'basic_auth' || ruleForm.access_mode === 'api_key')"
              class="text-[12px] text-[#b45309] bg-[#fef3c7]/60 border border-[#fde68a] rounded-[6px] px-2.5 py-1.5"
            >
              注意：公网直连模式为裸 TCP，不会校验 Basic Auth 或 API Key；直连保护请改用「IP 白名单」或「限流」。
            </p>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">覆写 Host 头（可选）</label>
              <input v-model="ruleForm.host_override" placeholder="localhost:3000" class="input-base font-mono" />
            </div>
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">单 IP 限流 (RPS，0 不限)</label>
              <input v-model.number="ruleForm.rate_limit_rps" type="number" min="0" class="input-base tabular-nums" />
            </div>
          </div>

          <div class="pt-3 border-t border-[#e5e5e5] space-y-3">
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">访问控制策略</label>
              <select v-model="ruleForm.access_mode" class="input-base">
                <option value="none">公开访问</option>
                <option value="basic_auth">Basic Auth 密码保护</option>
                <option value="api_key">API Key 密钥保护</option>
                <option value="ip_allowlist">IP / CIDR 白名单</option>
              </select>
            </div>
            <div v-if="ruleForm.access_mode === 'basic_auth'" class="grid grid-cols-2 gap-3">
              <input v-model="ruleForm.basic_user" placeholder="用户名" class="input-base" />
              <input v-model="ruleForm.basic_pass" type="password" placeholder="密码" class="input-base" />
            </div>
            <div v-if="ruleForm.access_mode === 'api_key'">
              <input v-model="ruleForm.api_key" placeholder="输入自定义 API Key" class="input-base font-mono" />
            </div>
            <div v-if="ruleForm.access_mode === 'ip_allowlist'">
              <textarea v-model="ruleForm.ip_allowlist_text" rows="3" placeholder="每行一个 IP 或 CIDR" class="input-base font-mono"></textarea>
            </div>
          </div>

          <div class="flex items-center gap-5 pt-1">
            <label class="inline-flex items-center gap-2 text-[13px] text-[#595959] cursor-pointer">
              <input v-model="ruleForm.enabled" type="checkbox" />
              <span>启用此路由</span>
            </label>
            <label v-if="ruleForm.protocol === 'https'" class="inline-flex items-center gap-2 text-[13px] text-[#595959] cursor-pointer">
              <input v-model="ruleForm.origin_tls_verify" type="checkbox" />
              <span>校验源站证书</span>
            </label>
          </div>

          <p v-if="ruleFormErr" class="text-[13px] text-[#b42318]">{{ ruleFormErr }}</p>

          <div class="flex justify-end gap-2 pt-3 border-t border-[#e5e5e5]">
            <button type="button" @click="ruleDialogOpen = false" class="btn-secondary">取消</button>
            <button type="submit" class="btn-primary">保存并热推送</button>
          </div>
        </form>
      </div>
    </div>

    <!-- TCP / SSH Helper Modal -->
    <div
      v-if="tcpModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4"
      @click.self="tcpModal = null"
    >
      <div class="w-full max-w-[42rem] bg-white rounded-[10px] border border-[#e5e5e5] shadow-xl overflow-hidden">
        <div class="px-5 py-4 border-b border-[#e5e5e5] flex items-center justify-between">
          <h3 class="text-[15px] font-semibold text-[#1d1d1f]">{{ tcpModal.protocol.toUpperCase() }} 连接命令：{{ tcpModal.hostname }}</h3>
          <button @click="tcpModal = null" class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>
        <div class="p-5 space-y-4">
          <div v-if="tcpModal.directAddr">
            <div class="flex items-center justify-between mb-1.5">
              <span class="text-[12.5px] font-medium text-[#1d1d1f]">方式一：公网直连（无需安装客户端）</span>
              <button @click="copy('direct', tcpModal.directAddr)" class="inline-flex items-center gap-1 text-[12.5px] font-medium text-[#0051c3] cursor-pointer">
                <Check v-if="copiedKey === 'direct'" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copiedKey === 'direct' ? '已复制' : '复制' }}</span>
              </button>
            </div>
            <pre class="font-mono text-[12px] bg-[#eff6ff] text-[#0051c3] border border-[#bfdbfe] rounded-[7px] p-3 overflow-x-auto">{{ tcpModal.directAddr }}</pre>
          </div>
          <div>
            <div class="flex items-center justify-between mb-1.5">
              <span class="text-[12.5px] font-medium text-[#595959]">{{ tcpModal.directAddr ? '方式二：本地代理映射（access tcp）' : '本地端口映射' }}</span>
              <button @click="copy('tcp', tcpModal.cmd)" class="inline-flex items-center gap-1 text-[12.5px] font-medium text-[#0051c3] cursor-pointer">
                <Check v-if="copiedKey === 'tcp'" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copiedKey === 'tcp' ? '已复制' : '复制' }}</span>
              </button>
            </div>
            <pre class="font-mono text-[12px] bg-[#18181b] text-[#f4f4f5] rounded-[7px] p-3 overflow-x-auto whitespace-pre-wrap break-all">{{ tcpModal.cmd }}</pre>
          </div>
          <div v-if="tcpModal.protocol === 'ssh'">
            <div class="flex items-center justify-between mb-1.5">
              <span class="text-[12.5px] font-medium text-[#595959]">OpenSSH ProxyCommand 直连</span>
              <button @click="copy('ssh', tcpModal.sshCmd)" class="inline-flex items-center gap-1 text-[12.5px] font-medium text-[#0051c3] cursor-pointer">
                <Check v-if="copiedKey === 'ssh'" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copiedKey === 'ssh' ? '已复制' : '复制' }}</span>
              </button>
            </div>
            <pre class="font-mono text-[12px] bg-[#18181b] text-[#f4f4f5] rounded-[7px] p-3 overflow-x-auto whitespace-pre-wrap break-all">{{ tcpModal.sshCmd }}</pre>
          </div>
        </div>
      </div>
    </div>

    <CommandModal
      v-if="modalState"
      :title="modalState.title"
      :token="modalState.token"
      :commands="modalState.commands"
      :notice="modalState.notice"
      @go-routes="tab = 'routes'; modalState = null"
      @close="modalState = null"
    />

    <ConfirmModal
      v-if="confirmState"
      :title="confirmState.title"
      :message="confirmState.message"
      :confirm-label="confirmState.confirmLabel"
      :danger="confirmState.danger"
      @confirm="runConfirm"
      @cancel="confirmState = null"
    />
  </div>
</template>

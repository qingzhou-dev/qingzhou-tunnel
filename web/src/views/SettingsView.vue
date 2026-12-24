<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Check, Copy, Database, Download, HardDrive, RefreshCw, ShieldAlert, Trash2 } from 'lucide-vue-next'
import { api, formatBytes } from '@/api'
import type { DBStats, Settings } from '@/types'
import ConfirmModal from '@/components/ConfirmModal.vue'
import { copyToClipboard } from '@/composables/useToast'

const settings = ref<Settings>({
  base_domain: '',
  panel_host: '',
  public_edge_url: '',
  public_tunnel_addr: '',
  acme_email: '',
  tls_mode: 'http',
  default_not_found_msg: '',
})
const tunnelHost = ref('')
const tunnelPort = ref('7844')
const edgeScheme = ref<'http' | 'https'>('http')
const edgePort = ref('8000')
const customEdgeMode = ref(false)
const customEdgeURL = ref('')

const fingerprint = ref('')
const certManaged = ref(true)
const certRotating = ref(false)
const certConfirmOpen = ref(false)
const certMsg = ref('')
const certErr = ref('')

const savedMsg = ref('')
const saveErr = ref('')
const copied = ref(false)

const oldPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const pwMsg = ref('')
const pwErr = ref('')

// Database maintenance & migrations
const dbStats = ref<DBStats | null>(null)
const dbBusy = ref(false)
const dbMsg = ref('')
const dbErr = ref('')
const retentionDays = ref(30)
const cleanMetrics = ref(true)
const cleanAudit = ref(false)
const cleanupConfirmOpen = ref(false)

function splitHostPort(addr: string): { host: string; port: string } {
  const s = (addr || '').trim()
  if (!s) return { host: '', port: '7844' }
  const v6 = s.match(/^\[([^\]]+)\]:(\d+)$/)
  if (v6) return { host: v6[1], port: v6[2] }
  const idx = s.lastIndexOf(':')
  if (idx > 0 && s.indexOf(':') === idx) {
    return { host: s.slice(0, idx), port: s.slice(idx + 1) || '7844' }
  }
  return { host: s, port: '7844' }
}

function joinHostPort(host: string, port: string): string {
  const h = host.trim()
  const p = port.trim() || '7844'
  if (!h) return `:${p}`
  return h.includes(':') ? `[${h}]:${p}` : `${h}:${p}`
}

function buildEdgeURL(scheme: 'http' | 'https', host: string, port: string): string {
  const h = host.trim() || '127.0.0.1'
  const formattedHost = h.includes(':') ? `[${h}]` : h
  const p = port.trim()
  const isDefaultPort = (scheme === 'http' && (p === '' || p === '80')) || (scheme === 'https' && (p === '' || p === '443'))
  return isDefaultPort ? `${scheme}://${formattedHost}` : `${scheme}://${formattedHost}:${p}`
}

const combinedTunnelAddr = computed(() => joinHostPort(tunnelHost.value, tunnelPort.value))
const combinedEdgeURL = computed(() =>
  customEdgeMode.value
    ? customEdgeURL.value.trim().replace(/\/$/, '')
    : buildEdgeURL(edgeScheme.value, tunnelHost.value, edgePort.value),
)

async function load() {
  const [res, db] = await Promise.all([api.getSettings(), api.dbStats()])
  settings.value = res.settings
  const parsed = splitHostPort(res.settings.public_tunnel_addr)
  tunnelHost.value = parsed.host
  tunnelPort.value = parsed.port

  customEdgeURL.value = res.settings.public_edge_url || ''
  customEdgeMode.value = false
  if (res.settings.public_edge_url) {
    try {
      const u = new URL(res.settings.public_edge_url)
      const scheme = u.protocol === 'https:' ? 'https' : 'http'
      const port = u.port || (scheme === 'https' ? '443' : '80')
      const urlHost = u.hostname.replace(/^\[|\]$/g, '')
      if (!parsed.host || urlHost === parsed.host) {
        edgeScheme.value = scheme
        edgePort.value = port
      } else {
        customEdgeMode.value = true
      }
    } catch {
      customEdgeMode.value = true
    }
  }

  fingerprint.value = res.server_fingerprint
  certManaged.value = res.cert_managed
  dbStats.value = db
}

async function refreshDB() {
  dbStats.value = await api.dbStats()
}

async function save() {
  savedMsg.value = ''
  saveErr.value = ''
  settings.value.public_tunnel_addr = combinedTunnelAddr.value
  settings.value.public_edge_url = combinedEdgeURL.value
  try {
    const res = await api.saveSettings(settings.value)
    settings.value = res.settings
    savedMsg.value = '已保存设置'
    setTimeout(() => (savedMsg.value = ''), 2500)
  } catch (e) {
    saveErr.value = e instanceof Error ? e.message : '保存失败'
  }
}

async function rotateCert() {
  certConfirmOpen.value = false
  certRotating.value = true
  certMsg.value = ''
  certErr.value = ''
  try {
    const res = await api.rotateTunnelCert()
    fingerprint.value = res.server_fingerprint
    certMsg.value = '隧道证书已轮换并立即生效，请同步更新客户端启动命令中的指纹'
  } catch (e) {
    certErr.value = e instanceof Error ? e.message : '轮换证书失败'
  } finally {
    certRotating.value = false
  }
}

async function updatePassword() {
  pwMsg.value = ''
  pwErr.value = ''
  if (newPassword.value !== confirmPassword.value) {
    pwErr.value = '两次输入的新密码不一致'
    return
  }
  try {
    await api.changePassword(oldPassword.value, newPassword.value)
    oldPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    pwMsg.value = '密码已更新，其余旧登录会话已自动失效'
  } catch (e) {
    pwErr.value = e instanceof Error ? e.message : '修改失败'
  }
}

async function copyFP() {
  const ok = await copyToClipboard(fingerprint.value, '证书指纹')
  if (!ok) return
  copied.value = true
  setTimeout(() => (copied.value = false), 1500)
}

async function runMigrate() {
  dbBusy.value = true
  dbMsg.value = ''
  dbErr.value = ''
  try {
    const res = await api.dbMigrate()
    dbMsg.value =
      res.applied_count > 0
        ? `自动迁移完成：新应用 ${res.applied_count} 项结构升级，当前版本 v${res.schema_version}`
        : `数据库结构已是最新版本（v${res.schema_version}），无需迁移`
    await refreshDB()
  } catch (e) {
    dbErr.value = e instanceof Error ? e.message : '检查迁移失败'
  } finally {
    dbBusy.value = false
  }
}

async function runVacuum() {
  dbBusy.value = true
  dbMsg.value = ''
  dbErr.value = ''
  try {
    const res = await api.dbVacuum()
    dbMsg.value = `压缩完成：当前体积 ${formatBytes(res.after_bytes)}，回收空间 ${formatBytes(res.reclaimed_bytes)}`
    await refreshDB()
  } catch (e) {
    dbErr.value = e instanceof Error ? e.message : '压缩失败'
  } finally {
    dbBusy.value = false
  }
}

async function runBackup() {
  dbBusy.value = true
  dbMsg.value = ''
  dbErr.value = ''
  try {
    const { blob, filename } = await api.dbBackup()
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
    dbMsg.value = `已导出一致性数据库备份：${filename}`
    await refreshDB()
  } catch (e) {
    dbErr.value = e instanceof Error ? e.message : '备份下载失败'
  } finally {
    dbBusy.value = false
  }
}

async function runCleanup() {
  cleanupConfirmOpen.value = false
  dbBusy.value = true
  dbMsg.value = ''
  dbErr.value = ''
  try {
    const res = await api.dbCleanup(retentionDays.value, cleanMetrics.value, cleanAudit.value)
    dbMsg.value = `清理完成：删除流量指标 ${res.deleted_metrics} 条，审计日志 ${res.deleted_audit_logs} 条`
    await refreshDB()
  } catch (e) {
    dbErr.value = e instanceof Error ? e.message : '清理失败'
  } finally {
    dbBusy.value = false
  }
}

function fmtDate(iso: string) {
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

onMounted(load)
</script>

<template>
  <div class="min-h-screen flex flex-col">
    <header class="sticky top-14 md:top-0 z-10 bg-white border-b border-[#e5e5e5] px-4 sm:px-6 h-14 flex items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <h1 class="text-[15px] font-semibold text-[#1d1d1f]">系统设置</h1>
        <span class="hidden sm:inline text-[13px] text-[#737373]">公网接入、隧道证书指纹、管理员密码与数据库维护</span>
      </div>
    </header>

    <div class="p-4 sm:p-6 max-w-[1440px] w-full mx-auto space-y-6">
    <div class="grid grid-cols-1 xl:grid-cols-12 gap-5 items-start">
      <section class="xl:col-span-7 bg-white border border-[#e5e5e5] rounded-[10px] p-6 space-y-5">
        <h2 class="text-[1.143rem] font-semibold text-[#0f172a]">公网接入信息</h2>

        <form @submit.prevent="save" class="space-y-4">
          <div class="grid grid-cols-1 sm:grid-cols-12 gap-4">
            <div class="sm:col-span-8">
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">公网 IP / 域名</label>
              <input
                v-model="tunnelHost"
                placeholder="127.0.0.1 或 tunnel.example.com"
                class="input-base font-mono"
              />
            </div>
            <div class="sm:col-span-4">
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">隧道接入端口</label>
              <input
                v-model="tunnelPort"
                inputmode="numeric"
                placeholder="7844"
                class="input-base font-mono tabular-nums"
              />
            </div>
          </div>

          <div class="space-y-2">
            <div class="flex items-center justify-between gap-2">
              <label class="block text-[12.5px] font-medium text-[#595959]">
                {{ customEdgeMode ? '自定义边缘地址' : '边缘协议与端口' }}
              </label>
              <button
                type="button"
                @click="customEdgeMode = !customEdgeMode; if (customEdgeMode && !customEdgeURL) customEdgeURL = buildEdgeURL(edgeScheme, tunnelHost, edgePort)"
                class="text-[12.5px] font-medium text-[#0051c3] hover:underline cursor-pointer"
              >
                {{ customEdgeMode ? '切换回跟随公网 IP' : '使用独立边缘域名' }}
              </button>
            </div>

            <div v-if="!customEdgeMode" class="grid grid-cols-1 sm:grid-cols-12 gap-3.5">
              <div class="sm:col-span-6">
                <div
                  role="radiogroup"
                  aria-label="边缘协议"
                  class="grid grid-cols-2 gap-1 p-1 rounded-[7px] bg-[#f4f4f5] border border-[#e5e5e5]"
                >
                  <button
                    type="button"
                    role="radio"
                    :aria-checked="edgeScheme === 'http'"
                    @click="edgeScheme = 'http'; if (edgePort === '443' || !edgePort) edgePort = '80'"
                    class="py-1.5 rounded-[5px] text-[12.5px] font-mono font-medium cursor-pointer ui-transition"
                    :class="edgeScheme === 'http' ? 'bg-white text-[#1d1d1f] shadow-xs' : 'text-[#595959] hover:text-[#1d1d1f]'"
                  >
                    HTTP
                  </button>
                  <button
                    type="button"
                    role="radio"
                    :aria-checked="edgeScheme === 'https'"
                    @click="edgeScheme = 'https'; if (edgePort === '80' || !edgePort) edgePort = '443'"
                    class="py-1.5 rounded-[5px] text-[12.5px] font-mono font-medium cursor-pointer ui-transition"
                    :class="edgeScheme === 'https' ? 'bg-white text-[#1d1d1f] shadow-xs' : 'text-[#595959] hover:text-[#1d1d1f]'"
                  >
                    HTTPS
                  </button>
                </div>
              </div>
              <div class="sm:col-span-6">
                <input
                  v-model="edgePort"
                  inputmode="numeric"
                  :placeholder="edgeScheme === 'https' ? '443' : '80'"
                  aria-label="边缘端口"
                  class="input-base font-mono tabular-nums"
                />
              </div>
            </div>
            <input
              v-else
              v-model="customEdgeURL"
              placeholder="https://edge.example.com"
              class="input-base font-mono"
            />
          </div>

          <div class="rounded-[8px] bg-[#fafafa] border border-[#e5e5e5] p-3 text-[12px] space-y-1 font-mono text-[#595959]">
            <div>客户端隧道连接：<span class="text-[#1d1d1f]">{{ combinedTunnelAddr }}</span></div>
            <div>公网边缘地址：<span class="text-[#1d1d1f]">{{ combinedEdgeURL }}</span></div>
            <div class="font-sans text-[11.5px] text-[#737373] pt-0.5">
              边缘地址用于业务域名外链与 access tcp 命令；客户端下载和一键升级自动复用当前管理后台端口。
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">默认根域名</label>
              <input v-model="settings.base_domain" placeholder="example.com" class="input-base font-mono" />
            </div>
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">证书申请邮箱（ACME）</label>
              <input v-model="settings.acme_email" type="email" placeholder="admin@example.com" class="input-base" />
            </div>
          </div>

          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">默认 404 提示文案（可选）</label>
            <input
              v-model="settings.default_not_found_msg"
              placeholder="留空显示默认英文提示，例如：当前域名未绑定任何隧道服务"
              class="input-base"
            />
          </div>

          <div class="flex items-center gap-3 pt-1">
            <button type="submit" class="btn-primary">保存设置</button>
            <span v-if="savedMsg" class="text-[13px] text-[#15803d]">{{ savedMsg }}</span>
            <span v-if="saveErr" class="text-[13px] text-[#b42318]">{{ saveErr }}</span>
          </div>
        </form>

        <div v-if="fingerprint" class="pt-5 border-t border-[#e5e5e5] space-y-2.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-[12.5px] font-medium text-[#595959]">隧道通信证书指纹（SHA-256 固定校验）</span>
            <div class="flex items-center gap-3">
              <button
                type="button"
                @click="certConfirmOpen = true"
                :disabled="!certManaged || certRotating"
                class="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-[#b45309] hover:underline disabled:opacity-45 cursor-pointer"
                :title="certManaged ? '重新生成隧道 TLS 证书并更新指纹' : '外部指定的证书无法在网页端轮换'"
              >
                <ShieldAlert class="w-3.5 h-3.5" />
                <span>{{ certRotating ? '轮换中...' : '轮换证书' }}</span>
              </button>
              <button
                type="button"
                @click="copyFP"
                class="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-[#0051c3] hover:text-[#003c91] cursor-pointer"
              >
                <Check v-if="copied" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copied ? '已复制' : '复制' }}</span>
              </button>
            </div>
          </div>
          <pre class="font-mono text-[12px] bg-[#fafafa] border border-[#e5e5e5] rounded-[7px] p-3 overflow-x-auto text-[#1d1d1f]">{{ fingerprint }}</pre>
          <p v-if="certMsg" class="text-[12.5px] text-[#15803d]">{{ certMsg }}</p>
          <p v-if="certErr" class="text-[12.5px] text-[#b42318]">{{ certErr }}</p>
        </div>
      </section>

      <section class="xl:col-span-5 cf-card p-6 space-y-4">
        <h2 class="text-[15px] font-semibold text-[#1d1d1f]">修改管理员密码</h2>
        <form @submit.prevent="updatePassword" class="space-y-4">
          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">当前密码</label>
            <input v-model="oldPassword" type="password" required autocomplete="current-password" class="input-base" />
          </div>
          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">新密码（至少 6 位）</label>
            <input v-model="newPassword" type="password" required minlength="6" autocomplete="new-password" class="input-base" />
          </div>
          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">确认新密码</label>
            <input v-model="confirmPassword" type="password" required minlength="6" autocomplete="new-password" class="input-base" />
          </div>
          <p v-if="pwErr" class="text-[13px] text-[#b42318]">{{ pwErr }}</p>
          <p v-if="pwMsg" class="text-[13px] text-[#15803d]">{{ pwMsg }}</p>
          <button type="submit" class="btn-secondary">更新密码</button>
        </form>
      </section>
    </div>

    <!-- Database Maintenance & DDL Auto-Migration Section -->
    <section class="cf-card p-6 space-y-5">
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h2 class="text-[15px] font-semibold text-[#1d1d1f]">数据库维护与结构迁移</h2>
          <p v-if="dbStats" class="text-[13px] text-[#595959] mt-0.5">
            路径：<span class="font-mono">{{ dbStats.path }}</span> · {{ dbStats.journal_mode.toUpperCase() }} · 表结构版本：
            <span class="font-semibold text-[#1d1d1f]">v{{ dbStats.schema_version }}</span>
            <span v-if="dbStats.schema_version === dbStats.latest_schema_version" class="text-[#15803d]">（已最新）</span>
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button @click="runMigrate" :disabled="dbBusy" class="btn-secondary">
            <RefreshCw class="w-3.5 h-3.5" />
            <span>检查结构迁移</span>
          </button>
          <button @click="runVacuum" :disabled="dbBusy" class="btn-secondary">
            <HardDrive class="w-3.5 h-3.5" />
            <span>优化压缩</span>
          </button>
          <button @click="runBackup" :disabled="dbBusy" class="btn-primary">
            <Download class="w-3.5 h-3.5" />
            <span>导出备份</span>
          </button>
        </div>
      </div>

      <div
        v-if="dbStats"
        class="grid grid-cols-2 sm:grid-cols-4 border border-[#e5e5e5] rounded-[8px] divide-y sm:divide-y-0 sm:divide-x divide-[#e5e5e5]"
      >
        <div class="p-4">
          <div class="text-[12.5px] text-[#595959]">主库大小</div>
          <div class="mt-1 text-[20px] font-semibold tabular-nums text-[#1d1d1f]">{{ formatBytes(dbStats.file_size_bytes) }}</div>
        </div>
        <div class="p-4">
          <div class="text-[12.5px] text-[#595959]">WAL 日志</div>
          <div class="mt-1 text-[20px] font-semibold tabular-nums text-[#1d1d1f]">{{ formatBytes(dbStats.wal_size_bytes) }}</div>
        </div>
        <div class="p-4">
          <div class="text-[12.5px] text-[#595959]">数据页 / 空闲页</div>
          <div class="mt-1 text-[20px] font-semibold tabular-nums text-[#1d1d1f]">
            {{ dbStats.page_count }} <span class="text-[13px] font-normal text-[#737373]">/ {{ dbStats.freelist_count }}</span>
          </div>
        </div>
        <div class="p-4">
          <div class="text-[12.5px] text-[#595959]">表结构版本</div>
          <div class="mt-1 text-[20px] font-semibold tabular-nums text-[#1d1d1f]">
            v{{ dbStats.schema_version }} <span class="text-[13px] font-normal text-[#737373]">/ v{{ dbStats.latest_schema_version }}</span>
          </div>
        </div>
      </div>

      <div v-if="dbStats" class="flex flex-wrap gap-x-6 gap-y-2 text-[13px] text-[#595959] tabular-nums">
        <span class="inline-flex items-center gap-1.5">
          <Database class="w-4 h-4 text-[#737373]" />
          用户 <strong class="text-[#1d1d1f]">{{ dbStats.tables.users || 0 }}</strong>
        </span>
        <span>隧道 <strong class="text-[#1d1d1f]">{{ dbStats.tables.tunnels || 0 }}</strong></span>
        <span>路由 <strong class="text-[#1d1d1f]">{{ dbStats.tables.ingress_rules || 0 }}</strong></span>
        <span>流量指标 <strong class="text-[#1d1d1f]">{{ dbStats.tables.traffic_metrics_1m || 0 }}</strong></span>
        <span>审计日志 <strong class="text-[#1d1d1f]">{{ dbStats.tables.audit_logs || 0 }}</strong></span>
      </div>

      <!-- DDL Migration History -->
      <div v-if="dbStats?.migrations?.length" class="border border-[#e5e5e5] rounded-[8px] overflow-hidden">
        <div class="px-4 py-2.5 bg-[#fafafa] border-b border-[#e5e5e5] text-[12.5px] font-medium text-[#595959]">
          DDL 自动升级迁移记录
        </div>
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="text-[12.5px] text-[#737373] border-b border-[#e5e5e5] whitespace-nowrap">
                <th class="py-2.5 px-4 font-medium">版本</th>
                <th class="py-2.5 px-4 font-medium">迁移说明</th>
                <th class="py-2.5 px-4 font-medium">校验摘要</th>
                <th class="py-2.5 px-4 font-medium">应用时间</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#e5e5e5] text-[13px]">
              <tr v-for="m in dbStats.migrations" :key="m.version" class="hover:bg-[#fafafa]">
                <td class="py-2.5 px-4 font-mono font-medium text-[#1d1d1f] whitespace-nowrap">v{{ m.version }}</td>
                <td class="py-2.5 px-4 text-[#1d1d1f]">{{ m.name }}</td>
                <td class="py-2.5 px-4 font-mono text-[12px] text-[#737373] whitespace-nowrap">{{ m.checksum }}</td>
                <td class="py-2.5 px-4 font-mono text-[12px] text-[#595959] tabular-nums whitespace-nowrap">{{ fmtDate(m.applied_at) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="pt-4 border-t border-[#e5e5e5] flex flex-wrap items-center justify-between gap-4">
        <div class="flex flex-wrap items-center gap-4">
          <label class="inline-flex items-center gap-2 text-[13px] text-[#595959] whitespace-nowrap">
            <span>清理早于</span>
            <select v-model.number="retentionDays" class="input-base !w-24 py-1.5">
              <option :value="7">7 天</option>
              <option :value="30">30 天</option>
              <option :value="90">90 天</option>
              <option :value="180">180 天</option>
            </select>
            <span>的历史数据：</span>
          </label>
          <label class="inline-flex items-center gap-2 text-[13px] text-[#595959] cursor-pointer">
            <input v-model="cleanMetrics" type="checkbox" />
            <span>流量指标</span>
          </label>
          <label class="inline-flex items-center gap-2 text-[13px] text-[#595959] cursor-pointer">
            <input v-model="cleanAudit" type="checkbox" />
            <span>审计日志</span>
          </label>
        </div>

        <button
          @click="cleanupConfirmOpen = true"
          :disabled="dbBusy || (!cleanMetrics && !cleanAudit)"
          class="btn-secondary text-[#b42318] border-[#fecdca] hover:bg-[#fef3f2] disabled:opacity-45"
        >
          <Trash2 class="w-3.5 h-3.5" />
          <span>执行清理</span>
        </button>
      </div>

      <p v-if="dbMsg" class="text-[13px] text-[#15803d]">{{ dbMsg }}</p>
      <p v-if="dbErr" class="text-[13px] text-[#b42318]">{{ dbErr }}</p>
    </section>

    <ConfirmModal
      v-if="certConfirmOpen"
      title="轮换隧道通信证书"
      message="确定重新生成隧道 TLS 证书吗？生成后将立即启用新证书与指纹（无需重启服务端），使用旧指纹的客户端在重连或新连接时将无法通过校验，需同步更新客户端指纹。"
      confirm-label="确认轮换"
      danger
      @confirm="rotateCert"
      @cancel="certConfirmOpen = false"
    />

    <ConfirmModal
      v-if="cleanupConfirmOpen"
      title="清理历史数据"
      :message="`确定删除 ${retentionDays} 天前的所选历史数据吗？此操作无法撤销，建议先导出数据库备份。`"
      confirm-label="确认清理"
      danger
      @confirm="runCleanup"
      @cancel="cleanupConfirmOpen = false"
    />
    </div>
  </div>
</template>

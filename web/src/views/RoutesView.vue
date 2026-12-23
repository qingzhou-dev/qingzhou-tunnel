<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Check, Copy, ExternalLink, Globe, Pencil, Plus, Terminal, Trash2, X } from 'lucide-vue-next'
import { api } from '@/api'
import type { Rule, Tunnel } from '@/types'
import ConfirmModal from '@/components/ConfirmModal.vue'

const route = useRoute()
const router = useRouter()

const rules = ref<Rule[]>([])
const tunnels = ref<Tunnel[]>([])
const edgeURL = ref('http://127.0.0.1:8000')
const tunnelHostOnly = ref('127.0.0.1')
const filterTunnel = ref('')
const dialogOpen = ref(false)
const editingId = ref('')
const formErr = ref('')
const tcpModal = ref<{ hostname: string; protocol: string; publicPort: number; directAddr: string; cmd: string; sshCmd: string } | null>(null)
const deleteTarget = ref<Rule | null>(null)
const copied = ref('')

const emptyForm = () => ({
  tunnel_id: '',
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
const form = ref(emptyForm())

const filtered = computed(() =>
  filterTunnel.value ? rules.value.filter((r) => r.tunnel_id === filterTunnel.value) : rules.value,
)

function syncFilterFromRoute() {
  filterTunnel.value = typeof route.query.tunnel_id === 'string' ? route.query.tunnel_id : ''
}

function onFilterChange() {
  router.replace(filterTunnel.value ? { name: 'routes', query: { tunnel_id: filterTunnel.value } } : { name: 'routes' })
}

async function load() {
  const [rr, tr, st] = await Promise.all([api.listRules(), api.listTunnels(), api.getSettings()])
  rules.value = rr.rules
  tunnels.value = tr.tunnels
  if (st.settings.public_edge_url) edgeURL.value = st.settings.public_edge_url
  if (st.settings.public_tunnel_addr) {
    tunnelHostOnly.value = st.settings.public_tunnel_addr.split(':')[0] || '127.0.0.1'
  }
}

const DEFAULT_TARGETS: Record<'http' | 'https' | 'tcp' | 'ssh', string> = {
  http: 'http://127.0.0.1:3000',
  https: 'https://127.0.0.1:8443',
  tcp: 'tcp://127.0.0.1:3389',
  ssh: 'ssh://127.0.0.1:22',
}

function onProtocolChange() {
  const cur = form.value.service_url.trim()
  const isDefault = !cur || Object.values(DEFAULT_TARGETS).includes(cur)
  if (isDefault) {
    form.value.service_url = DEFAULT_TARGETS[form.value.protocol]
  } else if (/^(http|https|tcp|ssh):\/\//i.test(cur)) {
    form.value.service_url = cur.replace(/^(http|https|tcp|ssh):\/\//i, `${form.value.protocol}://`)
  } else {
    form.value.service_url = `${form.value.protocol}://${cur}`
  }
}

function openCreate() {
  editingId.value = ''
  formErr.value = ''
  form.value = emptyForm()
  form.value.tunnel_id = filterTunnel.value || tunnels.value[0]?.id || ''
  dialogOpen.value = true
}

function openEdit(r: Rule) {
  editingId.value = r.id
  formErr.value = ''
  form.value = {
    tunnel_id: r.tunnel_id,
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
  dialogOpen.value = true
}

async function handleSave() {
  formErr.value = ''
  const payload: Partial<Rule> = {
    tunnel_id: form.value.tunnel_id,
    hostname: form.value.hostname.trim(),
    path_prefix: form.value.path_prefix.trim(),
    protocol: form.value.protocol,
    public_port:
      form.value.protocol === 'tcp' || form.value.protocol === 'ssh'
        ? Number(form.value.public_port) || 0
        : 0,
    service_url: form.value.service_url.trim(),
    host_override: form.value.host_override.trim(),
    origin_tls_verify: form.value.origin_tls_verify,
    enabled: form.value.enabled,
    priority: Number(form.value.priority) || 100,
    access: {
      mode: form.value.access_mode,
      basic_user: form.value.basic_user,
      basic_pass: form.value.basic_pass,
      api_key: form.value.api_key,
      ip_allowlist: form.value.ip_allowlist_text.split(/[\n,]/).map((s) => s.trim()).filter(Boolean),
      rate_limit_rps: Number(form.value.rate_limit_rps) || 0,
    },
  }
  try {
    if (editingId.value) await api.updateRule(editingId.value, payload)
    else await api.createRule(payload)
    dialogOpen.value = false
    await load()
  } catch (e) {
    formErr.value = e instanceof Error ? e.message : '保存失败'
  }
}

async function toggleEnabled(r: Rule) {
  await api.updateRule(r.id, { ...r, enabled: !r.enabled })
  await load()
}

async function confirmDelete() {
  if (!deleteTarget.value) return
  const target = deleteTarget.value
  deleteTarget.value = null
  await api.deleteRule(target.id)
  await load()
}

function openTCPHelper(r: Rule) {
  const keyArg = r.access.mode === 'api_key' && r.access.api_key ? ` --api-key ${r.access.api_key}` : ''
  const cmd = `qingzhou-agent access tcp --edge ${edgeURL.value} --hostname ${r.hostname} --listen 127.0.0.1:13389${keyArg}`
  const sshCmd = `ssh -o ProxyCommand="qingzhou-agent access tcp --edge ${edgeURL.value} --hostname ${r.hostname} --stdio${keyArg}" user@${r.hostname}`
  const directAddr = r.public_port ? `${tunnelHostOnly.value}:${r.public_port}` : ''
  tcpModal.value = { hostname: r.hostname, protocol: r.protocol, publicPort: r.public_port || 0, directAddr, cmd, sshCmd }
}

function externalHref(r: Rule): string | null {
  if (r.protocol === 'tcp' || r.protocol === 'ssh' || r.hostname.startsWith('*.')) return null
  const scheme = edgeURL.value?.startsWith('https://') ? 'https' : 'http'
  return `${scheme}://${r.hostname}${r.path_prefix || ''}`
}

async function copyText(k: string, text: string) {
  await navigator.clipboard.writeText(text)
  copied.value = k
  setTimeout(() => {
    if (copied.value === k) copied.value = ''
  }, 1500)
}

function protocolBadge(p: string) {
  switch (p) {
    case 'ssh': return 'SSH 隧道'
    case 'tcp': return 'TCP 转发'
    case 'https': return 'HTTPS 应用'
    default: return '已发布的应用程序'
  }
}

function accessLabel(mode: string) {
  switch (mode) {
    case 'basic_auth': return 'Basic 密码'
    case 'api_key': return 'API Key'
    case 'ip_allowlist': return 'IP 白名单'
    default: return '公开'
  }
}

watch(() => route.query.tunnel_id, syncFilterFromRoute)
onMounted(() => {
  syncFilterFromRoute()
  load()
})
</script>

<template>
  <div class="min-h-screen flex flex-col">
    <header class="sticky top-14 md:top-0 z-10 bg-white border-b border-[#e5e5e5] px-4 sm:px-6 h-14 flex items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <h1 class="text-[15px] font-semibold text-[#1d1d1f]">路由</h1>
        <span class="hidden sm:inline text-[13px] text-[#737373]">全部隧道的公网域名与内网服务映射</span>
      </div>
      <div class="flex items-center gap-2">
        <select v-model="filterTunnel" @change="onFilterChange" aria-label="按隧道筛选" class="input-base !w-44 py-1.5">
          <option value="">全部隧道</option>
          <option v-for="t in tunnels" :key="t.id" :value="t.id">{{ t.name }}</option>
        </select>
        <button @click="openCreate" :disabled="!tunnels.length" class="btn-primary whitespace-nowrap">
          <Plus class="w-4 h-4" />
          <span>添加路由</span>
        </button>
      </div>
    </header>

    <div class="p-4 sm:p-6 max-w-[1440px] w-full mx-auto">
      <section class="cf-card overflow-hidden">
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="bg-[#fafafa] text-[12.5px] text-[#595959] border-b border-[#e5e5e5] whitespace-nowrap">
                <th class="py-3 px-5 font-medium">主机名与路径</th>
                <th class="py-3 px-4 font-medium">类型</th>
                <th class="py-3 px-4 font-medium">内网目标</th>
                <th class="py-3 px-4 font-medium">所属隧道</th>
                <th class="py-3 px-4 font-medium">访问控制</th>
                <th class="py-3 px-4 font-medium">状态</th>
                <th class="py-3 px-5 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#e5e5e5] text-[13.5px]">
              <tr v-if="!filtered.length">
                <td colspan="7" class="py-14 text-center text-[#737373]">
                  {{ tunnels.length ? '当前筛选下暂无路由规则。' : '请先在 Tunnels 页面创建隧道。' }}
                </td>
              </tr>
              <tr v-for="r in filtered" :key="r.id" class="hover:bg-[#fafafa] ui-transition">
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
                <td class="py-3.5 px-4 whitespace-nowrap">
                  <router-link :to="`/tunnels/${r.tunnel_id}`" class="text-[#0051c3] font-medium hover:underline">
                    {{ r.tunnel_name }}
                  </router-link>
                </td>
                <td class="py-3.5 px-4 text-[13px] text-[#595959] whitespace-nowrap">
                  {{ accessLabel(r.access.mode) }}
                  <span v-if="r.access.rate_limit_rps" class="text-[#737373]">· {{ r.access.rate_limit_rps }} rps</span>
                </td>
                <td class="py-3.5 px-4 whitespace-nowrap">
                  <button
                    type="button"
                    role="switch"
                    :aria-checked="r.enabled"
                    @click="toggleEnabled(r)"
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
                      title="连接命令"
                    >
                      <Terminal class="w-4 h-4" />
                    </button>
                    <button
                      @click="openEdit(r)"
                      class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f] cursor-pointer"
                      title="编辑"
                    >
                      <Pencil class="w-4 h-4" />
                    </button>
                    <button
                      @click="deleteTarget = r"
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

    <!-- Rule Modal -->
    <div v-if="dialogOpen" class="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4" @click.self="dialogOpen = false">
      <div class="w-full max-w-[36rem] bg-white rounded-[10px] border border-[#e5e5e5] shadow-xl overflow-hidden max-h-[90vh] flex flex-col">
        <div class="px-5 py-4 border-b border-[#e5e5e5] flex items-center justify-between shrink-0">
          <h3 class="text-[15px] font-semibold text-[#1d1d1f]">{{ editingId ? '编辑路由' : '添加路由' }}</h3>
          <button @click="dialogOpen = false" class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>

        <form @submit.prevent="handleSave" class="p-5 space-y-4 overflow-y-auto">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">所属隧道</label>
              <select v-model="form.tunnel_id" required class="input-base">
                <option v-for="t in tunnels" :key="t.id" :value="t.id">{{ t.name }}</option>
              </select>
            </div>
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">协议类型</label>
              <select v-model="form.protocol" @change="onProtocolChange" class="input-base">
                <option value="http">网页服务 (HTTP / WebSocket)</option>
                <option value="https">加密源站 (HTTPS)</option>
                <option value="tcp">通用端口穿透 (TCP)</option>
                <option value="ssh">远程终端穿透 (SSH)</option>
              </select>
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div class="sm:col-span-2">
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">公网主机名</label>
              <input v-model="form.hostname" required placeholder="app.example.com" class="input-base font-mono" />
            </div>
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">路径前缀</label>
              <input v-model="form.path_prefix" placeholder="/api" class="input-base font-mono" />
            </div>
          </div>

          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">内网目标地址</label>
            <input v-model="form.service_url" required class="input-base font-mono" :placeholder="form.protocol === 'ssh' ? 'ssh://127.0.0.1:22' : form.protocol === 'tcp' ? 'tcp://127.0.0.1:3389' : 'http://127.0.0.1:3000'" />
          </div>

          <div v-if="form.protocol === 'tcp' || form.protocol === 'ssh'" class="rounded-[8px] bg-[#fafafa] border border-[#e5e5e5] p-3.5 space-y-2">
            <div class="flex items-center justify-between gap-2">
              <label class="text-[12.5px] font-medium text-[#1d1d1f]">公网直连端口（可选）</label>
              <span class="text-[11.5px] text-[#737373]">留空则仅走 access tcp 安全代理</span>
            </div>
            <input
              v-model.number="form.public_port"
              type="number"
              min="0"
              max="65535"
              placeholder="例如：13389（RDP）/ 2222（SSH），0 表示不开启"
              class="input-base font-mono tabular-nums"
            />
            <p class="text-[12px] text-[#737373]">
              填写后可直接连接 <code class="font-mono text-[#1d1d1f]">{{ tunnelHostOnly }}:{{ form.public_port || '端口' }}</code>，无需在访问端安装客户端。
            </p>
            <p
              v-if="form.public_port > 0 && (form.access_mode === 'basic_auth' || form.access_mode === 'api_key')"
              class="text-[12px] text-[#b45309] bg-[#fef3c7]/60 border border-[#fde68a] rounded-[6px] px-2.5 py-1.5"
            >
              注意：公网直连模式为裸 TCP，不会校验 Basic Auth 或 API Key；直连保护请改用「IP 白名单」或「限流」。
            </p>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">覆写 Host 头（可选）</label>
              <input v-model="form.host_override" placeholder="localhost:3000" class="input-base font-mono" />
            </div>
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">单 IP 限流 (RPS，0 不限)</label>
              <input v-model.number="form.rate_limit_rps" type="number" min="0" class="input-base tabular-nums" />
            </div>
          </div>

          <div class="pt-3 border-t border-[#e5e5e5] space-y-3">
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1">访问控制策略</label>
              <select v-model="form.access_mode" class="input-base">
                <option value="none">公开访问</option>
                <option value="basic_auth">Basic Auth 密码保护</option>
                <option value="api_key">API Key 密钥保护</option>
                <option value="ip_allowlist">IP / CIDR 白名单</option>
              </select>
            </div>
            <div v-if="form.access_mode === 'basic_auth'" class="grid grid-cols-2 gap-3">
              <input v-model="form.basic_user" placeholder="用户名" class="input-base" />
              <input v-model="form.basic_pass" type="password" placeholder="密码" class="input-base" />
            </div>
            <div v-if="form.access_mode === 'api_key'">
              <input v-model="form.api_key" placeholder="输入自定义 API Key" class="input-base font-mono" />
            </div>
            <div v-if="form.access_mode === 'ip_allowlist'">
              <textarea v-model="form.ip_allowlist_text" rows="3" placeholder="每行一个 IP 或 CIDR" class="input-base font-mono"></textarea>
            </div>
          </div>

          <div class="flex items-center gap-5 pt-1">
            <label class="inline-flex items-center gap-2 text-[13px] text-[#595959] cursor-pointer">
              <input v-model="form.enabled" type="checkbox" />
              <span>启用此路由</span>
            </label>
            <label v-if="form.protocol === 'https'" class="inline-flex items-center gap-2 text-[13px] text-[#595959] cursor-pointer">
              <input v-model="form.origin_tls_verify" type="checkbox" />
              <span>校验源站证书</span>
            </label>
          </div>

          <p v-if="formErr" class="text-[13px] text-[#b42318]">{{ formErr }}</p>

          <div class="flex justify-end gap-2 pt-3 border-t border-[#e5e5e5]">
            <button type="button" @click="dialogOpen = false" class="btn-secondary">取消</button>
            <button type="submit" class="btn-primary">保存并热推送</button>
          </div>
        </form>
      </div>
    </div>

    <!-- TCP / SSH Helper Modal -->
    <div v-if="tcpModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4" @click.self="tcpModal = null">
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
              <button @click="copyText('direct', tcpModal.directAddr)" class="inline-flex items-center gap-1 text-[12.5px] font-medium text-[#0051c3] cursor-pointer">
                <Check v-if="copied === 'direct'" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copied === 'direct' ? '已复制' : '复制' }}</span>
              </button>
            </div>
            <pre class="font-mono text-[12px] bg-[#eff6ff] text-[#0051c3] border border-[#bfdbfe] rounded-[7px] p-3 overflow-x-auto">{{ tcpModal.directAddr }}</pre>
          </div>
          <div>
            <div class="flex items-center justify-between mb-1.5">
              <span class="text-[12.5px] font-medium text-[#595959]">{{ tcpModal.directAddr ? '方式二：本地代理映射（access tcp）' : '本地端口映射' }}</span>
              <button @click="copyText('tcp', tcpModal.cmd)" class="inline-flex items-center gap-1 text-[12.5px] font-medium text-[#0051c3] cursor-pointer">
                <Check v-if="copied === 'tcp'" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copied === 'tcp' ? '已复制' : '复制' }}</span>
              </button>
            </div>
            <pre class="font-mono text-[12px] bg-[#18181b] text-[#f4f4f5] rounded-[7px] p-3 overflow-x-auto whitespace-pre-wrap break-all">{{ tcpModal.cmd }}</pre>
          </div>
          <div v-if="tcpModal.protocol === 'ssh'">
            <div class="flex items-center justify-between mb-1.5">
              <span class="text-[12.5px] font-medium text-[#595959]">OpenSSH 代理直连命令</span>
              <button @click="copyText('ssh', tcpModal.sshCmd)" class="inline-flex items-center gap-1 text-[12.5px] font-medium text-[#0051c3] cursor-pointer">
                <Check v-if="copied === 'ssh'" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copied === 'ssh' ? '已复制' : '复制' }}</span>
              </button>
            </div>
            <pre class="font-mono text-[12px] bg-[#18181b] text-[#f4f4f5] rounded-[7px] p-3 overflow-x-auto whitespace-pre-wrap break-all">{{ tcpModal.sshCmd }}</pre>
          </div>
        </div>
      </div>
    </div>

    <ConfirmModal
      v-if="deleteTarget"
      title="删除路由"
      :message="`确定删除路由 ${deleteTarget.hostname}${deleteTarget.path_prefix} 吗？`"
      confirm-label="删除路由"
      danger
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />
  </div>
</template>

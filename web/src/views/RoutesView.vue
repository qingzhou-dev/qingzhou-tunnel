<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Check, Copy, Pencil, Plus, Terminal, Trash2, X } from 'lucide-vue-next'
import { api } from '@/api'
import type { Rule, Tunnel } from '@/types'

const rules = ref<Rule[]>([])
const tunnels = ref<Tunnel[]>([])
const edgeURL = ref('http://127.0.0.1:8000')
const filterTunnel = ref('')
const dialogOpen = ref(false)
const editingId = ref('')
const formErr = ref('')
const tcpModal = ref<{ hostname: string; protocol: string; cmd: string; sshCmd: string } | null>(null)
const copied = ref('')

const emptyForm = () => ({
  tunnel_id: '',
  hostname: '',
  path_prefix: '',
  protocol: 'http' as 'http' | 'https' | 'tcp' | 'ssh',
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

async function load() {
  const [rr, tr, st] = await Promise.all([api.listRules(), api.listTunnels(), api.getSettings()])
  rules.value = rr.rules
  tunnels.value = tr.tunnels
  if (st.settings.public_edge_url) edgeURL.value = st.settings.public_edge_url
}

function openCreate() {
  editingId.value = ''
  formErr.value = ''
  form.value = emptyForm()
  if (tunnels.value.length) form.value.tunnel_id = tunnels.value[0].id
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
      ip_allowlist: form.value.ip_allowlist_text
        .split(/[\n,]/)
        .map((s) => s.trim())
        .filter(Boolean),
      rate_limit_rps: Number(form.value.rate_limit_rps) || 0,
    },
  }
  try {
    if (editingId.value) {
      await api.updateRule(editingId.value, payload)
    } else {
      await api.createRule(payload)
    }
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

async function handleDelete(r: Rule) {
  if (!confirm(`确定删除路由 ${r.hostname}${r.path_prefix} 吗？`)) return
  await api.deleteRule(r.id)
  await load()
}

function openTCPHelper(r: Rule) {
  const keyArg = r.access.mode === 'api_key' && r.access.api_key ? ` --api-key ${r.access.api_key}` : ''
  const cmd = `qingzhou-agent access tcp --edge ${edgeURL.value} --hostname ${r.hostname} --listen 127.0.0.1:2222${keyArg}`
  const sshCmd = `ssh -o ProxyCommand="qingzhou-agent access tcp --edge ${edgeURL.value} --hostname ${r.hostname} --stdio${keyArg}" user@${r.hostname}`
  tcpModal.value = { hostname: r.hostname, protocol: r.protocol, cmd, sshCmd }
}

async function copyText(k: string, text: string) {
  await navigator.clipboard.writeText(text)
  copied.value = k
  setTimeout(() => {
    if (copied.value === k) copied.value = ''
  }, 1500)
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

onMounted(load)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 class="text-[24px] font-semibold tracking-tight text-[#111827]">域名与路由</h1>
        <p class="text-[14px] text-[#526072] mt-1">支持 HTTP/HTTPS/WebSocket 与 TCP/SSH 穿透，保存后实时下发至在线 Agent</p>
      </div>
      <div class="flex items-center gap-2.5">
        <select v-model="filterTunnel" class="input-base w-44">
          <option value="">全部隧道</option>
          <option v-for="t in tunnels" :key="t.id" :value="t.id">{{ t.name }}</option>
        </select>
        <button @click="openCreate" :disabled="!tunnels.length" class="btn-primary whitespace-nowrap">
          <Plus class="w-4 h-4" />
          <span>添加路由</span>
        </button>
      </div>
    </div>

    <section class="bg-white border border-[#e2e6ec] rounded-xl overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="bg-[#f6f7f9] text-[13px] text-[#526072] border-b border-[#e2e6ec]">
              <th class="py-3 px-5 font-medium">公网主机名 / 路径</th>
              <th class="py-3 px-4 font-medium">协议</th>
              <th class="py-3 px-4 font-medium">内网目标</th>
              <th class="py-3 px-4 font-medium">所属隧道</th>
              <th class="py-3 px-4 font-medium">访问控制</th>
              <th class="py-3 px-4 font-medium">状态</th>
              <th class="py-3 px-5 font-medium text-right">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e2e6ec] text-[14px]">
            <tr v-if="!filtered.length">
              <td colspan="7" class="py-12 text-center text-[#707e91]">
                {{ tunnels.length ? '暂无路由规则，点击右上角「添加路由」开始暴露内网服务。' : '请先创建一条隧道。' }}
              </td>
            </tr>
            <tr v-for="r in filtered" :key="r.id" class="hover:bg-[#f6f7f9]/60">
              <td class="py-3.5 px-5">
                <div class="font-mono text-[13px] font-medium text-[#111827]">
                  {{ r.hostname }}<span v-if="r.path_prefix" class="text-[#707e91]">{{ r.path_prefix }}</span>
                </div>
              </td>
              <td class="py-3.5 px-4">
                <span class="font-mono text-[12px] uppercase text-[#526072]">{{ r.protocol }}</span>
              </td>
              <td class="py-3.5 px-4 font-mono text-[12px] text-[#526072]">{{ r.service_url }}</td>
              <td class="py-3.5 px-4 text-[#111827]">{{ r.tunnel_name }}</td>
              <td class="py-3.5 px-4 text-[13px] text-[#526072]">
                {{ accessLabel(r.access.mode) }}
                <span v-if="r.access.rate_limit_rps" class="text-[#707e91]">· {{ r.access.rate_limit_rps }} rps</span>
              </td>
              <td class="py-3.5 px-4">
                <button
                  @click="toggleEnabled(r)"
                  class="inline-flex items-center px-2 py-0.5 rounded text-[12px] font-medium cursor-pointer"
                  :class="r.enabled ? 'bg-[#ecfdf5] text-[#0d7a4e]' : 'bg-[#f0f2f5] text-[#526072]'"
                >
                  {{ r.enabled ? '启用' : '停用' }}
                </button>
              </td>
              <td class="py-3.5 px-5 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1">
                  <button
                    v-if="r.protocol === 'tcp' || r.protocol === 'ssh'"
                    @click="openTCPHelper(r)"
                    class="p-1.5 rounded-lg text-[#0f52ba] hover:bg-[#eef4ff] cursor-pointer"
                    title="查看客户端连接命令"
                  >
                    <Terminal class="w-4 h-4" />
                  </button>
                  <button
                    @click="openEdit(r)"
                    class="p-1.5 rounded-lg text-[#526072] hover:bg-[#f0f2f5] hover:text-[#111827] cursor-pointer"
                    title="编辑"
                  >
                    <Pencil class="w-4 h-4" />
                  </button>
                  <button
                    @click="handleDelete(r)"
                    class="p-1.5 rounded-lg text-[#526072] hover:bg-[#fef3f2] hover:text-[#b42318] cursor-pointer"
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

    <!-- Rule Modal -->
    <div v-if="dialogOpen" class="fixed inset-0 z-50 flex items-center justify-center bg-black/35 p-4" @click.self="dialogOpen = false">
      <div class="w-full max-w-xl bg-white rounded-xl border border-[#e2e6ec] shadow-xl overflow-hidden max-h-[90vh] flex flex-col">
        <div class="px-6 py-4 border-b border-[#e2e6ec] flex items-center justify-between shrink-0">
          <h3 class="text-[16px] font-semibold text-[#111827]">{{ editingId ? '编辑路由' : '添加路由' }}</h3>
          <button @click="dialogOpen = false" class="p-1.5 rounded-lg text-[#526072] hover:bg-[#f0f2f5] cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>

        <form @submit.prevent="handleSave" class="p-6 space-y-4 overflow-y-auto">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label class="block text-[13px] font-medium text-[#526072] mb-1.5">所属隧道</label>
              <select v-model="form.tunnel_id" required class="input-base">
                <option v-for="t in tunnels" :key="t.id" :value="t.id">{{ t.name }}</option>
              </select>
            </div>
            <div>
              <label class="block text-[13px] font-medium text-[#526072] mb-1.5">协议类型</label>
              <select v-model="form.protocol" class="input-base">
                <option value="http">HTTP / WebSocket</option>
                <option value="https">HTTPS 源站</option>
                <option value="tcp">TCP 穿透</option>
                <option value="ssh">SSH 穿透</option>
              </select>
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div class="sm:col-span-2">
              <label class="block text-[13px] font-medium text-[#526072] mb-1.5">公网主机名</label>
              <input v-model="form.hostname" required placeholder="app.example.com 或 *.example.com" class="input-base font-mono" />
            </div>
            <div>
              <label class="block text-[13px] font-medium text-[#526072] mb-1.5">路径前缀</label>
              <input v-model="form.path_prefix" placeholder="/api" class="input-base font-mono" />
            </div>
          </div>

          <div>
            <label class="block text-[13px] font-medium text-[#526072] mb-1.5">内网目标地址</label>
            <input
              v-model="form.service_url"
              required
              :placeholder="form.protocol === 'ssh' ? 'ssh://127.0.0.1:22' : form.protocol === 'tcp' ? 'tcp://127.0.0.1:5432' : 'http://127.0.0.1:3000'"
              class="input-base font-mono"
            />
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label class="block text-[13px] font-medium text-[#526072] mb-1.5">覆写 Host 头（可选）</label>
              <input v-model="form.host_override" placeholder="localhost:3000" class="input-base font-mono" />
            </div>
            <div>
              <label class="block text-[13px] font-medium text-[#526072] mb-1.5">单 IP 限流 (RPS，0 不限)</label>
              <input v-model.number="form.rate_limit_rps" type="number" min="0" step="1" class="input-base tabular-nums" />
            </div>
          </div>

          <div class="pt-3 border-t border-[#e2e6ec] space-y-3">
            <div>
              <label class="block text-[13px] font-medium text-[#526072] mb-1.5">访问控制策略</label>
              <select v-model="form.access_mode" class="input-base">
                <option value="none">公开访问（无额外鉴权）</option>
                <option value="basic_auth">Basic Auth 密码保护</option>
                <option value="api_key">API Key（Header / Bearer / 参数）</option>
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
              <textarea
                v-model="form.ip_allowlist_text"
                rows="3"
                placeholder="每行一个 IP 或 CIDR，例如：&#10;127.0.0.1&#10;10.0.0.0/8"
                class="input-base font-mono"
              ></textarea>
            </div>
          </div>

          <div class="flex items-center gap-6 pt-1">
            <label class="inline-flex items-center gap-2 text-[13px] text-[#526072] cursor-pointer">
              <input v-model="form.enabled" type="checkbox" class="rounded" />
              <span>启用此路由</span>
            </label>
            <label v-if="form.protocol === 'https'" class="inline-flex items-center gap-2 text-[13px] text-[#526072] cursor-pointer">
              <input v-model="form.origin_tls_verify" type="checkbox" class="rounded" />
              <span>校验证书（关闭可对接自签源站）</span>
            </label>
          </div>

          <p v-if="formErr" class="text-[13px] text-[#b42318]">{{ formErr }}</p>

          <div class="flex justify-end gap-2 pt-3 border-t border-[#e2e6ec]">
            <button type="button" @click="dialogOpen = false" class="btn-secondary">取消</button>
            <button type="submit" class="btn-primary">保存并热推</button>
          </div>
        </form>
      </div>
    </div>

    <!-- TCP / SSH Helper Modal -->
    <div v-if="tcpModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/35 p-4" @click.self="tcpModal = null">
      <div class="w-full max-w-2xl bg-white rounded-xl border border-[#e2e6ec] shadow-xl overflow-hidden">
        <div class="px-6 py-4 border-b border-[#e2e6ec] flex items-center justify-between">
          <h3 class="text-[16px] font-semibold text-[#111827]">{{ tcpModal.protocol.toUpperCase() }} 连接命令 — {{ tcpModal.hostname }}</h3>
          <button @click="tcpModal = null" class="p-1.5 rounded-lg text-[#526072] hover:bg-[#f0f2f5] cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>
        <div class="p-6 space-y-5">
          <div>
            <div class="flex items-center justify-between mb-1.5">
              <span class="text-[13px] font-medium text-[#526072]">本地端口映射</span>
              <button @click="copyText('tcp', tcpModal.cmd)" class="inline-flex items-center gap-1 text-[13px] font-medium text-[#0f52ba] cursor-pointer">
                <Check v-if="copied === 'tcp'" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copied === 'tcp' ? '已复制' : '复制' }}</span>
              </button>
            </div>
            <pre class="font-mono text-[12px] bg-[#111827] text-[#f3f4f6] rounded-lg p-3.5 overflow-x-auto whitespace-pre-wrap break-all">{{ tcpModal.cmd }}</pre>
          </div>
          <div v-if="tcpModal.protocol === 'ssh'">
            <div class="flex items-center justify-between mb-1.5">
              <span class="text-[13px] font-medium text-[#526072]">OpenSSH 直连（ProxyCommand）</span>
              <button @click="copyText('ssh', tcpModal.sshCmd)" class="inline-flex items-center gap-1 text-[13px] font-medium text-[#0f52ba] cursor-pointer">
                <Check v-if="copied === 'ssh'" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copied === 'ssh' ? '已复制' : '复制' }}</span>
              </button>
            </div>
            <pre class="font-mono text-[12px] bg-[#111827] text-[#f3f4f6] rounded-lg p-3.5 overflow-x-auto whitespace-pre-wrap break-all">{{ tcpModal.sshCmd }}</pre>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

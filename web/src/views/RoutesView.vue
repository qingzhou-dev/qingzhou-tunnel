<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Check, Copy, ExternalLink, Globe, Pencil, Plus, Terminal, Trash2, X } from 'lucide-vue-next'
import { api } from '@/api'
import type { Rule, Tunnel } from '@/types'
import RuleModal from '@/components/RuleModal.vue'
import ConfirmModal from '@/components/ConfirmModal.vue'
import { copyToClipboard } from '@/composables/useToast'

const route = useRoute()
const router = useRouter()

const rules = ref<Rule[]>([])
const tunnels = ref<Tunnel[]>([])
const edgeURL = ref('http://127.0.0.1:8000')
const tunnelHostOnly = ref('127.0.0.1')
const filterTunnel = ref('')
const dialogOpen = ref(false)
const editingRule = ref<Rule | null>(null)
const formErr = ref('')
const tcpModal = ref<{ hostname: string; protocol: string; publicPort: number; directAddr: string; cmd: string; sshCmd: string } | null>(null)
const deleteTarget = ref<Rule | null>(null)
const copied = ref('')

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

function openCreate() {
  editingRule.value = null
  formErr.value = ''
  dialogOpen.value = true
}

function openEdit(r: Rule) {
  editingRule.value = r
  formErr.value = ''
  dialogOpen.value = true
}

async function handleSave(payload: Partial<Rule>) {
  formErr.value = ''
  try {
    if (editingRule.value) await api.updateRule(editingRule.value.id, payload)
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
  const label = k.startsWith('port-') || k === 'direct' ? '直连地址' : '连接命令'
  const ok = await copyToClipboard(text, label)
  if (!ok) return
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
                  <button
                    v-if="r.public_port"
                    type="button"
                    @click="copyText(`port-${r.id}`, `${tunnelHostOnly}:${r.public_port}`)"
                    class="ml-1.5 inline-flex items-center gap-1 px-2 py-0.5 rounded-full font-mono text-[11.5px] font-medium cursor-pointer ui-transition"
                    :class="r.listen_error ? 'bg-[#fef3f2] text-[#b42318]' : 'bg-[#eff6ff] text-[#0051c3] hover:bg-[#dbeafe]'"
                    :title="r.listen_error || `点击复制直连地址 ${tunnelHostOnly}:${r.public_port}`"
                  >
                    <Check v-if="copied === `port-${r.id}`" class="w-3 h-3" />
                    <span>{{
                      r.listen_error
                        ? `端口异常 :${r.public_port}`
                        : copied === `port-${r.id}`
                          ? '已复制'
                          : `直连 :${r.public_port}`
                    }}</span>
                  </button>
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

    <RuleModal
      :open="dialogOpen"
      :editing-rule="editingRule"
      :tunnels="tunnels"
      :tunnel-host-only="tunnelHostOnly"
      :error-msg="formErr"
      @close="dialogOpen = false"
      @save="handleSave"
    />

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

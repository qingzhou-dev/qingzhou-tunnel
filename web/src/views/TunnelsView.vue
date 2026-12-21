<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowUpRight, Check, Copy, Download, Plus, RefreshCw, Route as RouteIcon, Trash2, Unplug, X } from 'lucide-vue-next'
import { api, formatBytes, formatRelative } from '@/api'
import type { AgentCommands, AgentPlatformStatus, Tunnel } from '@/types'
import CommandModal from '@/components/CommandModal.vue'
import ConfirmModal from '@/components/ConfirmModal.vue'

const router = useRouter()
const tunnels = ref<Tunnel[]>([])
const loading = ref(false)
const createOpen = ref(false)
const downloadOpen = ref(false)
const downloadEdgeURL = ref('http://127.0.0.1:8000')
const downloadPlatforms = ref<AgentPlatformStatus[]>([])
const copiedPlatform = ref('')

const formName = ref('')
const formDesc = ref('')
const formErr = ref('')

const modalState = ref<{ tunnelId: string; title: string; token: string; commands: AgentCommands } | null>(null)
const confirmState = ref<{
  title: string
  message: string
  confirmLabel: string
  danger: boolean
  action: () => Promise<void>
} | null>(null)

let timer: number | undefined

async function load() {
  loading.value = true
  try {
    const res = await api.listTunnels()
    tunnels.value = res.tunnels
  } finally {
    loading.value = false
  }
}

async function openDownloadModal() {
  downloadOpen.value = true
  const res = await api.agentDownloads()
  downloadEdgeURL.value = res.edge_url
  downloadPlatforms.value = res.platforms
}

function platformCommand(p: AgentPlatformStatus): string {
  const url = `${downloadEdgeURL.value}${p.download_path}`
  if (p.goos === 'windows') {
    return `Invoke-WebRequest -Uri "${url}" -OutFile "qingzhou-agent.exe"`
  }
  return `curl -fL "${url}" -o qingzhou-agent && chmod +x qingzhou-agent`
}

function platformLabelCN(p: AgentPlatformStatus): string {
  switch (p.id) {
    case 'linux-amd64':
      return 'Linux 系统（64位 x86_64）'
    case 'linux-arm64':
      return 'Linux 系统（ARM64 架构）'
    case 'darwin-arm64':
      return '苹果 macOS（Apple 芯片）'
    case 'darwin-amd64':
      return '苹果 macOS（Intel 芯片）'
    case 'windows-amd64.exe':
      return 'Windows 系统（64位）'
    default:
      return p.label
  }
}

function transportLabel(mode: string) {
  switch (mode) {
    case 'quic':
      return 'QUIC (UDP)'
    case 'tls-yamux':
      return 'TLS 多路复用 (TCP)'
    default:
      return mode || '-'
  }
}

async function copyDownloadCmd(p: AgentPlatformStatus) {
  await navigator.clipboard.writeText(platformCommand(p))
  copiedPlatform.value = p.id
  setTimeout(() => {
    if (copiedPlatform.value === p.id) copiedPlatform.value = ''
  }, 1600)
}

async function handleCreate() {
  formErr.value = ''
  if (!formName.value.trim()) {
    formErr.value = '请输入隧道名称'
    return
  }
  try {
    const res = await api.createTunnel(formName.value, formDesc.value)
    createOpen.value = false
    formName.value = ''
    formDesc.value = ''
    modalState.value = {
      tunnelId: res.tunnel.id,
      title: `隧道「${res.tunnel.name}」已创建`,
      token: res.token,
      commands: res.commands,
    }
    await load()
  } catch (e) {
    formErr.value = e instanceof Error ? e.message : '创建失败'
  }
}

function askRotate(t: Tunnel) {
  confirmState.value = {
    title: '轮换隧道密钥',
    message: `确定轮换「${t.name}」的连接密钥吗？旧密钥将立即失效，当前在线客户端会立刻断开连接。`,
    confirmLabel: '确认轮换',
    danger: false,
    action: async () => {
      const res = await api.rotateToken(t.id)
      modalState.value = {
        tunnelId: t.id,
        title: `「${t.name}」的新连接密钥`,
        token: res.token,
        commands: res.commands,
      }
      await load()
    },
  }
}

async function handleKick(t: Tunnel) {
  await api.kickTunnel(t.id)
  await load()
}

function askDelete(t: Tunnel) {
  confirmState.value = {
    title: '删除隧道',
    message: `确定永久删除隧道「${t.name}」及其关联的所有路由规则吗？此操作无法撤销。`,
    confirmLabel: '删除隧道',
    danger: true,
    action: async () => {
      await api.deleteTunnel(t.id)
      await load()
    },
  }
}

function goRoutes(tunnelId: string) {
  router.push({ name: 'routes', query: { tunnel_id: tunnelId } })
}

async function runConfirm() {
  if (!confirmState.value) return
  const act = confirmState.value.action
  confirmState.value = null
  await act()
}

onMounted(() => {
  load()
  timer = window.setInterval(load, 8000)
})

onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer)
})
</script>

<template>
  <div class="space-y-6 2xl:space-y-8">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 class="text-[1.85rem] font-semibold tracking-[-0.025em] text-[#0f172a]">隧道</h1>
        <p class="text-[1rem] text-[#475569] mt-1">管理内网客户端凭据、双栈传输状态（QUIC 与 TLS 多路复用）与客户端下载</p>
      </div>
      <div class="flex items-center gap-2.5">
        <button @click="openDownloadModal" class="btn-secondary">
          <Download class="w-4 h-4" />
          <span>下载客户端</span>
        </button>
        <button @click="createOpen = true" class="btn-primary">
          <Plus class="w-4 h-4" />
          <span>创建隧道</span>
        </button>
      </div>
    </div>

    <section class="bg-white border border-[#e2e8f0] rounded-xl overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="bg-[#f5f7fa] text-[0.9375rem] text-[#475569] border-b border-[#e2e8f0] whitespace-nowrap">
              <th class="py-3.5 px-5 font-medium">名称与描述</th>
              <th class="py-3.5 px-4 font-medium">状态</th>
              <th class="py-3.5 px-4 font-medium">密钥前缀</th>
              <th class="py-3.5 px-4 font-medium">传输协议 / 来源地址</th>
              <th class="py-3.5 px-4 font-medium">延迟</th>
              <th class="py-3.5 px-4 font-medium">关联路由</th>
              <th class="py-3.5 px-4 font-medium">最近心跳</th>
              <th class="py-3.5 px-5 font-medium text-right">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e2e8f0] text-[1rem]">
            <tr v-if="!tunnels.length && !loading">
              <td colspan="8" class="py-14 text-center text-[#64748b]">
                暂无隧道，点击右上角「创建隧道」生成密钥并启动客户端。
              </td>
            </tr>
            <tr v-for="t in tunnels" :key="t.id" class="hover:bg-[#f5f7fa]/70 ui-transition">
              <td class="py-3.5 px-5">
                <div class="font-medium text-[#0f172a]">{{ t.name }}</div>
                <div v-if="t.description" class="text-[0.9375rem] text-[#64748b] mt-0.5">{{ t.description }}</div>
              </td>
              <td class="py-3.5 px-4 whitespace-nowrap">
                <span
                  class="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-md text-[0.9375rem] font-medium"
                  :class="t.status === 'online' ? 'bg-[#ecfdf5] text-[#0d7a4e]' : 'bg-[#eef2f6] text-[#475569]'"
                >
                  <span
                    class="w-1.5 h-1.5 rounded-full"
                    :class="t.status === 'online' ? 'bg-[#0d7a4e]' : 'bg-[#94a3b8]'"
                  ></span>
                  {{ t.status === 'online' ? '在线' : '离线' }}
                </span>
              </td>
              <td class="py-3.5 px-4 font-mono text-[0.9375rem] text-[#475569] whitespace-nowrap">{{ t.token_prefix }}</td>
              <td class="py-3.5 px-4 whitespace-nowrap">
                <div class="text-[0.9375rem] text-[#0f172a]">{{ transportLabel(t.transport_mode) }}</div>
                <div v-if="t.remote_ip" class="font-mono text-[0.9375rem] text-[#64748b]">{{ t.remote_ip }}</div>
              </td>
              <td class="py-3.5 px-4 tabular-nums text-[#475569] whitespace-nowrap">
                {{ t.status === 'online' ? `${t.rtt_ms} 毫秒` : '-' }}
              </td>
              <td class="py-3.5 px-4 tabular-nums whitespace-nowrap">
                <button
                  @click="goRoutes(t.id)"
                  class="inline-flex items-center gap-1 text-[#0f52ba] font-medium hover:underline cursor-pointer"
                  title="查看或配置该隧道的路由规则"
                >
                  <span>{{ t.rule_count }} 条路由</span>
                  <ArrowUpRight class="w-3.5 h-3.5" />
                </button>
              </td>
              <td class="py-3.5 px-4 text-[#475569] whitespace-nowrap">{{ formatRelative(t.last_seen_at) }}</td>
              <td class="py-3.5 px-5 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1">
                  <button
                    @click="goRoutes(t.id)"
                    class="p-2 rounded-lg text-[#0f52ba] hover:bg-[#eef4ff] cursor-pointer ui-transition"
                    title="管理路由规则"
                    aria-label="管理路由规则"
                  >
                    <RouteIcon class="w-4 h-4" />
                  </button>
                  <button
                    @click="askRotate(t)"
                    class="p-2 rounded-lg text-[#475569] hover:bg-[#eef2f6] hover:text-[#0f172a] cursor-pointer ui-transition"
                    title="轮换密钥"
                    aria-label="轮换密钥"
                  >
                    <RefreshCw class="w-4 h-4" />
                  </button>
                  <button
                    v-if="t.status === 'online'"
                    @click="handleKick(t)"
                    class="p-2 rounded-lg text-[#475569] hover:bg-[#fffbeb] hover:text-[#a15c07] cursor-pointer ui-transition"
                    title="断开当前连接"
                    aria-label="断开当前连接"
                  >
                    <Unplug class="w-4 h-4" />
                  </button>
                  <button
                    @click="askDelete(t)"
                    class="p-2 rounded-lg text-[#475569] hover:bg-[#fef3f2] hover:text-[#b42318] cursor-pointer ui-transition"
                    title="删除隧道"
                    aria-label="删除隧道"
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

    <!-- Download Agent Modal -->
    <div
      v-if="downloadOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/35 backdrop-blur-[2px] p-4"
      @click.self="downloadOpen = false"
    >
      <div
        role="dialog"
        aria-modal="true"
        class="w-full max-w-[46rem] bg-white rounded-xl border border-[#e2e8f0] shadow-xl overflow-hidden max-h-[90vh] flex flex-col"
      >
        <div class="px-6 py-4 border-b border-[#e2e8f0] flex items-center justify-between shrink-0">
          <h3 class="text-[1.143rem] font-semibold text-[#0f172a]">下载轻舟客户端</h3>
          <button
            @click="downloadOpen = false"
            aria-label="关闭"
            class="p-1.5 rounded-lg text-[#475569] hover:bg-[#eef2f6] cursor-pointer ui-transition"
          >
            <X class="w-4 h-4" />
          </button>
        </div>
        <div class="p-6 space-y-4 overflow-y-auto">
          <p class="text-[0.9375rem] text-[#475569]">
            服务端已通过 <span class="font-mono text-[#0f172a]">{{ downloadEdgeURL }}/_qingzhou/agent/</span> 托管客户端程序，可复制命令下载或点击直接下载文件。
          </p>

          <div class="divide-y divide-[#e2e8f0] border border-[#e2e8f0] rounded-xl overflow-hidden">
            <div v-for="p in downloadPlatforms" :key="p.id" class="p-4 space-y-2.5 bg-white">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex items-center gap-2.5">
                  <span class="font-semibold text-[1rem] text-[#0f172a]">{{ platformLabelCN(p) }}</span>
                  <span
                    class="text-[0.9375rem] tabular-nums"
                    :class="p.available ? 'text-[#0d7a4e]' : 'text-[#64748b]'"
                  >
                    {{ p.available ? `可下载 · ${formatBytes(p.size_bytes)}` : '未构建此平台包' }}
                  </span>
                </div>
                <div class="flex items-center gap-2">
                  <button
                    @click="copyDownloadCmd(p)"
                    class="btn-secondary py-1.5 px-3 text-[0.9375rem]"
                  >
                    <Check v-if="copiedPlatform === p.id" class="w-3.5 h-3.5 text-[#0d7a4e]" />
                    <Copy v-else class="w-3.5 h-3.5" />
                    <span>{{ copiedPlatform === p.id ? '已复制' : '复制命令' }}</span>
                  </button>
                  <a
                    v-if="p.available"
                    :href="p.download_path"
                    :download="p.filename"
                    class="btn-primary py-1.5 px-3 text-[0.9375rem]"
                  >
                    <Download class="w-3.5 h-3.5" />
                    <span>直接下载</span>
                  </a>
                </div>
              </div>
              <pre class="font-mono text-[0.9375rem] bg-[#0f172a] text-[#f8fafc] rounded-lg px-3.5 py-2.5 overflow-x-auto whitespace-pre-wrap break-all">{{ platformCommand(p) }}</pre>
            </div>
          </div>
        </div>
        <div class="px-6 py-3.5 bg-[#f5f7fa] border-t border-[#e2e8f0] flex justify-end shrink-0">
          <button @click="downloadOpen = false" class="btn-secondary">关闭</button>
        </div>
      </div>
    </div>

    <!-- Create Tunnel Modal -->
    <div
      v-if="createOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/35 backdrop-blur-[2px] p-4"
      @click.self="createOpen = false"
    >
      <div
        role="dialog"
        aria-modal="true"
        class="w-full max-w-[30rem] bg-white rounded-xl border border-[#e2e8f0] shadow-xl overflow-hidden"
      >
        <div class="px-6 py-4 border-b border-[#e2e8f0] flex items-center justify-between">
          <h3 class="text-[1.143rem] font-semibold text-[#0f172a]">创建隧道</h3>
          <button
            @click="createOpen = false"
            aria-label="关闭"
            class="p-1.5 rounded-lg text-[#475569] hover:bg-[#eef2f6] cursor-pointer ui-transition"
          >
            <X class="w-4 h-4" />
          </button>
        </div>
        <form @submit.prevent="handleCreate" class="p-6 space-y-4">
          <div>
            <label for="tunnel-name" class="block text-[0.9375rem] font-medium text-[#475569] mb-1.5">隧道名称</label>
            <input
              id="tunnel-name"
              v-model="formName"
              required
              autofocus
              placeholder="例如：家用服务器、办公室节点"
              class="input-base"
            />
          </div>
          <div>
            <label for="tunnel-desc" class="block text-[0.9375rem] font-medium text-[#475569] mb-1.5">备注说明（可选）</label>
            <input id="tunnel-desc" v-model="formDesc" placeholder="描述内网环境或负责人" class="input-base" />
          </div>
          <p v-if="formErr" class="text-[0.9375rem] text-[#b42318]">{{ formErr }}</p>
          <div class="flex justify-end gap-2.5 pt-2">
            <button type="button" @click="createOpen = false" class="btn-secondary">取消</button>
            <button type="submit" class="btn-primary">创建并获取密钥</button>
          </div>
        </form>
      </div>
    </div>

    <CommandModal
      v-if="modalState"
      :title="modalState.title"
      :token="modalState.token"
      :commands="modalState.commands"
      @go-routes="goRoutes(modalState.tunnelId); modalState = null"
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

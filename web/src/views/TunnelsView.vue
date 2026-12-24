<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Check, ChevronRight, Copy, Download, KeyRound, Plus, RefreshCw, Trash2, Unplug, X } from 'lucide-vue-next'
import { api, formatBytes, formatRelative } from '@/api'
import type { AgentCommands, AgentPlatformStatus, Tunnel } from '@/types'
import CommandModal from '@/components/CommandModal.vue'
import ConfirmModal from '@/components/ConfirmModal.vue'
import { copyToClipboard } from '@/composables/useToast'

const router = useRouter()
const tunnels = ref<Tunnel[]>([])
const loading = ref(false)
const createOpen = ref(false)
const downloadOpen = ref(false)
const downloadEdgeURL = ref('http://127.0.0.1:8000')
const downloadVersion = ref('')
const downloadCommit = ref('')
const downloadPlatforms = ref<AgentPlatformStatus[]>([])
const copiedPlatform = ref('')

const formName = ref('')
const formDesc = ref('')
const formErr = ref('')

const modalState = ref<{ tunnelId: string; title: string; token: string; commands: AgentCommands; notice?: string } | null>(null)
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
  downloadEdgeURL.value = res.admin_url || window.location.origin
  downloadVersion.value = res.version || ''
  downloadCommit.value = res.commit || ''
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
      return 'Linux (x86_64)'
    case 'linux-arm64':
      return 'Linux (ARM64)'
    case 'darwin-arm64':
      return 'macOS (Apple Silicon)'
    case 'darwin-amd64':
      return 'macOS (Intel)'
    case 'windows-amd64.exe':
      return 'Windows (64-bit)'
    default:
      return p.label
  }
}

async function copyDownloadCmd(p: AgentPlatformStatus) {
  const ok = await copyToClipboard(platformCommand(p), `${platformLabelCN(p)} 下载命令`)
  if (!ok) return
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

async function openTokenModal(t: Tunnel) {
  const res = await api.getTunnelToken(t.id)
  if (!res.token_available || !res.commands) {
    askRotate(t)
    return
  }
  modalState.value = {
    tunnelId: t.id,
    title: `连接客户端：${t.name}`,
    token: res.token,
    commands: res.commands,
    notice: '以下使用当前已有令牌生成部署命令，可随时查看与复制。',
  }
}

function askRotate(t: Tunnel) {
  confirmState.value = {
    title: '轮换隧道令牌',
    message: `确定轮换「${t.name}」的令牌吗？旧令牌将立即失效，当前在线客户端会断开连接。`,
    confirmLabel: '确认轮换',
    danger: false,
    action: async () => {
      const res = await api.rotateToken(t.id)
      modalState.value = {
        tunnelId: t.id,
        title: `「${t.name}」的新令牌`,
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
  <div class="min-h-screen flex flex-col">
    <!-- Sticky Top Header -->
    <header class="sticky top-14 md:top-0 z-10 bg-white border-b border-[#e5e5e5] px-4 sm:px-6 h-14 flex items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <h1 class="text-[15px] font-semibold text-[#1d1d1f]">Tunnels</h1>
        <span class="hidden sm:inline text-[13px] text-[#737373]">管理内网连接器、令牌与双栈传输状态</span>
      </div>
      <div class="flex items-center gap-2">
        <button @click="openDownloadModal" class="btn-secondary">
          <Download class="w-4 h-4" />
          <span class="hidden sm:inline">下载客户端</span>
        </button>
        <button @click="createOpen = true" class="btn-primary">
          <Plus class="w-4 h-4" />
          <span>创建隧道</span>
        </button>
      </div>
    </header>

    <div class="p-4 sm:p-6 max-w-[1440px] w-full mx-auto">
      <section class="cf-card overflow-hidden">
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="bg-[#fafafa] text-[12.5px] text-[#595959] border-b border-[#e5e5e5] whitespace-nowrap">
                <th class="py-3 px-5 font-medium">隧道名称</th>
                <th class="py-3 px-4 font-medium">状态</th>
                <th class="py-3 px-4 font-medium">路由</th>
                <th class="py-3 px-4 font-medium">源站 IP / 传输通道</th>
                <th class="py-3 px-4 font-medium">版本</th>
                <th class="py-3 px-4 font-medium">最近心跳</th>
                <th class="py-3 px-5 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#e5e5e5] text-[13.5px]">
              <tr v-if="!tunnels.length && !loading">
                <td colspan="7" class="py-14 text-center text-[#737373]">
                  暂无隧道，点击右上角「创建隧道」生成令牌并启动 <code class="font-mono text-[#1d1d1f]">qingzhou-agent</code>。
                </td>
              </tr>
              <tr
                v-for="t in tunnels"
                :key="t.id"
                @click="router.push(`/tunnels/${t.id}`)"
                class="hover:bg-[#fafafa] cursor-pointer ui-transition"
              >
                <td class="py-3.5 px-5">
                  <div class="font-medium text-[#0051c3] hover:underline">{{ t.name }}</div>
                  <div class="font-mono text-[11.5px] text-[#a1a1aa] mt-0.5">{{ t.id.slice(0, 13) }}...</div>
                </td>
                <td class="py-3.5 px-4 whitespace-nowrap">
                  <span
                    class="inline-flex items-center px-2.5 py-0.5 rounded-[6px] text-[12px] font-medium"
                    :class="t.status === 'online' ? 'bg-[#dcfce7] text-[#15803d]' : 'bg-[#f4f4f5] text-[#595959]'"
                  >
                    {{ t.status === 'online' ? '健康' : '离线' }}
                  </span>
                </td>
                <td class="py-3.5 px-4 tabular-nums text-[#1d1d1f] whitespace-nowrap">{{ t.rule_count }}</td>
                <td class="py-3.5 px-4 whitespace-nowrap">
                  <div class="font-mono text-[12.5px] text-[#1d1d1f]">{{ t.remote_ip || '-' }}</div>
                  <div class="font-mono text-[11.5px] text-[#737373]">{{ t.transport_mode || '-' }}</div>
                </td>
                <td class="py-3.5 px-4 whitespace-nowrap">
                  <div v-if="t.client_version" class="inline-flex items-center gap-1.5">
                    <span
                      class="inline-flex px-2 py-0.5 rounded-full font-mono text-[11.5px] font-medium"
                      :class="t.update_available ? 'bg-[#fef3c7] text-[#b45309]' : 'bg-[#dcfce7] text-[#15803d]'"
                      :title="t.update_available ? `服务端最新版本：v${t.latest_agent_version}` : '已是最新版本'"
                    >
                      v{{ t.client_version.replace(/^v/, '') }}
                    </span>
                    <span v-if="t.update_available" class="text-[11.5px] text-[#b45309] font-medium">可升级</span>
                  </div>
                  <span v-else class="text-[#a1a1aa]">-</span>
                </td>
                <td class="py-3.5 px-4 text-[#595959] whitespace-nowrap">{{ formatRelative(t.last_seen_at) }}</td>
                <td class="py-3.5 px-5 text-right whitespace-nowrap" @click.stop>
                  <div class="inline-flex items-center gap-1">
                    <button
                      @click="openTokenModal(t)"
                      class="p-1.5 rounded text-[#0051c3] hover:bg-[#eff6ff] cursor-pointer"
                      title="查看令牌与部署命令"
                    >
                      <KeyRound class="w-4 h-4" />
                    </button>
                    <button
                      @click="askRotate(t)"
                      class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f] cursor-pointer"
                      title="轮换令牌"
                    >
                      <RefreshCw class="w-4 h-4" />
                    </button>
                    <button
                      v-if="t.status === 'online'"
                      @click="handleKick(t)"
                      class="p-1.5 rounded text-[#595959] hover:bg-[#fef3c7] hover:text-[#b45309] cursor-pointer"
                      title="断开连接"
                    >
                      <Unplug class="w-4 h-4" />
                    </button>
                    <button
                      @click="askDelete(t)"
                      class="p-1.5 rounded text-[#595959] hover:bg-[#fef3f2] hover:text-[#b42318] cursor-pointer"
                      title="删除隧道"
                    >
                      <Trash2 class="w-4 h-4" />
                    </button>
                    <router-link
                      :to="`/tunnels/${t.id}`"
                      class="p-1.5 rounded text-[#a1a1aa] hover:text-[#1d1d1f]"
                      title="查看详情"
                    >
                      <ChevronRight class="w-4 h-4" />
                    </router-link>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>

    <!-- Download Agent Modal -->
    <div
      v-if="downloadOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4"
      @click.self="downloadOpen = false"
    >
      <div class="w-full max-w-[44rem] bg-white rounded-[10px] border border-[#e5e5e5] shadow-xl overflow-hidden max-h-[90vh] flex flex-col">
        <div class="px-5 py-4 border-b border-[#e5e5e5] flex items-center justify-between shrink-0">
          <h3 class="text-[15px] font-semibold text-[#1d1d1f]">下载 qingzhou-agent</h3>
          <button @click="downloadOpen = false" class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>
        <div class="p-5 space-y-3.5 overflow-y-auto">
          <div class="flex flex-wrap items-center justify-between gap-2 text-[13px] text-[#595959]">
            <span>托管地址：<span class="font-mono text-[#1d1d1f]">{{ downloadEdgeURL }}/_qingzhou/agent/</span></span>
            <span v-if="downloadVersion" class="inline-flex items-center gap-1.5 font-mono text-[12px] px-2 py-0.5 rounded-full bg-[#f4f4f5] text-[#1d1d1f]">
              v{{ downloadVersion }}<template v-if="downloadCommit && downloadCommit !== 'dev'"> · {{ downloadCommit }}</template>
            </span>
          </div>
          <div class="divide-y divide-[#e5e5e5] border border-[#e5e5e5] rounded-[8px] overflow-hidden">
            <div v-for="p in downloadPlatforms" :key="p.id" class="p-4 space-y-2 bg-white">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex items-center gap-2.5">
                  <span class="font-medium text-[13.5px] text-[#1d1d1f]">{{ platformLabelCN(p) }}</span>
                  <span class="text-[12px] tabular-nums" :class="p.available ? 'text-[#15803d]' : 'text-[#737373]'">
                    {{ p.available ? formatBytes(p.size_bytes) : '未构建' }}
                  </span>
                </div>
                <div class="flex items-center gap-2">
                  <button @click="copyDownloadCmd(p)" class="btn-secondary py-1 px-2.5 text-[12.5px]">
                    <Check v-if="copiedPlatform === p.id" class="w-3.5 h-3.5 text-[#15803d]" />
                    <Copy v-else class="w-3.5 h-3.5" />
                    <span>{{ copiedPlatform === p.id ? '已复制' : '复制命令' }}</span>
                  </button>
                  <a
                    v-if="p.available"
                    :href="p.download_path"
                    :download="p.filename"
                    class="btn-primary py-1 px-2.5 text-[12.5px]"
                  >
                    <Download class="w-3.5 h-3.5" />
                    <span>下载</span>
                  </a>
                </div>
              </div>
              <pre class="font-mono text-[12px] bg-[#18181b] text-[#f4f4f5] rounded-[6px] px-3 py-2 overflow-x-auto whitespace-pre-wrap break-all">{{ platformCommand(p) }}</pre>
              <div v-if="p.sha256" class="font-mono text-[11px] text-[#737373] truncate" :title="p.sha256">
                SHA-256: {{ p.sha256 }}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Create Tunnel Modal -->
    <div
      v-if="createOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4"
      @click.self="createOpen = false"
    >
      <div class="w-full max-w-[28rem] bg-white rounded-[10px] border border-[#e5e5e5] shadow-xl overflow-hidden">
        <div class="px-5 py-4 border-b border-[#e5e5e5] flex items-center justify-between">
          <h3 class="text-[15px] font-semibold text-[#1d1d1f]">创建隧道</h3>
          <button @click="createOpen = false" class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>
        <form @submit.prevent="handleCreate" class="p-5 space-y-4">
          <div>
            <label for="tunnel-name" class="block text-[12.5px] font-medium text-[#595959] mb-1">隧道名称</label>
            <input id="tunnel-name" v-model="formName" required autofocus placeholder="例如：openwrt、home-nas" class="input-base" />
          </div>
          <div>
            <label for="tunnel-desc" class="block text-[12.5px] font-medium text-[#595959] mb-1">备注说明（可选）</label>
            <input id="tunnel-desc" v-model="formDesc" placeholder="描述内网环境或负责人" class="input-base" />
          </div>
          <p v-if="formErr" class="text-[13px] text-[#b42318]">{{ formErr }}</p>
          <div class="flex justify-end gap-2 pt-2">
            <button type="button" @click="createOpen = false" class="btn-secondary">取消</button>
            <button type="submit" class="btn-primary">创建并获取令牌</button>
          </div>
        </form>
      </div>
    </div>

    <CommandModal
      v-if="modalState"
      :title="modalState.title"
      :token="modalState.token"
      :commands="modalState.commands"
      :notice="modalState.notice"
      @go-routes="router.push(`/tunnels/${modalState.tunnelId}?tab=routes`); modalState = null"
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

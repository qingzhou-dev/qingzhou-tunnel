<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { Plus, RefreshCw, Trash2, Unplug, X } from 'lucide-vue-next'
import { api, formatRelative } from '@/api'
import type { AgentCommands, Tunnel } from '@/types'
import CommandModal from '@/components/CommandModal.vue'

const tunnels = ref<Tunnel[]>([])
const loading = ref(false)
const createOpen = ref(false)
const formName = ref('')
const formDesc = ref('')
const formErr = ref('')

const modalState = ref<{ title: string; token: string; commands: AgentCommands } | null>(null)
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
      title: `隧道「${res.tunnel.name}」已创建`,
      token: res.token,
      commands: res.commands,
    }
    await load()
  } catch (e) {
    formErr.value = e instanceof Error ? e.message : '创建失败'
  }
}

async function handleRotate(t: Tunnel) {
  if (!confirm(`确定轮换「${t.name}」的 Token 吗？当前在线客户端将立即断开。`)) return
  const res = await api.rotateToken(t.id)
  modalState.value = {
    title: `「${t.name}」的新 Token`,
    token: res.token,
    commands: res.commands,
  }
  await load()
}

async function handleKick(t: Tunnel) {
  await api.kickTunnel(t.id)
  await load()
}

async function handleDelete(t: Tunnel) {
  if (!confirm(`确定删除隧道「${t.name}」及其关联的所有路由吗？`)) return
  await api.deleteTunnel(t.id)
  await load()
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
  <div class="space-y-6">
    <div class="flex items-end justify-between gap-4">
      <div>
        <h1 class="text-[24px] font-semibold tracking-tight text-[#111827]">隧道</h1>
        <p class="text-[14px] text-[#526072] mt-1">管理内网 Agent 凭据、双栈传输状态（QUIC / TLS+yamux）与部署命令</p>
      </div>
      <button @click="createOpen = true" class="btn-primary">
        <Plus class="w-4 h-4" />
        <span>创建隧道</span>
      </button>
    </div>

    <section class="bg-white border border-[#e2e6ec] rounded-xl overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="bg-[#f6f7f9] text-[13px] text-[#526072] border-b border-[#e2e6ec]">
              <th class="py-3 px-5 font-medium">名称与描述</th>
              <th class="py-3 px-4 font-medium">状态</th>
              <th class="py-3 px-4 font-medium">Token 前缀</th>
              <th class="py-3 px-4 font-medium">传输 / 来源</th>
              <th class="py-3 px-4 font-medium">路由数</th>
              <th class="py-3 px-4 font-medium">最近心跳</th>
              <th class="py-3 px-5 font-medium text-right">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e2e6ec] text-[14px]">
            <tr v-if="!tunnels.length && !loading">
              <td colspan="7" class="py-12 text-center text-[#707e91]">
                暂无隧道，点击右上角「创建隧道」生成 Token 并启动 Agent。
              </td>
            </tr>
            <tr v-for="t in tunnels" :key="t.id" class="hover:bg-[#f6f7f9]/60">
              <td class="py-3.5 px-5">
                <div class="font-medium text-[#111827]">{{ t.name }}</div>
                <div v-if="t.description" class="text-[12px] text-[#707e91] mt-0.5">{{ t.description }}</div>
              </td>
              <td class="py-3.5 px-4">
                <span
                  class="inline-flex items-center px-2 py-0.5 rounded text-[12px] font-medium"
                  :class="t.status === 'online' ? 'bg-[#ecfdf5] text-[#0d7a4e]' : 'bg-[#f0f2f5] text-[#526072]'"
                >
                  {{ t.status === 'online' ? '在线' : '离线' }}
                </span>
              </td>
              <td class="py-3.5 px-4 font-mono text-[12px] text-[#526072]">{{ t.token_prefix }}</td>
              <td class="py-3.5 px-4">
                <div class="font-mono text-[12px] text-[#111827]">{{ t.transport_mode || '-' }}</div>
                <div v-if="t.remote_ip" class="text-[12px] text-[#707e91]">{{ t.remote_ip }}</div>
              </td>
              <td class="py-3.5 px-4 tabular-nums text-[#526072]">{{ t.rule_count }}</td>
              <td class="py-3.5 px-4 text-[#526072]">{{ formatRelative(t.last_seen_at) }}</td>
              <td class="py-3.5 px-5 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1">
                  <button
                    @click="handleRotate(t)"
                    class="p-1.5 rounded-lg text-[#526072] hover:bg-[#f0f2f5] hover:text-[#111827] cursor-pointer"
                    title="轮换 Token"
                  >
                    <RefreshCw class="w-4 h-4" />
                  </button>
                  <button
                    v-if="t.status === 'online'"
                    @click="handleKick(t)"
                    class="p-1.5 rounded-lg text-[#526072] hover:bg-[#fffbeb] hover:text-[#a15c07] cursor-pointer"
                    title="断开当前连接"
                  >
                    <Unplug class="w-4 h-4" />
                  </button>
                  <button
                    @click="handleDelete(t)"
                    class="p-1.5 rounded-lg text-[#526072] hover:bg-[#fef3f2] hover:text-[#b42318] cursor-pointer"
                    title="删除隧道"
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

    <!-- Create Tunnel Modal -->
    <div v-if="createOpen" class="fixed inset-0 z-50 flex items-center justify-center bg-black/35 p-4" @click.self="createOpen = false">
      <div class="w-full max-w-md bg-white rounded-xl border border-[#e2e6ec] shadow-xl overflow-hidden">
        <div class="px-6 py-4 border-b border-[#e2e6ec] flex items-center justify-between">
          <h3 class="text-[16px] font-semibold text-[#111827]">创建隧道</h3>
          <button @click="createOpen = false" class="p-1.5 rounded-lg text-[#526072] hover:bg-[#f0f2f5] cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>
        <form @submit.prevent="handleCreate" class="p-6 space-y-4">
          <div>
            <label class="block text-[13px] font-medium text-[#526072] mb-1.5">隧道名称</label>
            <input v-model="formName" required placeholder="例如：home-nas、office-k8s" class="input-base" />
          </div>
          <div>
            <label class="block text-[13px] font-medium text-[#526072] mb-1.5">备注说明（可选）</label>
            <input v-model="formDesc" placeholder="描述内网环境或负责人" class="input-base" />
          </div>
          <p v-if="formErr" class="text-[13px] text-[#b42318]">{{ formErr }}</p>
          <div class="flex justify-end gap-2 pt-2">
            <button type="button" @click="createOpen = false" class="btn-secondary">取消</button>
            <button type="submit" class="btn-primary">创建并获取 Token</button>
          </div>
        </form>
      </div>
    </div>

    <CommandModal
      v-if="modalState"
      :title="modalState.title"
      :token="modalState.token"
      :commands="modalState.commands"
      @close="modalState = null"
    />
  </div>
</template>

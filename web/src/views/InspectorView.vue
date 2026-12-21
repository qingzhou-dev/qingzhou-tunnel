<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Pause, Play, Trash2 } from 'lucide-vue-next'
import { api, formatBytes } from '@/api'
import type { RequestLog } from '@/types'

const logs = ref<RequestLog[]>([])
const paused = ref(false)
const keyword = ref('')
const statusFilter = ref('all')
let source: EventSource | null = null

const filtered = computed(() =>
  logs.value.filter((l) => {
    if (statusFilter.value === 'err' && l.status < 400) return false
    if (statusFilter.value === 'tcp' && l.method !== 'TCP') return false
    if (keyword.value) {
      const k = keyword.value.toLowerCase()
      return (
        l.hostname.toLowerCase().includes(k) ||
        l.path.toLowerCase().includes(k) ||
        l.tunnel_name.toLowerCase().includes(k)
      )
    }
    return true
  }),
)

function statusClass(code: number) {
  if (code === 101) return 'bg-[#eef4ff] text-[#0f52ba]'
  if (code >= 500) return 'bg-[#fef3f2] text-[#b42318]'
  if (code >= 400) return 'bg-[#fffbeb] text-[#a15c07]'
  return 'bg-[#ecfdf5] text-[#0d7a4e]'
}

function fmtTime(iso: string) {
  const d = new Date(iso)
  return d.toLocaleTimeString('zh-CN', { hour12: false })
}

async function init() {
  const res = await api.inspectorLogs(150)
  logs.value = res.logs

  source = new EventSource('/api/v1/inspector/stream', { withCredentials: true })
  source.onmessage = (ev) => {
    if (paused.value) return
    try {
      const payload = JSON.parse(ev.data)
      if (payload.type === 'request' && payload.data) {
        logs.value.unshift(payload.data)
        if (logs.value.length > 300) logs.value.pop()
      }
    } catch {
      // ignore malformed frames
    }
  }
}

onMounted(init)
onBeforeUnmount(() => source?.close())
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 class="text-[24px] font-semibold tracking-tight text-[#111827]">实时请求</h1>
        <p class="text-[14px] text-[#526072] mt-1">通过 SSE 实时观察经由隧道转发的 HTTP、WebSocket 与 TCP/SSH 连接</p>
      </div>
      <div class="flex items-center gap-2">
        <button @click="paused = !paused" class="btn-secondary">
          <Play v-if="paused" class="w-4 h-4" />
          <Pause v-else class="w-4 h-4" />
          <span>{{ paused ? '继续接收' : '暂停' }}</span>
        </button>
        <button @click="logs = []" class="btn-secondary">
          <Trash2 class="w-4 h-4" />
          <span>清空</span>
        </button>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-3">
      <input v-model="keyword" placeholder="按域名、路径或隧道名过滤..." class="input-base max-w-xs" />
      <select v-model="statusFilter" class="input-base w-36">
        <option value="all">全部请求</option>
        <option value="err">仅异常 (4xx/5xx)</option>
        <option value="tcp">仅 TCP / SSH</option>
      </select>
    </div>

    <section class="bg-white border border-[#e2e6ec] rounded-xl overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="bg-[#f6f7f9] text-[13px] text-[#526072] border-b border-[#e2e6ec]">
              <th class="py-2.5 px-4 font-medium">时间</th>
              <th class="py-2.5 px-3 font-medium">状态</th>
              <th class="py-2.5 px-3 font-medium">方法</th>
              <th class="py-2.5 px-4 font-medium">主机名与路径</th>
              <th class="py-2.5 px-3 font-medium">隧道</th>
              <th class="py-2.5 px-3 font-medium">耗时</th>
              <th class="py-2.5 px-3 font-medium">流量</th>
              <th class="py-2.5 px-4 font-medium">来源 IP</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e2e6ec] text-[13px]">
            <tr v-if="!filtered.length">
              <td colspan="8" class="py-12 text-center text-[#707e91]">等待流量进入隧道...</td>
            </tr>
            <tr v-for="l in filtered" :key="l.id" class="hover:bg-[#f6f7f9]/60">
              <td class="py-2.5 px-4 font-mono text-[12px] text-[#707e91] whitespace-nowrap">{{ fmtTime(l.timestamp) }}</td>
              <td class="py-2.5 px-3">
                <span class="inline-flex px-2 py-0.5 rounded font-mono text-[12px] font-medium" :class="statusClass(l.status)">
                  {{ l.status }}
                </span>
              </td>
              <td class="py-2.5 px-3 font-mono text-[12px] font-medium text-[#111827]">{{ l.method }}</td>
              <td class="py-2.5 px-4 font-mono text-[12px] text-[#111827] max-w-md truncate">
                <span class="text-[#526072]">{{ l.hostname }}</span>{{ l.path }}
              </td>
              <td class="py-2.5 px-3 text-[#526072] whitespace-nowrap">{{ l.tunnel_name }}</td>
              <td class="py-2.5 px-3 tabular-nums text-[#526072] whitespace-nowrap">{{ l.latency_ms }} ms</td>
              <td class="py-2.5 px-3 tabular-nums text-[#526072] whitespace-nowrap">{{ formatBytes(l.bytes_out) }}</td>
              <td class="py-2.5 px-4 font-mono text-[12px] text-[#526072] whitespace-nowrap">{{ l.client_ip }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

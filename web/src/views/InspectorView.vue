<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Pause, Play, Trash2 } from 'lucide-vue-next'
import { api, formatBytes } from '@/api'
import type { RequestLog } from '@/types'

const logs = ref<RequestLog[]>([])
const paused = ref(false)
const connected = ref(false)
const keyword = ref('')
const statusFilter = ref<'all' | 'err' | 'tcp'>('all')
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
  source.onopen = () => {
    connected.value = true
  }
  source.onerror = () => {
    connected.value = false
  }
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
  <div class="space-y-6 2xl:space-y-8">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 class="text-[1.85rem] font-semibold tracking-[-0.025em] text-[#0f172a]">实时请求</h1>
        <p class="text-[1rem] text-[#475569] mt-1">
          通过实时事件流观察经由隧道转发的网页（HTTP/WebSocket）与端口（TCP/SSH）请求
          <span class="text-[#64748b]">· {{ paused ? '已暂停接收' : connected ? '实时流已连接' : '连接中' }}</span>
        </p>
      </div>
      <div class="flex items-center gap-2.5">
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

    <div class="flex flex-wrap items-center justify-between gap-3">
      <input
        v-model="keyword"
        aria-label="过滤请求"
        placeholder="按域名、路径或隧道名过滤..."
        class="input-base max-w-sm"
      />
      <div
        role="tablist"
        aria-label="请求状态筛选"
        class="inline-flex items-center bg-white border border-[#e2e8f0] rounded-lg p-1"
      >
        <button
          v-for="opt in [
            { k: 'all', label: '全部请求' },
            { k: 'err', label: '仅异常请求' },
            { k: 'tcp', label: '仅端口穿透' },
          ]"
          :key="opt.k"
          role="tab"
          :aria-selected="statusFilter === opt.k"
          @click="statusFilter = opt.k as 'all' | 'err' | 'tcp'"
          class="px-3.5 py-1.5 rounded-md text-[0.9375rem] font-medium cursor-pointer ui-transition"
          :class="
            statusFilter === opt.k
              ? 'bg-[#eef4ff] text-[#0f52ba]'
              : 'text-[#475569] hover:text-[#0f172a]'
          "
        >
          {{ opt.label }}
        </button>
      </div>
    </div>

    <section class="bg-white border border-[#e2e8f0] rounded-xl overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="bg-[#f5f7fa] text-[0.9375rem] text-[#475569] border-b border-[#e2e8f0] whitespace-nowrap">
              <th class="py-3.5 px-4 font-medium">时间</th>
              <th class="py-3.5 px-3 font-medium">状态</th>
              <th class="py-3.5 px-3 font-medium">方法</th>
              <th class="py-3.5 px-4 font-medium">主机名与路径</th>
              <th class="py-3.5 px-3 font-medium">隧道</th>
              <th class="py-3.5 px-3 font-medium">耗时</th>
              <th class="py-3.5 px-3 font-medium">流量</th>
              <th class="py-3.5 px-4 font-medium">来源 IP</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e2e8f0] text-[1rem]">
            <tr v-if="!filtered.length">
              <td colspan="8" class="py-14 text-center text-[#64748b]">等待流量进入隧道...</td>
            </tr>
            <tr v-for="l in filtered" :key="l.id" class="hover:bg-[#f5f7fa]/70 ui-transition">
              <td class="py-3 px-4 font-mono text-[0.9375rem] text-[#64748b] tabular-nums whitespace-nowrap">{{ fmtTime(l.timestamp) }}</td>
              <td class="py-3 px-3 whitespace-nowrap">
                <span class="inline-flex px-2 py-0.5 rounded font-mono text-[0.9375rem] font-medium tabular-nums" :class="statusClass(l.status)">
                  {{ l.status }}
                </span>
              </td>
              <td class="py-3 px-3 font-mono text-[0.9375rem] font-medium text-[#0f172a] whitespace-nowrap">{{ l.method }}</td>
              <td class="py-3 px-4 font-mono text-[0.9375rem] text-[#0f172a] max-w-md xl:max-w-xl truncate" :title="`${l.hostname}${l.path}`">
                <span class="text-[#475569]">{{ l.hostname }}</span>{{ l.path }}
              </td>
              <td class="py-3 px-3 text-[#475569] whitespace-nowrap">{{ l.tunnel_name }}</td>
              <td class="py-3 px-3 tabular-nums text-[0.9375rem] text-[#475569] whitespace-nowrap">{{ l.latency_ms }} 毫秒</td>
              <td class="py-3 px-3 tabular-nums text-[0.9375rem] text-[#475569] whitespace-nowrap">{{ formatBytes(l.bytes_out) }}</td>
              <td class="py-3 px-4 font-mono text-[0.9375rem] text-[#475569] whitespace-nowrap">{{ l.client_ip }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

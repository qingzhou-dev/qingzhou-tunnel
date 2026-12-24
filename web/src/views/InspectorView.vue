<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Pause, Play, Trash2 } from 'lucide-vue-next'
import { api, formatBytes } from '@/api'
import type { RequestLog } from '@/types'

const logs = ref<RequestLog[]>([])
const paused = ref(false)
const connected = ref(false)
const keyword = ref('')
const statusFilter = ref<'all' | 'err' | 'tcp' | 'agent'>('all')
let source: EventSource | null = null

const filtered = computed(() =>
  logs.value.filter((l) => {
    if (statusFilter.value === 'err' && l.status < 400 && !l.error) return false
    if (statusFilter.value === 'tcp' && l.method !== 'TCP') return false
    if (statusFilter.value === 'agent' && l.method !== 'AGENT' && l.method !== 'SYNC') return false
    if (keyword.value) {
      const k = keyword.value.toLowerCase()
      return (
        l.hostname.toLowerCase().includes(k) ||
        l.path.toLowerCase().includes(k) ||
        l.tunnel_name.toLowerCase().includes(k) ||
        (l.error || '').toLowerCase().includes(k)
      )
    }
    return true
  }),
)

function statusClass(code: number) {
  if (code === 101) return 'bg-[#eff6ff] text-[#0051c3]'
  if (code >= 500) return 'bg-[#fef3f2] text-[#b42318]'
  if (code >= 400) return 'bg-[#fef3c7] text-[#b45309]'
  return 'bg-[#dcfce7] text-[#15803d]'
}

function fmtTime(iso: string) {
  return new Date(iso).toLocaleTimeString('zh-CN', { hour12: false })
}

async function init() {
  const res = await api.inspectorLogs(150)
  logs.value = res.logs
  source = new EventSource('/api/v1/inspector/stream', { withCredentials: true })
  source.onopen = () => (connected.value = true)
  source.onerror = () => {
    connected.value = false
    void api.verifySession(3000)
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
      // ignore
    }
  }
}

onMounted(init)
onBeforeUnmount(() => source?.close())
</script>

<template>
  <div class="min-h-screen flex flex-col">
    <header class="sticky top-14 md:top-0 z-10 bg-white border-b border-[#e5e5e5] px-4 sm:px-6 h-14 flex items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <h1 class="text-[15px] font-semibold text-[#1d1d1f]">实时日志</h1>
        <span class="hidden sm:inline text-[13px] text-[#737373]">
          {{ paused ? '已暂停' : connected ? 'SSE 已连接' : '连接中...' }}
        </span>
      </div>
      <div class="flex items-center gap-2">
        <button @click="paused = !paused" class="btn-secondary">
          <Play v-if="paused" class="w-3.5 h-3.5" />
          <Pause v-else class="w-3.5 h-3.5" />
          <span>{{ paused ? '继续' : '暂停' }}</span>
        </button>
        <button @click="logs = []" class="btn-secondary">
          <Trash2 class="w-3.5 h-3.5" />
          <span>清空</span>
        </button>
      </div>
    </header>

    <div class="p-4 sm:p-6 max-w-[1440px] w-full mx-auto space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <input v-model="keyword" placeholder="按域名、路径或隧道名过滤..." class="input-base max-w-xs" />
        <div role="tablist" class="inline-flex items-center gap-0.5 bg-white border border-[#e5e5e5] rounded-[7px] p-0.5">
          <button
            v-for="opt in [
              { k: 'all', label: '全部' },
              { k: 'err', label: '仅异常' },
              { k: 'tcp', label: 'TCP/SSH' },
              { k: 'agent', label: 'Agent 日志' },
            ]"
            :key="opt.k"
            role="tab"
            :aria-selected="statusFilter === opt.k"
            @click="statusFilter = opt.k as 'all' | 'err' | 'tcp' | 'agent'"
            class="px-3 py-1 rounded-[5px] text-[12.5px] font-medium cursor-pointer ui-transition"
            :class="statusFilter === opt.k ? 'bg-[#f4f4f5] text-[#1d1d1f]' : 'text-[#595959] hover:text-[#1d1d1f]'"
          >
            {{ opt.label }}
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
                <th class="py-2.5 px-3 font-medium">隧道</th>
                <th class="py-2.5 px-3 font-medium">耗时</th>
                <th class="py-2.5 px-3 font-medium">流量</th>
                <th class="py-2.5 px-4 font-medium">来源 IP</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#e5e5e5] text-[13px]">
              <tr v-if="!filtered.length">
                <td colspan="8" class="py-14 text-center text-[#737373]">等待流量进入隧道...</td>
              </tr>
              <tr v-for="l in filtered" :key="l.id" class="hover:bg-[#fafafa]">
                <td class="py-2.5 px-4 font-mono text-[12px] text-[#737373] tabular-nums whitespace-nowrap">{{ fmtTime(l.timestamp) }}</td>
                <td class="py-2.5 px-3 whitespace-nowrap">
                  <span class="inline-flex px-2 py-0.5 rounded font-mono text-[12px] font-medium tabular-nums" :class="statusClass(l.status)">
                    {{ l.status }}
                  </span>
                </td>
                <td class="py-2.5 px-3 font-mono text-[12px] font-medium text-[#1d1d1f] whitespace-nowrap">{{ l.method }}</td>
                <td class="py-2.5 px-4 font-mono text-[12px] text-[#1d1d1f] max-w-md xl:max-w-xl">
                  <div class="truncate">
                    <span class="text-[#595959]">{{ l.hostname }}</span>{{ l.path ? ` ${l.path}` : '' }}
                  </div>
                  <div v-if="l.error" class="mt-0.5 font-sans text-[11.5px] text-[#b42318] break-all">
                    {{ l.error }}
                  </div>
                </td>
                <td class="py-2.5 px-3 whitespace-nowrap">
                  <router-link :to="`/tunnels/${l.tunnel_id}`" class="text-[#0051c3] hover:underline">
                    {{ l.tunnel_name }}
                  </router-link>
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
</template>

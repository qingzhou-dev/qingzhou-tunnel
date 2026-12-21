<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { ArrowUpRight } from 'lucide-vue-next'
import { api, formatBytes, formatRelative } from '@/api'
import type { DashboardStats, Rule, TrafficPoint, Tunnel } from '@/types'
import TrafficChart from '@/components/TrafficChart.vue'
import TunnelTopologyChart from '@/components/TunnelTopologyChart.vue'

const stats = ref<DashboardStats>({
  total_tunnels: 0,
  online_tunnels: 0,
  total_rules: 0,
  enabled_rules: 0,
  requests_24h: 0,
  bytes_in_24h: 0,
  bytes_out_24h: 0,
  errors_4xx_24h: 0,
  errors_5xx_24h: 0,
})
const points = ref<TrafficPoint[]>([])
const tunnels = ref<Tunnel[]>([])
const rules = ref<Rule[]>([])
const windowMinutes = ref(60)
let timer: number | undefined

async function loadAll() {
  const [st, ts, tn, rl] = await Promise.all([
    api.dashboardStats(),
    api.dashboardTimeseries(windowMinutes.value),
    api.listTunnels(),
    api.listRules(),
  ])
  stats.value = st
  points.value = ts.points
  tunnels.value = tn.tunnels
  rules.value = rl.rules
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

onMounted(() => {
  loadAll()
  timer = window.setInterval(loadAll, 10000)
})

onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer)
})
</script>

<template>
  <div class="space-y-6 2xl:space-y-8">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 class="text-[1.85rem] font-semibold tracking-[-0.025em] text-[#0f172a]">概览</h1>
        <p class="text-[1rem] text-[#475569] mt-1">隧道节点连接状态与最近 24 小时边缘流量摘要</p>
      </div>
      <div
        role="tablist"
        aria-label="统计时间窗口"
        class="inline-flex items-center bg-white border border-[#e2e8f0] rounded-lg p-1"
      >
        <button
          v-for="opt in [
            { m: 30, label: '30 分钟' },
            { m: 60, label: '1 小时' },
            { m: 360, label: '6 小时' },
            { m: 1440, label: '24 小时' },
          ]"
          :key="opt.m"
          role="tab"
          :aria-selected="windowMinutes === opt.m"
          @click="windowMinutes = opt.m; loadAll()"
          class="px-3.5 py-1.5 rounded-md text-[0.9375rem] font-medium cursor-pointer ui-transition"
          :class="
            windowMinutes === opt.m
              ? 'bg-[#eef4ff] text-[#0f52ba]'
              : 'text-[#475569] hover:text-[#0f172a]'
          "
        >
          {{ opt.label }}
        </button>
      </div>
    </div>

    <!-- Metric Row -->
    <div
      class="grid grid-cols-2 lg:grid-cols-4 bg-white border border-[#e2e8f0] rounded-xl divide-y lg:divide-y-0 lg:divide-x divide-[#e2e8f0]"
    >
      <div class="p-5 2xl:p-6">
        <div class="text-[0.9375rem] font-medium text-[#475569]">在线隧道</div>
        <div class="mt-2 flex items-baseline gap-1.5 tabular-nums">
          <span class="text-[1.85rem] font-semibold tracking-[-0.02em] text-[#0f172a]">{{ stats.online_tunnels }}</span>
          <span class="text-[0.9375rem] text-[#64748b]">/ {{ stats.total_tunnels }}</span>
        </div>
      </div>
      <div class="p-5 2xl:p-6">
        <div class="text-[0.9375rem] font-medium text-[#475569]">启用路由</div>
        <div class="mt-2 flex items-baseline gap-1.5 tabular-nums">
          <span class="text-[1.85rem] font-semibold tracking-[-0.02em] text-[#0f172a]">{{ stats.enabled_rules }}</span>
          <span class="text-[0.9375rem] text-[#64748b]">/ {{ stats.total_rules }}</span>
        </div>
      </div>
      <div class="p-5 2xl:p-6">
        <div class="text-[0.9375rem] font-medium text-[#475569]">24 小时请求</div>
        <div class="mt-2 flex items-baseline gap-2 tabular-nums">
          <span class="text-[1.85rem] font-semibold tracking-[-0.02em] text-[#0f172a]">{{ stats.requests_24h.toLocaleString() }}</span>
          <span class="text-[0.9375rem] text-[#64748b]">异常 {{ stats.errors_4xx_24h + stats.errors_5xx_24h }}</span>
        </div>
      </div>
      <div class="p-5 2xl:p-6">
        <div class="text-[0.9375rem] font-medium text-[#475569]">24 小时流量</div>
        <div class="mt-2 flex items-baseline gap-2 tabular-nums">
          <span class="text-[1.85rem] font-semibold tracking-[-0.02em] text-[#0f172a]">{{ formatBytes(stats.bytes_in_24h + stats.bytes_out_24h) }}</span>
          <span class="text-[0.9375rem] text-[#64748b]">上行 {{ formatBytes(stats.bytes_out_24h) }}</span>
        </div>
      </div>
    </div>

    <!-- Traffic Chart -->
    <section class="bg-white border border-[#e2e8f0] rounded-xl p-5 2xl:p-6">
      <div class="flex items-center justify-between mb-2">
        <h2 class="text-[1.143rem] font-semibold text-[#0f172a]">请求与异常趋势</h2>
        <span class="text-[0.9375rem] text-[#64748b]">按分钟聚合</span>
      </div>
      <TrafficChart :points="points" />
    </section>

    <!-- Tunnel & Route Topology Chart -->
    <TunnelTopologyChart :tunnels="tunnels" :rules="rules" />

    <!-- Active Tunnels Table -->
    <section class="bg-white border border-[#e2e8f0] rounded-xl overflow-hidden">
      <div class="px-5 py-4 border-b border-[#e2e8f0] flex items-center justify-between">
        <h2 class="text-[1.143rem] font-semibold text-[#0f172a]">隧道实例</h2>
        <router-link to="/tunnels" class="text-[0.9375rem] font-medium text-[#0f52ba] hover:underline">
          管理全部隧道
        </router-link>
      </div>
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="bg-[#f5f7fa] text-[0.9375rem] text-[#475569] border-b border-[#e2e8f0] whitespace-nowrap">
              <th class="py-3 px-5 font-medium">名称</th>
              <th class="py-3 px-4 font-medium">状态</th>
              <th class="py-3 px-4 font-medium">传输协议</th>
              <th class="py-3 px-4 font-medium">延迟</th>
              <th class="py-3 px-4 font-medium">活跃流</th>
              <th class="py-3 px-4 font-medium">路由数</th>
              <th class="py-3 px-5 font-medium">最近心跳</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e2e8f0] text-[1rem]">
            <tr v-if="!tunnels.length">
              <td colspan="7" class="py-12 text-center text-[1rem] text-[#64748b]">
                暂无隧道，前往「隧道」页面创建第一条连接。
              </td>
            </tr>
            <tr v-for="t in tunnels" :key="t.id" class="hover:bg-[#f5f7fa]/70 ui-transition">
              <td class="py-3.5 px-5 font-medium text-[#0f172a] whitespace-nowrap">{{ t.name }}</td>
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
              <td class="py-3.5 px-4 text-[0.9375rem] text-[#475569] whitespace-nowrap">{{ transportLabel(t.transport_mode) }}</td>
              <td class="py-3.5 px-4 tabular-nums text-[1rem] text-[#475569] whitespace-nowrap">
                {{ t.status === 'online' ? `${t.rtt_ms} 毫秒` : '-' }}
              </td>
              <td class="py-3.5 px-4 tabular-nums text-[#475569] whitespace-nowrap">{{ t.active_streams }}</td>
              <td class="py-3.5 px-4 tabular-nums whitespace-nowrap">
                <router-link
                  :to="{ name: 'routes', query: { tunnel_id: t.id } }"
                  class="inline-flex items-center gap-1 text-[#0f52ba] font-medium hover:underline"
                >
                  <span>{{ t.rule_count }} 条路由</span>
                  <ArrowUpRight class="w-3.5 h-3.5" />
                </router-link>
              </td>
              <td class="py-3.5 px-5 text-[#475569] whitespace-nowrap">{{ formatRelative(t.last_seen_at) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

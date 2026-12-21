<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { api, formatBytes, formatRelative } from '@/api'
import type { DashboardStats, TrafficPoint, Tunnel } from '@/types'
import TrafficChart from '@/components/TrafficChart.vue'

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
const windowMinutes = ref(60)
let timer: number | undefined

async function loadAll() {
  const [st, ts, tn] = await Promise.all([
    api.dashboardStats(),
    api.dashboardTimeseries(windowMinutes.value),
    api.listTunnels(),
  ])
  stats.value = st
  points.value = ts.points
  tunnels.value = tn.tunnels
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
  <div class="space-y-6">
    <div class="flex items-end justify-between gap-4">
      <div>
        <h1 class="text-[24px] font-semibold tracking-tight text-[#111827]">概览</h1>
        <p class="text-[14px] text-[#526072] mt-1">隧道节点连接状态与最近 24 小时边缘流量摘要</p>
      </div>
      <div class="flex items-center gap-1 bg-white border border-[#e2e6ec] rounded-lg p-1">
        <button
          v-for="opt in [
            { m: 30, label: '30分钟' },
            { m: 60, label: '1小时' },
            { m: 360, label: '6小时' },
            { m: 1440, label: '24小时' },
          ]"
          :key="opt.m"
          @click="windowMinutes = opt.m; loadAll()"
          class="px-2.5 py-1 rounded-md text-[13px] font-medium cursor-pointer ui-transition"
          :class="windowMinutes === opt.m ? 'bg-[#eef4ff] text-[#0f52ba]' : 'text-[#526072] hover:text-[#111827]'"
        >
          {{ opt.label }}
        </button>
      </div>
    </div>

    <!-- Metric Row -->
    <div class="grid grid-cols-2 lg:grid-cols-4 bg-white border border-[#e2e6ec] rounded-xl divide-y lg:divide-y-0 lg:divide-x divide-[#e2e6ec]">
      <div class="p-5">
        <div class="text-[13px] text-[#526072]">在线隧道</div>
        <div class="mt-2 flex items-baseline gap-1.5 tabular-nums">
          <span class="text-[26px] font-semibold text-[#111827]">{{ stats.online_tunnels }}</span>
          <span class="text-[13px] text-[#707e91]">/ {{ stats.total_tunnels }}</span>
        </div>
      </div>
      <div class="p-5">
        <div class="text-[13px] text-[#526072]">启用路由</div>
        <div class="mt-2 flex items-baseline gap-1.5 tabular-nums">
          <span class="text-[26px] font-semibold text-[#111827]">{{ stats.enabled_rules }}</span>
          <span class="text-[13px] text-[#707e91]">/ {{ stats.total_rules }}</span>
        </div>
      </div>
      <div class="p-5">
        <div class="text-[13px] text-[#526072]">24小时请求</div>
        <div class="mt-2 flex items-baseline gap-1.5 tabular-nums">
          <span class="text-[26px] font-semibold text-[#111827]">{{ stats.requests_24h.toLocaleString() }}</span>
          <span class="text-[13px] text-[#707e91]">异常 {{ stats.errors_4xx_24h + stats.errors_5xx_24h }}</span>
        </div>
      </div>
      <div class="p-5">
        <div class="text-[13px] text-[#526072]">24小时流量</div>
        <div class="mt-2 flex items-baseline gap-2 tabular-nums">
          <span class="text-[22px] font-semibold text-[#111827]">{{ formatBytes(stats.bytes_in_24h + stats.bytes_out_24h) }}</span>
          <span class="text-[12px] text-[#707e91]">↑{{ formatBytes(stats.bytes_out_24h) }}</span>
        </div>
      </div>
    </div>

    <!-- Traffic Chart -->
    <section class="bg-white border border-[#e2e6ec] rounded-xl p-5">
      <div class="flex items-center justify-between mb-2">
        <h2 class="text-[15px] font-semibold text-[#111827]">请求与异常趋势</h2>
        <span class="text-[12px] text-[#707e91]">按分钟聚合</span>
      </div>
      <TrafficChart :points="points" />
    </section>

    <!-- Active Tunnels Table -->
    <section class="bg-white border border-[#e2e6ec] rounded-xl overflow-hidden">
      <div class="px-5 py-4 border-b border-[#e2e6ec] flex items-center justify-between">
        <h2 class="text-[15px] font-semibold text-[#111827]">隧道实例</h2>
        <router-link to="/tunnels" class="text-[13px] font-medium text-[#0f52ba] hover:underline">管理全部</router-link>
      </div>
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="bg-[#f6f7f9] text-[13px] text-[#526072] border-b border-[#e2e6ec]">
              <th class="py-2.5 px-5 font-medium">名称</th>
              <th class="py-2.5 px-4 font-medium">状态</th>
              <th class="py-2.5 px-4 font-medium">传输协议</th>
              <th class="py-2.5 px-4 font-medium">活跃流</th>
              <th class="py-2.5 px-4 font-medium">路由数</th>
              <th class="py-2.5 px-5 font-medium">最近心跳</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e2e6ec] text-[14px]">
            <tr v-if="!tunnels.length">
              <td colspan="6" class="py-10 text-center text-[#707e91]">
                暂无隧道，前往「隧道」页面创建第一条连接。
              </td>
            </tr>
            <tr v-for="t in tunnels" :key="t.id" class="hover:bg-[#f6f7f9]/60">
              <td class="py-3 px-5 font-medium text-[#111827]">{{ t.name }}</td>
              <td class="py-3 px-4">
                <span
                  class="inline-flex items-center px-2 py-0.5 rounded text-[12px] font-medium"
                  :class="t.status === 'online' ? 'bg-[#ecfdf5] text-[#0d7a4e]' : 'bg-[#f0f2f5] text-[#526072]'"
                >
                  {{ t.status === 'online' ? '在线' : '离线' }}
                </span>
              </td>
              <td class="py-3 px-4 font-mono text-[12px] text-[#526072]">{{ t.transport_mode || '-' }}</td>
              <td class="py-3 px-4 tabular-nums text-[#526072]">{{ t.active_streams }}</td>
              <td class="py-3 px-4 tabular-nums text-[#526072]">{{ t.rule_count }}</td>
              <td class="py-3 px-5 text-[#526072]">{{ formatRelative(t.last_seen_at) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

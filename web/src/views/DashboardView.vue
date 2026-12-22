<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ArrowRight, Plus } from 'lucide-vue-next'
import { api, formatBytes, formatRelative } from '@/api'
import type { DashboardStats, Rule, TrafficPoint, Tunnel } from '@/types'
import TrafficChart from '@/components/TrafficChart.vue'
import BandwidthChart from '@/components/BandwidthChart.vue'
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
const windowLabel = computed(() => {
  switch (windowMinutes.value) {
    case 30:
      return '30 分钟'
    case 60:
      return '1 小时'
    case 360:
      return '6 小时'
    default:
      return '24 小时'
  }
})
const windowShortLabel = computed(() => {
  switch (windowMinutes.value) {
    case 30:
      return '30m'
    case 60:
      return '1h'
    case 360:
      return '6h'
    default:
      return '24h'
  }
})
let timer: number | undefined

async function loadAll() {
  const [st, ts, tn, rl] = await Promise.all([
    api.dashboardStats(windowMinutes.value),
    api.dashboardTimeseries(windowMinutes.value),
    api.listTunnels(windowMinutes.value),
    api.listRules(),
  ])
  stats.value = st
  points.value = ts.points
  tunnels.value = tn.tunnels
  rules.value = rl.rules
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
  <div class="min-h-screen flex flex-col">
    <!-- Sticky Top Header Bar -->
    <header class="sticky top-14 md:top-0 z-10 bg-white border-b border-[#e5e5e5] px-4 sm:px-6 h-14 flex items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <h1 class="text-[15px] font-semibold text-[#1d1d1f]">概览</h1>
        <span class="hidden sm:inline text-[13px] text-[#737373]">边缘节点状态与最近 {{ windowLabel }} 流量摘要</span>
      </div>
      <div
        role="tablist"
        aria-label="统计时间窗口"
        class="inline-flex items-center gap-0.5 bg-[#fafafa] border border-[#e5e5e5] rounded-[7px] p-0.5"
      >
        <button
          v-for="opt in [
            { m: 30, label: '30m' },
            { m: 60, label: '1h' },
            { m: 360, label: '6h' },
            { m: 1440, label: '24h' },
          ]"
          :key="opt.m"
          role="tab"
          :aria-selected="windowMinutes === opt.m"
          @click="windowMinutes = opt.m; loadAll()"
          class="px-2.5 py-1 rounded-[5px] text-[12.5px] font-medium cursor-pointer ui-transition"
          :class="
            windowMinutes === opt.m
              ? 'bg-white text-[#1d1d1f] shadow-xs'
              : 'text-[#595959] hover:text-[#1d1d1f]'
          "
        >
          {{ opt.label }}
        </button>
      </div>
    </header>

    <div class="p-4 sm:p-6 max-w-[1440px] w-full mx-auto space-y-5">
      <!-- Metric Strip -->
      <section class="cf-card overflow-hidden">
        <div class="px-5 py-3 border-b border-[#e5e5e5] bg-[#fafafa]/60">
          <h2 class="text-[13.5px] font-semibold text-[#1d1d1f]">指标</h2>
        </div>
        <div class="grid grid-cols-2 lg:grid-cols-4 divide-y lg:divide-y-0 lg:divide-x divide-[#e5e5e5]">
          <div class="p-5">
            <div class="text-[12.5px] text-[#595959]">在线隧道</div>
            <div class="mt-2 flex items-baseline gap-1.5 tabular-nums">
              <span class="text-[24px] font-semibold text-[#1d1d1f]">{{ stats.online_tunnels }}</span>
              <span class="text-[13px] text-[#737373]">/ {{ stats.total_tunnels }}</span>
            </div>
          </div>
          <div class="p-5">
            <div class="text-[12.5px] text-[#595959]">启用路由</div>
            <div class="mt-2 flex items-baseline gap-1.5 tabular-nums">
              <span class="text-[24px] font-semibold text-[#1d1d1f]">{{ stats.enabled_rules }}</span>
              <span class="text-[13px] text-[#737373]">/ {{ stats.total_rules }}</span>
            </div>
          </div>
          <div class="p-5">
            <div class="text-[12.5px] text-[#595959]">{{ windowLabel }}请求</div>
            <div class="mt-2 flex items-baseline gap-2 tabular-nums">
              <span class="text-[24px] font-semibold text-[#1d1d1f]">{{ stats.requests_24h.toLocaleString() }}</span>
              <span class="text-[12.5px] text-[#737373]">异常 {{ stats.errors_4xx_24h + stats.errors_5xx_24h }}</span>
            </div>
          </div>
          <div class="p-5">
            <div class="text-[12.5px] text-[#595959]">{{ windowLabel }}流量（上下行）</div>
            <div class="mt-2 flex flex-wrap items-baseline gap-x-3 gap-y-1 tabular-nums">
              <span class="text-[19px] font-semibold text-[#0051c3]">↑ {{ formatBytes(stats.bytes_out_24h) }}</span>
              <span class="text-[19px] font-semibold text-[#15803d]">↓ {{ formatBytes(stats.bytes_in_24h) }}</span>
            </div>
          </div>
        </div>
      </section>

      <!-- Active Tunnels Card -->
      <section class="cf-card overflow-hidden">
        <div class="px-5 py-3.5 border-b border-[#e5e5e5] flex items-center justify-between gap-3">
          <h2 class="text-[14px] font-semibold text-[#1d1d1f]">Tunnels</h2>
          <div class="flex items-center gap-3">
            <router-link to="/tunnels" class="inline-flex items-center gap-1 text-[13px] font-medium text-[#595959] hover:text-[#1d1d1f]">
              <span>查看全部</span>
              <ArrowRight class="w-3.5 h-3.5" />
            </router-link>
          </div>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="bg-[#fafafa] text-[12.5px] text-[#595959] border-b border-[#e5e5e5] whitespace-nowrap">
                <th class="py-2.5 px-5 font-medium">名称</th>
                <th class="py-2.5 px-4 font-medium">状态</th>
                <th class="py-2.5 px-4 font-medium">传输通道</th>
                <th class="py-2.5 px-4 font-medium">延迟</th>
                <th class="py-2.5 px-4 font-medium">活跃流</th>
                <th class="py-2.5 px-4 font-medium">路由</th>
                <th class="py-2.5 px-4 font-medium">{{ windowShortLabel }} 流量</th>
                <th class="py-2.5 px-5 font-medium">最近心跳</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#e5e5e5] text-[13.5px]">
              <tr v-if="!tunnels.length">
                <td colspan="8" class="py-12 text-center">
                  <p class="text-[#737373] mb-3">暂无隧道实例</p>
                  <router-link to="/tunnels" class="btn-primary">
                    <Plus class="w-4 h-4" />
                    <span>创建第一条隧道</span>
                  </router-link>
                </td>
              </tr>
              <tr v-for="t in tunnels" :key="t.id" class="hover:bg-[#fafafa] ui-transition">
                <td class="py-3 px-5 whitespace-nowrap">
                  <router-link
                    :to="`/tunnels/${t.id}`"
                    class="font-medium text-[#0051c3] hover:underline"
                  >
                    {{ t.name }}
                  </router-link>
                </td>
                <td class="py-3 px-4 whitespace-nowrap">
                  <span
                    class="inline-flex items-center px-2 py-0.5 rounded-[6px] text-[12px] font-medium"
                    :class="t.status === 'online' ? 'bg-[#dcfce7] text-[#15803d]' : 'bg-[#f4f4f5] text-[#595959]'"
                  >
                    {{ t.status === 'online' ? '健康' : '离线' }}
                  </span>
                </td>
                <td class="py-3 px-4 font-mono text-[12.5px] text-[#595959] whitespace-nowrap">{{ t.transport_mode || '-' }}</td>
                <td class="py-3 px-4 tabular-nums text-[#595959] whitespace-nowrap">
                  {{ t.status === 'online' ? `${t.rtt_ms} ms` : '-' }}
                </td>
                <td class="py-3 px-4 tabular-nums text-[#595959] whitespace-nowrap">{{ t.active_streams }}</td>
                <td class="py-3 px-4 tabular-nums text-[#595959] whitespace-nowrap">{{ t.rule_count }}</td>
                <td class="py-3 px-4 tabular-nums text-[12.5px] whitespace-nowrap">
                  <span class="text-[#0051c3]">↑ {{ formatBytes(t.bytes_out_24h || 0) }}</span>
                  <span class="text-[#d4d4d8] mx-1.5">/</span>
                  <span class="text-[#15803d]">↓ {{ formatBytes(t.bytes_in_24h || 0) }}</span>
                </td>
                <td class="py-3 px-5 text-[#595959] whitespace-nowrap">{{ formatRelative(t.last_seen_at) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- Side-by-side Requests & Up/Down Bandwidth Charts -->
      <div class="grid grid-cols-1 xl:grid-cols-2 gap-5">
        <section class="cf-card p-5">
          <div class="flex items-center justify-between mb-1">
            <h2 class="text-[14px] font-semibold text-[#1d1d1f]">请求与异常趋势</h2>
            <span class="text-[12px] text-[#737373]">按分钟聚合</span>
          </div>
          <TrafficChart :points="points" />
        </section>

        <section class="cf-card p-5">
          <div class="flex items-center justify-between mb-1">
            <h2 class="text-[14px] font-semibold text-[#1d1d1f]">上下行流量趋势</h2>
            <span class="text-[12px] text-[#737373]">按分钟聚合</span>
          </div>
          <BandwidthChart :points="points" />
        </section>
      </div>

      <!-- Topology -->
      <TunnelTopologyChart :tunnels="tunnels" :rules="rules" />
    </div>
  </div>
</template>

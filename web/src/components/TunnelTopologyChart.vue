<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import * as echarts from 'echarts'
import { ExternalLink, Globe, Server, Shield, Terminal } from 'lucide-vue-next'
import type { Rule, Tunnel } from '@/types'

const props = defineProps<{
  tunnels: Tunnel[]
  rules: Rule[]
}>()

const router = useRouter()
const mode = ref<'tree' | 'bar'>('tree')

// Interactive dot-grid SVG flow state
const canvasRef = ref<HTMLDivElement | null>(null)
const edgeRef = ref<HTMLDivElement | null>(null)
const tunnelRefs = ref<Record<string, HTMLElement>>({})
const routeRefs = ref<Record<string, HTMLElement>>({})
const svgSize = ref({ w: 0, h: 0 })

const hoveredTunnelId = ref<string | null>(null)
const hoveredRuleId = ref<string | null>(null)

interface CurvePath {
  key: string
  d: string
  kind: 'route-tunnel' | 'tunnel-edge'
  tunnelId: string
  ruleId?: string
  active: boolean
  dimmed: boolean
  dashed: boolean
  online: boolean
}

const rawPaths = ref<Omit<CurvePath, 'active' | 'dimmed'>[]>([])
let flowRO: ResizeObserver | null = null

// Bar chart state
const barEl = ref<HTMLDivElement | null>(null)
let barChart: echarts.ECharts | null = null
let barRO: ResizeObserver | null = null

const hasData = computed(() => props.tunnels.length > 0)
const onlineCount = computed(() => props.tunnels.filter((t) => t.status === 'online').length)

const groupedRoutes = computed(() => {
  const byTunnel = new Map<string, Rule[]>()
  for (const r of props.rules) {
    const arr = byTunnel.get(r.tunnel_id) ?? []
    arr.push(r)
    byTunnel.set(r.tunnel_id, arr)
  }
  return props.tunnels.map((t) => ({
    tunnel: t,
    rules: byTunnel.get(t.id) ?? [],
  }))
})

const flatRoutes = computed(() => {
  const out: Rule[] = []
  for (const g of groupedRoutes.value) {
    for (const r of g.rules.slice(0, 6)) {
      out.push(r)
    }
  }
  return out
})

function setTunnelRef(id: string, el: unknown) {
  if (el instanceof HTMLElement) tunnelRefs.value[id] = el
}

function setRouteRef(id: string, el: unknown) {
  if (el instanceof HTMLElement) routeRefs.value[id] = el
}

function routeTypeMeta(p: string) {
  switch (p) {
    case 'ssh':
      return { label: 'SSH', isTCP: true }
    case 'tcp':
      return { label: 'TCP', isTCP: true }
    case 'https':
      return { label: 'HTTPS', isTCP: false }
    default:
      return { label: 'HTTP', isTCP: false }
  }
}

function externalHref(r: Rule): string | null {
  if (r.protocol === 'tcp' || r.protocol === 'ssh' || r.hostname.startsWith('*.')) return null
  return `http://${r.hostname}${r.path_prefix || ''}`
}

async function computeCurves() {
  await nextTick()
  const root = canvasRef.value
  const edge = edgeRef.value
  if (!root || !edge || mode.value !== 'tree') {
    rawPaths.value = []
    return
  }
  const rr = root.getBoundingClientRect()
  svgSize.value = { w: rr.width, h: rr.height }

  const er = edge.getBoundingClientRect()
  const edgeInX = er.left - rr.left
  const edgeInY = er.top - rr.top + er.height / 2

  const next: Omit<CurvePath, 'active' | 'dimmed'>[] = []

  for (const g of groupedRoutes.value) {
    const tEl = tunnelRefs.value[g.tunnel.id]
    if (!tEl) continue
    const tr = tEl.getBoundingClientRect()
    const tInX = tr.left - rr.left
    const tInY = tr.top - rr.top + tr.height / 2
    const tOutX = tr.right - rr.left
    const tOutY = tr.top - rr.top + tr.height / 2

    // Tunnel -> Edge curve
    const dxEdge = Math.max(36, (edgeInX - tOutX) * 0.55)
    next.push({
      key: `te-${g.tunnel.id}`,
      d: `M ${tOutX} ${tOutY} C ${tOutX + dxEdge} ${tOutY}, ${edgeInX - dxEdge} ${edgeInY}, ${edgeInX} ${edgeInY}`,
      kind: 'tunnel-edge',
      tunnelId: g.tunnel.id,
      dashed: g.tunnel.status !== 'online',
      online: g.tunnel.status === 'online',
    })

    // Route -> Tunnel curves
    for (const r of g.rules.slice(0, 6)) {
      const rEl = routeRefs.value[r.id]
      if (!rEl) continue
      const rRect = rEl.getBoundingClientRect()
      const rOutX = rRect.right - rr.left
      const rOutY = rRect.top - rr.top + rRect.height / 2
      const dxR = Math.max(36, (tInX - rOutX) * 0.55)
      next.push({
        key: `rt-${r.id}`,
        d: `M ${rOutX} ${rOutY} C ${rOutX + dxR} ${rOutY}, ${tInX - dxR} ${tInY}, ${tInX} ${tInY}`,
        kind: 'route-tunnel',
        tunnelId: g.tunnel.id,
        ruleId: r.id,
        dashed: !r.enabled,
        online: g.tunnel.status === 'online' && r.enabled,
      })
    }
  }

  rawPaths.value = next
}

const activeRule = computed(() => {
  if (!hoveredRuleId.value) return null
  return props.rules.find((r) => r.id === hoveredRuleId.value) ?? null
})

const computedPaths = computed<CurvePath[]>(() => {
  const hRule = hoveredRuleId.value
  const hTunnel = hoveredTunnelId.value
  const targetTunnel = hRule ? activeRule.value?.tunnel_id ?? null : hTunnel
  const hasHover = Boolean(hRule || hTunnel)

  return rawPaths.value.map((p) => {
    let active = false
    if (hRule) {
      active =
        (p.kind === 'route-tunnel' && p.ruleId === hRule) ||
        (p.kind === 'tunnel-edge' && p.tunnelId === targetTunnel)
    } else if (hTunnel) {
      active = p.tunnelId === hTunnel
    }
    return {
      ...p,
      active,
      dimmed: hasHover && !active,
    }
  })
})

function isTunnelDimmed(id: string) {
  if (hoveredRuleId.value) return activeRule.value?.tunnel_id !== id
  if (hoveredTunnelId.value) return hoveredTunnelId.value !== id
  return false
}

function isTunnelHighlighted(id: string) {
  if (hoveredRuleId.value) return activeRule.value?.tunnel_id === id
  return hoveredTunnelId.value === id
}

function isRouteDimmed(r: Rule) {
  if (hoveredRuleId.value) return hoveredRuleId.value !== r.id
  if (hoveredTunnelId.value) return r.tunnel_id !== hoveredTunnelId.value
  return false
}

function buildBarOption() {
  const names = props.tunnels.map((t) => t.name)
  const webEnabled = props.tunnels.map(
    (t) => props.rules.filter((r) => r.tunnel_id === t.id && r.enabled && (r.protocol === 'http' || r.protocol === 'https')).length,
  )
  const tcpEnabled = props.tunnels.map(
    (t) => props.rules.filter((r) => r.tunnel_id === t.id && r.enabled && (r.protocol === 'tcp' || r.protocol === 'ssh')).length,
  )
  const disabled = props.tunnels.map(
    (t) => props.rules.filter((r) => r.tunnel_id === t.id && !r.enabled).length,
  )

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: '#1d1d1f',
      borderWidth: 0,
      padding: [8, 12],
      textStyle: { color: '#fafafa', fontSize: 12 },
    },
    legend: {
      top: 0,
      right: 8,
      textStyle: { color: '#595959', fontSize: 12 },
      itemWidth: 10,
      itemHeight: 10,
      icon: 'roundRect',
    },
    grid: { top: 36, right: 20, bottom: 28, left: 40 },
    xAxis: {
      type: 'category',
      data: names,
      axisLine: { lineStyle: { color: '#e5e5e5' } },
      axisTick: { show: false },
      axisLabel: { color: '#595959', fontSize: 12.5 },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: '#f4f4f5' } },
      axisLabel: { color: '#737373', fontSize: 12 },
    },
    series: [
      {
        name: '网页服务 (HTTP/HTTPS)',
        type: 'bar',
        stack: 'routes',
        barMaxWidth: 34,
        itemStyle: { color: '#0051c3' },
        data: webEnabled,
      },
      {
        name: '端口穿透 (TCP/SSH)',
        type: 'bar',
        stack: 'routes',
        barMaxWidth: 34,
        itemStyle: { color: '#15803d' },
        data: tcpEnabled,
      },
      {
        name: '已停用',
        type: 'bar',
        stack: 'routes',
        barMaxWidth: 34,
        itemStyle: { color: '#d4d4d8', borderRadius: [4, 4, 0, 0] },
        data: disabled,
      },
    ],
  }
}

function initBarChart() {
  if (!barEl.value || !hasData.value || mode.value !== 'bar') return
  if (!barChart) {
    barChart = echarts.init(barEl.value)
    barChart.on('click', (params: echarts.ECElementEvent) => {
      const t = typeof params.dataIndex === 'number' ? props.tunnels[params.dataIndex] : undefined
      if (t) router.push(`/tunnels/${t.id}`)
    })
    barRO = new ResizeObserver(() => barChart?.resize())
    barRO.observe(barEl.value)
  }
  barChart.setOption(buildBarOption(), true)
}

function disposeBarChart() {
  barRO?.disconnect()
  barRO = null
  barChart?.dispose()
  barChart = null
}

function observeFlow() {
  flowRO?.disconnect()
  if (canvasRef.value) {
    flowRO = new ResizeObserver(() => computeCurves())
    flowRO.observe(canvasRef.value)
  }
}

watch(mode, async (next) => {
  await nextTick()
  if (next === 'tree') {
    disposeBarChart()
    observeFlow()
    computeCurves()
  } else {
    flowRO?.disconnect()
    initBarChart()
  }
})

watch(
  [() => props.tunnels, () => props.rules],
  async () => {
    await nextTick()
    if (!hasData.value) return
    if (mode.value === 'tree') {
      observeFlow()
      computeCurves()
    } else {
      initBarChart()
    }
  },
  { deep: true },
)

onMounted(async () => {
  await nextTick()
  if (hasData.value && mode.value === 'tree') {
    observeFlow()
    computeCurves()
  }
  window.addEventListener('resize', computeCurves)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', computeCurves)
  flowRO?.disconnect()
  disposeBarChart()
})
</script>

<template>
  <section class="cf-card overflow-hidden">
    <div class="px-5 py-3.5 border-b border-[#e5e5e5] flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2.5">
        <h2 class="text-[14px] font-semibold text-[#1d1d1f]">隧道与路由关系视图</h2>
        <span class="hidden sm:inline text-[12px] text-[#737373]">悬停查看链路，点击隧道节点进入详情</span>
      </div>
      <div
        role="tablist"
        aria-label="视图切换"
        class="inline-flex items-center bg-[#fafafa] border border-[#e5e5e5] rounded-[7px] p-0.5"
      >
        <button
          role="tab"
          :aria-selected="mode === 'tree'"
          @click="mode = 'tree'"
          class="px-2.5 py-1 rounded-[5px] text-[12.5px] font-medium cursor-pointer ui-transition"
          :class="mode === 'tree' ? 'bg-white text-[#1d1d1f] shadow-xs' : 'text-[#595959] hover:text-[#1d1d1f]'"
        >
          拓扑关系图
        </button>
        <button
          role="tab"
          :aria-selected="mode === 'bar'"
          @click="mode = 'bar'"
          class="px-2.5 py-1 rounded-[5px] text-[12.5px] font-medium cursor-pointer ui-transition"
          :class="mode === 'bar' ? 'bg-white text-[#1d1d1f] shadow-xs' : 'text-[#595959] hover:text-[#1d1d1f]'"
        >
          协议分布统计
        </button>
      </div>
    </div>

    <!-- Empty state -->
    <div
      v-if="!hasData"
      class="dot-grid h-52 flex flex-col items-center justify-center text-center px-6 gap-2.5"
    >
      <p class="text-[13.5px] text-[#737373]">暂无隧道与路由数据，创建隧道并配置路由后将在此展示关系图。</p>
      <router-link to="/tunnels" class="text-[13px] font-medium text-[#0051c3] hover:underline">
        前往创建隧道
      </router-link>
    </div>

    <!-- Dot-grid interactive 3-column SVG Bézier Topology -->
    <div v-else-if="mode === 'tree'" class="dot-grid w-full overflow-x-auto">
      <div
        ref="canvasRef"
        class="relative min-w-[720px] min-h-[250px] px-6 sm:px-10 py-8 flex items-center justify-between gap-12 lg:gap-20"
      >
        <!-- SVG Curves -->
        <svg
          v-if="svgSize.w > 0"
          class="pointer-events-none absolute inset-0"
          :width="svgSize.w"
          :height="svgSize.h"
        >
          <path
            v-for="p in computedPaths"
            :key="p.key"
            :d="p.d"
            fill="none"
            :stroke="
              p.active
                ? '#0051c3'
                : p.kind === 'tunnel-edge' && p.online
                  ? '#86efac'
                  : '#d4d4d8'
            "
            :stroke-width="p.active ? 2.1 : p.kind === 'tunnel-edge' ? 1.6 : 1.35"
            :stroke-dasharray="p.dashed ? '4 4' : undefined"
            :opacity="p.dimmed ? 0.25 : 1"
            style="transition: stroke 140ms ease, opacity 140ms ease, stroke-width 140ms ease"
          />
        </svg>

        <!-- Column 1: Published Routes -->
        <div class="relative z-10 flex flex-col gap-2.5 items-end min-w-[210px]">
          <template v-if="flatRoutes.length">
            <div
              v-for="r in flatRoutes"
              :key="r.id"
              :ref="(el) => setRouteRef(r.id, el)"
              @mouseenter="hoveredRuleId = r.id"
              @mouseleave="hoveredRuleId = null"
              @click="router.push(`/tunnels/${r.tunnel_id}?tab=routes`)"
              class="inline-flex items-center gap-2 px-3 py-1.5 rounded-full bg-white border cursor-pointer ui-transition"
              :class="[
                hoveredRuleId === r.id ? 'border-[#0051c3] shadow-xs' : 'border-[#d4d4d8]',
                isRouteDimmed(r) ? 'opacity-35' : !r.enabled ? 'opacity-65' : 'opacity-100',
              ]"
            >
              <a
                v-if="externalHref(r)"
                :href="externalHref(r)!"
                target="_blank"
                rel="noopener noreferrer"
                @click.stop
                class="inline-flex items-center gap-1 font-mono text-[12px] font-medium text-[#0051c3] hover:underline whitespace-nowrap"
              >
                <span>{{ r.hostname }}</span>
                <ExternalLink class="w-3 h-3 opacity-80 shrink-0" />
              </a>
              <span v-else class="font-mono text-[12px] font-medium text-[#0051c3] whitespace-nowrap">
                {{ r.public_port ? `:${r.public_port} · ${r.hostname}` : r.hostname }}
              </span>
              <span class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full bg-[#f4f4f5] text-[#52525b] text-[11px] font-medium whitespace-nowrap">
                <Terminal v-if="routeTypeMeta(r.protocol).isTCP" class="w-2.5 h-2.5" />
                <Globe v-else class="w-2.5 h-2.5" />
                <span>{{ routeTypeMeta(r.protocol).label }}</span>
              </span>
            </div>
          </template>
          <div v-else class="px-3.5 py-2 rounded-full bg-white border border-dashed border-[#d4d4d8] text-[12px] text-[#737373]">
            暂未绑定路由
          </div>
        </div>

        <!-- Column 2: Tunnel Nodes -->
        <div class="relative z-10 flex flex-col gap-4 items-center">
          <button
            v-for="g in groupedRoutes"
            :key="g.tunnel.id"
            :ref="(el) => setTunnelRef(g.tunnel.id, el)"
            type="button"
            @mouseenter="hoveredTunnelId = g.tunnel.id"
            @mouseleave="hoveredTunnelId = null"
            @click="router.push(`/tunnels/${g.tunnel.id}`)"
            class="inline-flex items-center gap-2.5 px-4 py-2.5 rounded-full bg-white border shadow-[0_1px_2px_rgba(0,0,0,0.04)] cursor-pointer ui-transition"
            :class="[
              isTunnelHighlighted(g.tunnel.id) ? 'border-[#0051c3] shadow-sm' : 'border-[#d4d4d8]',
              isTunnelDimmed(g.tunnel.id) ? 'opacity-35' : 'opacity-100',
            ]"
          >
            <span
              class="w-2 h-2 rounded-full shrink-0"
              :class="g.tunnel.status === 'online' ? 'bg-[#16a34a]' : 'bg-[#a1a1aa]'"
            ></span>
            <Server class="w-4 h-4 text-[#595959] shrink-0" />
            <span class="font-semibold text-[13.5px] text-[#1d1d1f] whitespace-nowrap">{{ g.tunnel.name }}</span>
            <span class="text-[11.5px] text-[#737373] font-mono tabular-nums whitespace-nowrap">
              {{ g.tunnel.status === 'online' ? `${g.tunnel.rtt_ms}ms` : '离线' }}
            </span>
          </button>
        </div>

        <!-- Column 3: Edge Gateway -->
        <div
          ref="edgeRef"
          class="relative z-10 inline-flex items-center gap-3 px-5 py-3.5 rounded-[14px] bg-white border border-[#d4d4d8] shadow-[0_1px_3px_rgba(0,0,0,0.05)] shrink-0"
        >
          <div class="w-8 h-8 rounded-[8px] bg-[#eff6ff] text-[#0051c3] flex items-center justify-center shrink-0">
            <Shield class="w-4 h-4" />
          </div>
          <div class="leading-tight">
            <div class="text-[13.5px] font-semibold text-[#1d1d1f] whitespace-nowrap">轻舟边缘网关</div>
            <div class="text-[11.5px] text-[#737373] tabular-nums whitespace-nowrap mt-0.5">
              {{ onlineCount }} / {{ props.tunnels.length }} 隧道在线
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Bar Distribution Chart -->
    <div v-else class="p-5">
      <div ref="barEl" class="w-full h-64"></div>
    </div>
  </section>
</template>

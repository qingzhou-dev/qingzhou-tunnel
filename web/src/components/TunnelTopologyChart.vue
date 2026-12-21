<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import * as echarts from 'echarts'
import type { Rule, Tunnel } from '@/types'

const props = defineProps<{
  tunnels: Tunnel[]
  rules: Rule[]
}>()

const router = useRouter()
const mode = ref<'tree' | 'bar'>('tree')
const el = ref<HTMLDivElement | null>(null)
let chart: echarts.ECharts | null = null
let ro: ResizeObserver | null = null

const hasData = computed(() => props.tunnels.length > 0)

function protocolLabel(p: string): string {
  switch (p) {
    case 'http':
      return '网页 HTTP'
    case 'https':
      return '加密 HTTPS'
    case 'tcp':
      return 'TCP 转发'
    case 'ssh':
      return 'SSH 隧道'
    default:
      return p.toUpperCase()
  }
}

function buildTreeOption() {
  const rulesByTunnel = new Map<string, Rule[]>()
  for (const r of props.rules) {
    const list = rulesByTunnel.get(r.tunnel_id) ?? []
    list.push(r)
    rulesByTunnel.set(r.tunnel_id, list)
  }

  const tunnelChildren = props.tunnels.map((t) => {
    const tRules = rulesByTunnel.get(t.id) ?? []
    const online = t.status === 'online'
    const protoText = t.transport_mode ? ` · ${t.transport_mode.toUpperCase()}` : ''
    const rttText = online ? ` · ${t.rtt_ms}ms` : ''

    return {
      name: `${t.name}（${online ? '在线' : '离线'}${protoText}${rttText}）`,
      tunnelId: t.id,
      itemStyle: {
        color: online ? '#0d7a4e' : '#94a3b8',
        borderColor: online ? '#0d7a4e' : '#94a3b8',
      },
      label: {
        color: '#0f172a',
        fontWeight: 600,
      },
      children: tRules.length
        ? tRules.map((r) => ({
            name: `${r.hostname}${r.path_prefix || ''} → ${r.service_url}`,
            tunnelId: t.id,
            ruleProtocol: protocolLabel(r.protocol),
            ruleEnabled: r.enabled,
            itemStyle: {
              color: r.enabled ? '#0f52ba' : '#cbd5e1',
              borderColor: r.enabled ? '#0f52ba' : '#cbd5e1',
            },
            label: {
              color: r.enabled ? '#0f172a' : '#64748b',
            },
          }))
        : [
            {
              name: '暂未绑定路由（点击前往配置）',
              tunnelId: t.id,
              itemStyle: { color: '#cbd5e1', borderColor: '#cbd5e1' },
              label: { color: '#64748b' },
            },
          ],
    }
  })

  return {
    tooltip: {
      trigger: 'item',
      backgroundColor: '#0f172a',
      borderWidth: 0,
      padding: [8, 12],
      textStyle: { color: '#f8fafc', fontSize: 13 },
      formatter: (params: { name?: string; data?: { ruleProtocol?: string; ruleEnabled?: boolean; tunnelId?: string } }) => {
        const d = params.data
        if (d?.ruleProtocol) {
          return `${params.name}<br/>协议：${d.ruleProtocol} · 状态：${d.ruleEnabled ? '启用' : '停用'}<br/>点击可跳转管理该隧道路由`
        }
        if (d?.tunnelId) {
          return `${params.name}<br/>点击可跳转管理该隧道路由`
        }
        return params.name || '轻舟边缘网关'
      },
    },
    series: [
      {
        type: 'tree',
        data: [
          {
            name: '轻舟边缘网关',
            itemStyle: { color: '#0f52ba', borderColor: '#0f52ba' },
            label: { fontWeight: 700, color: '#0f172a' },
            children: tunnelChildren,
          },
        ],
        top: '6%',
        left: '14%',
        bottom: '6%',
        right: '30%',
        symbolSize: 10,
        orient: 'LR',
        expandAndCollapse: false,
        initialTreeDepth: 3,
        lineStyle: { color: '#cbd5e1', width: 1.6, curveness: 0.45 },
        label: {
          position: 'left',
          verticalAlign: 'middle',
          align: 'right',
          fontSize: 13,
          fontFamily: 'Inter, PingFang SC, Microsoft YaHei, sans-serif',
        },
        leaves: {
          label: {
            position: 'right',
            verticalAlign: 'middle',
            align: 'left',
            fontSize: 13,
          },
        },
        animationDuration: 300,
      },
    ],
  }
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
      backgroundColor: '#0f172a',
      borderWidth: 0,
      padding: [8, 12],
      textStyle: { color: '#f8fafc', fontSize: 13 },
    },
    legend: {
      top: 0,
      right: 8,
      textStyle: { color: '#475569', fontSize: 13 },
    },
    grid: { top: 36, right: 20, bottom: 28, left: 48 },
    xAxis: {
      type: 'category',
      data: names,
      axisLine: { lineStyle: { color: '#e2e8f0' } },
      axisTick: { show: false },
      axisLabel: { color: '#475569', fontSize: 13 },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: '#eef2f6' } },
      axisLabel: { color: '#64748b', fontSize: 13 },
    },
    series: [
      {
        name: '网页服务 (HTTP/HTTPS)',
        type: 'bar',
        stack: 'routes',
        barMaxWidth: 38,
        itemStyle: { color: '#0f52ba', borderRadius: [0, 0, 0, 0] },
        data: webEnabled,
      },
      {
        name: '端口穿透 (TCP/SSH)',
        type: 'bar',
        stack: 'routes',
        barMaxWidth: 38,
        itemStyle: { color: '#0d7a4e' },
        data: tcpEnabled,
      },
      {
        name: '已停用路由',
        type: 'bar',
        stack: 'routes',
        barMaxWidth: 38,
        itemStyle: { color: '#cbd5e1', borderRadius: [4, 4, 0, 0] },
        data: disabled,
      },
    ],
  }
}

function render() {
  if (!chart || !hasData.value) return
  chart.setOption(mode.value === 'tree' ? buildTreeOption() : buildBarOption(), true)
}

function initChart() {
  if (!el.value || chart) return
  chart = echarts.init(el.value)
  chart.on('click', (params: echarts.ECElementEvent) => {
    const d = params.data as { tunnelId?: string } | null | undefined
    const tunnelId =
      d?.tunnelId ??
      (mode.value === 'bar' && typeof params.dataIndex === 'number' ? props.tunnels[params.dataIndex]?.id : undefined)
    if (tunnelId) {
      router.push({ name: 'routes', query: { tunnel_id: tunnelId } })
    }
  })
  render()
  ro = new ResizeObserver(() => chart?.resize())
  ro.observe(el.value)
}

onMounted(() => {
  if (hasData.value) initChart()
})

watch([() => props.tunnels, () => props.rules, mode], () => {
  if (hasData.value) {
    if (!chart) {
      setTimeout(initChart, 0)
    } else {
      render()
    }
  }
}, { deep: true })

onBeforeUnmount(() => {
  ro?.disconnect()
  chart?.dispose()
  chart = null
})
</script>

<template>
  <section class="bg-white border border-[#e2e8f0] rounded-xl p-5 2xl:p-6">
    <div class="flex flex-wrap items-center justify-between gap-3 mb-3">
      <div>
        <h2 class="text-[1.143rem] font-semibold text-[#0f172a]">隧道与路由关系视图</h2>
        <p class="text-[0.9375rem] text-[#64748b] mt-0.5">直观查看各隧道节点挂载的域名路由，点击任意节点可直接跳转管理</p>
      </div>
      <div
        role="tablist"
        aria-label="视图切换"
        class="inline-flex items-center bg-[#f5f7fa] border border-[#e2e8f0] rounded-lg p-1"
      >
        <button
          role="tab"
          :aria-selected="mode === 'tree'"
          @click="mode = 'tree'"
          class="px-3 py-1 rounded-md text-[0.9375rem] font-medium cursor-pointer ui-transition"
          :class="mode === 'tree' ? 'bg-white text-[#0f52ba] shadow-xs' : 'text-[#475569] hover:text-[#0f172a]'"
        >
          拓扑关系图
        </button>
        <button
          role="tab"
          :aria-selected="mode === 'bar'"
          @click="mode = 'bar'"
          class="px-3 py-1 rounded-md text-[0.9375rem] font-medium cursor-pointer ui-transition"
          :class="mode === 'bar' ? 'bg-white text-[#0f52ba] shadow-xs' : 'text-[#475569] hover:text-[#0f172a]'"
        >
          协议分布统计
        </button>
      </div>
    </div>

    <div v-if="!hasData" class="h-56 flex flex-col items-center justify-center text-center border border-dashed border-[#e2e8f0] rounded-xl bg-[#f5f7fa]/50">
      <p class="text-[1rem] text-[#64748b]">暂无隧道与路由数据，创建隧道并配置路由后将在此展示关系图。</p>
      <router-link to="/tunnels" class="mt-3 text-[0.9375rem] font-medium text-[#0f52ba] hover:underline">
        前往创建隧道
      </router-link>
    </div>
    <div v-else ref="el" class="w-full h-72 xl:h-80 2xl:h-96"></div>
  </section>
</template>

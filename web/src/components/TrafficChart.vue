<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import type { TrafficPoint } from '@/types'

const props = defineProps<{
  points: TrafficPoint[]
}>()

const el = ref<HTMLDivElement | null>(null)
let chart: echarts.ECharts | null = null
let ro: ResizeObserver | null = null

function render() {
  if (!chart) return
  const labels = props.points.map((p) => {
    const d = new Date(p.minute)
    return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  })
  const reqs = props.points.map((p) => p.requests)
  const errs = props.points.map((p) => p.errors_4xx + p.errors_5xx)

  chart.setOption({
    animationDuration: 260,
    grid: { top: 22, right: 18, bottom: 30, left: 46 },
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#0f172a',
      borderWidth: 0,
      padding: [8, 12],
      textStyle: { color: '#f8fafc', fontSize: 13 },
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: labels.length ? labels : ['暂无数据'],
      axisLine: { lineStyle: { color: '#e2e8f0' } },
      axisTick: { show: false },
      axisLabel: { color: '#64748b', fontSize: 13 },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: '#eef2f6' } },
      axisLabel: { color: '#64748b', fontSize: 13 },
    },
    series: [
      {
        name: '请求数',
        type: 'line',
        smooth: true,
        symbol: 'circle',
        symbolSize: 5,
        showSymbol: false,
        lineStyle: { color: '#0f52ba', width: 2.2 },
        itemStyle: { color: '#0f52ba' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(15, 82, 186, 0.16)' },
            { offset: 1, color: 'rgba(15, 82, 186, 0.01)' },
          ]),
        },
        data: reqs.length ? reqs : [0],
      },
      {
        name: '异常 (4xx/5xx)',
        type: 'line',
        smooth: true,
        symbol: 'none',
        lineStyle: { color: '#b42318', width: 1.6, type: 'dashed' },
        itemStyle: { color: '#b42318' },
        data: errs.length ? errs : [0],
      },
    ],
  })
}

onMounted(() => {
  if (!el.value) return
  chart = echarts.init(el.value)
  render()
  ro = new ResizeObserver(() => chart?.resize())
  ro.observe(el.value)
})

watch(() => props.points, render, { deep: true })

onBeforeUnmount(() => {
  ro?.disconnect()
  chart?.dispose()
})
</script>

<template>
  <div ref="el" class="w-full h-64 xl:h-80 2xl:h-96"></div>
</template>

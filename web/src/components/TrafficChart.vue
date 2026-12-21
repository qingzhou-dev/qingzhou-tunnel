<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import type { TrafficPoint } from '@/types'

const props = defineProps<{
  points: TrafficPoint[]
}>()

const el = ref<HTMLDivElement | null>(null)
let chart: echarts.ECharts | null = null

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
    grid: { top: 20, right: 20, bottom: 28, left: 44 },
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#111827',
      borderWidth: 0,
      textStyle: { color: '#ffffff', fontSize: 12 },
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: labels.length ? labels : ['暂无数据'],
      axisLine: { lineStyle: { color: '#e2e6ec' } },
      axisLabel: { color: '#707e91', fontSize: 12 },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: '#f0f2f5' } },
      axisLabel: { color: '#707e91', fontSize: 12 },
    },
    series: [
      {
        name: '请求数',
        type: 'line',
        smooth: true,
        symbol: 'circle',
        symbolSize: 5,
        lineStyle: { color: '#0f52ba', width: 2 },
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
        lineStyle: { color: '#b42318', width: 1.5, type: 'dashed' },
        itemStyle: { color: '#b42318' },
        data: errs.length ? errs : [0],
      },
    ],
  })
}

function handleResize() {
  chart?.resize()
}

onMounted(() => {
  if (!el.value) return
  chart = echarts.init(el.value)
  render()
  window.addEventListener('resize', handleResize)
})

watch(() => props.points, render, { deep: true })

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize)
  chart?.dispose()
})
</script>

<template>
  <div ref="el" class="w-full h-64"></div>
</template>

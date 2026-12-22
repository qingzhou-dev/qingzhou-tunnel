<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import { formatBytes } from '@/api'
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
  const bytesOut = props.points.map((p) => p.bytes_out)
  const bytesIn = props.points.map((p) => p.bytes_in)

  chart.setOption({
    animationDuration: 260,
    grid: { top: 32, right: 16, bottom: 26, left: 60 },
    legend: {
      top: 0,
      right: 4,
      itemWidth: 10,
      itemHeight: 10,
      icon: 'roundRect',
      textStyle: { color: '#595959', fontSize: 12 },
    },
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#1d1d1f',
      borderWidth: 0,
      padding: [8, 12],
      textStyle: { color: '#fafafa', fontSize: 12 },
      formatter: (params: Array<{ seriesName: string; value: number; color: string; axisValue: string }>) => {
        if (!params.length) return ''
        const lines = [`<div style="margin-bottom:4px;opacity:.75">${params[0].axisValue}</div>`]
        for (const p of params) {
          lines.push(
            `<div style="display:flex;align-items:center;justify-content:space-between;gap:14px">` +
              `<span><span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${p.color};margin-right:6px"></span>${p.seriesName}</span>` +
              `<span style="font-family:JetBrains Mono,monospace">${formatBytes(Number(p.value) || 0)}</span>` +
            `</div>`,
          )
        }
        return lines.join('')
      },
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: labels.length ? labels : ['暂无数据'],
      axisLine: { lineStyle: { color: '#e5e5e5' } },
      axisTick: { show: false },
      axisLabel: { color: '#737373', fontSize: 12 },
    },
    yAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: '#f4f4f5' } },
      axisLabel: {
        color: '#737373',
        fontSize: 11.5,
        formatter: (val: number) => formatBytes(val),
      },
    },
    series: [
      {
        name: '上行流量（出站）',
        type: 'line',
        smooth: true,
        symbol: 'circle',
        symbolSize: 4,
        showSymbol: false,
        lineStyle: { color: '#0051c3', width: 2 },
        itemStyle: { color: '#0051c3' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(0, 81, 195, 0.16)' },
            { offset: 1, color: 'rgba(0, 81, 195, 0.01)' },
          ]),
        },
        data: bytesOut.length ? bytesOut : [0],
      },
      {
        name: '下行流量（入站）',
        type: 'line',
        smooth: true,
        symbol: 'circle',
        symbolSize: 4,
        showSymbol: false,
        lineStyle: { color: '#15803d', width: 2 },
        itemStyle: { color: '#15803d' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(21, 128, 61, 0.14)' },
            { offset: 1, color: 'rgba(21, 128, 61, 0.01)' },
          ]),
        },
        data: bytesIn.length ? bytesIn : [0],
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
  <div ref="el" class="w-full h-60"></div>
</template>

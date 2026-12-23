<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ExternalLink, Globe, Server, Terminal } from 'lucide-vue-next'
import type { Rule, Tunnel } from '@/types'

const props = defineProps<{
  tunnel: Tunnel
  rules: Rule[]
  edgeUrl?: string
}>()

const emit = defineEmits<{
  'select-rule': [rule: Rule]
  'add-route': []
}>()

const containerRef = ref<HTMLDivElement | null>(null)
const hubRef = ref<HTMLDivElement | null>(null)
const itemRefs = ref<Record<string, HTMLElement>>({})
const hoveredId = ref<string | null>(null)
const svgSize = ref({ w: 0, h: 0 })
const paths = ref<{ id: string; d: string; enabled: boolean }[]>([])
let ro: ResizeObserver | null = null

const visibleRules = computed(() => props.rules.slice(0, 8))
const hiddenCount = computed(() => Math.max(0, props.rules.length - visibleRules.value.length))

function setItemRef(id: string, el: unknown) {
  if (el instanceof HTMLElement) {
    itemRefs.value[id] = el
  }
}

function protocolBadge(p: string) {
  switch (p) {
    case 'ssh':
      return { label: 'SSH 隧道', isTCP: true }
    case 'tcp':
      return { label: 'TCP 转发', isTCP: true }
    case 'https':
      return { label: 'HTTPS 应用', isTCP: false }
    default:
      return { label: '已发布的应用程序', isTCP: false }
  }
}

function externalHref(r: Rule): string | null {
  if (r.protocol === 'tcp' || r.protocol === 'ssh') return null
  if (r.hostname.startsWith('*.')) return null
  const baseScheme = props.edgeUrl?.startsWith('https://') ? 'https' : 'http'
  return `${baseScheme}://${r.hostname}${r.path_prefix || ''}`
}

async function computePaths() {
  await nextTick()
  const root = containerRef.value
  const hub = hubRef.value
  if (!root || !hub) {
    paths.value = []
    return
  }
  const rr = root.getBoundingClientRect()
  svgSize.value = { w: rr.width, h: rr.height }

  const hr = hub.getBoundingClientRect()
  const endX = hr.left - rr.left
  const endY = hr.top - rr.top + hr.height / 2

  const next: { id: string; d: string; enabled: boolean }[] = []
  for (const r of visibleRules.value) {
    const el = itemRefs.value[r.id]
    if (!el) continue
    const er = el.getBoundingClientRect()
    const startX = er.right - rr.left
    const startY = er.top - rr.top + er.height / 2
    const dx = Math.max(40, (endX - startX) * 0.55)
    const d = `M ${startX} ${startY} C ${startX + dx} ${startY}, ${endX - dx} ${endY}, ${endX} ${endY}`
    next.push({ id: r.id, d, enabled: r.enabled })
  }
  paths.value = next
}

watch(() => props.rules, () => computePaths(), { deep: true })
watch(() => props.tunnel.name, () => computePaths())

onMounted(() => {
  computePaths()
  if (containerRef.value) {
    ro = new ResizeObserver(() => computePaths())
    ro.observe(containerRef.value)
  }
  window.addEventListener('resize', computePaths)
})

onBeforeUnmount(() => {
  ro?.disconnect()
  window.removeEventListener('resize', computePaths)
})
</script>

<template>
  <div class="dot-grid relative w-full overflow-x-auto rounded-b-[10px]">
    <div
      v-if="!props.rules.length"
      class="py-16 px-6 text-center flex flex-col items-center justify-center gap-3"
    >
      <div class="inline-flex items-center gap-2 px-4 py-2 rounded-full bg-white border border-[#e5e5e5] shadow-xs text-[13.5px] font-medium text-[#1d1d1f]">
        <Server class="w-4 h-4 text-[#595959]" />
        <span>{{ props.tunnel.name }}</span>
      </div>
      <p class="text-[13.5px] text-[#737373]">此隧道暂未绑定任何域名路由</p>
      <button type="button" @click="emit('add-route')" class="btn-secondary">
        添加第一条路由
      </button>
    </div>

    <div
      v-else
      ref="containerRef"
      class="relative min-w-[600px] min-h-[220px] px-6 sm:px-10 py-8 flex items-center justify-center gap-20 lg:gap-28"
    >
      <!-- Smooth SVG Bézier connectors -->
      <svg
        v-if="svgSize.w > 0"
        class="pointer-events-none absolute inset-0"
        :width="svgSize.w"
        :height="svgSize.h"
      >
        <path
          v-for="p in paths"
          :key="p.id"
          :d="p.d"
          fill="none"
          :stroke="hoveredId === p.id ? '#0051c3' : p.enabled ? '#d4d4d8' : '#e5e5e5'"
          :stroke-width="hoveredId === p.id ? 2 : 1.35"
          :stroke-dasharray="p.enabled ? undefined : '4 4'"
          :opacity="hoveredId && hoveredId !== p.id ? 0.35 : 1"
          style="transition: stroke 140ms ease, opacity 140ms ease, stroke-width 140ms ease"
        />
      </svg>

      <!-- Left column: Route pills -->
      <div class="relative z-10 flex flex-col gap-3 items-end">
        <div
          v-for="r in visibleRules"
          :key="r.id"
          :ref="(el) => setItemRef(r.id, el)"
          @mouseenter="hoveredId = r.id"
          @mouseleave="hoveredId = null"
          @click="emit('select-rule', r)"
          class="group flex items-center gap-2 px-3 py-1.5 rounded-full bg-white border cursor-pointer ui-transition"
          :class="[
            hoveredId === r.id ? 'border-[#0051c3] shadow-xs' : 'border-[#d4d4d8]',
            !r.enabled ? 'opacity-60' : '',
          ]"
        >
          <a
            v-if="externalHref(r)"
            :href="externalHref(r)!"
            target="_blank"
            rel="noopener noreferrer"
            @click.stop
            class="inline-flex items-center gap-1 font-mono text-[12.5px] font-medium text-[#0051c3] hover:underline whitespace-nowrap"
          >
            <span>{{ r.hostname }}<span v-if="r.path_prefix" class="text-[#737373]">{{ r.path_prefix }}</span></span>
            <ExternalLink class="w-3 h-3 opacity-80 shrink-0" />
          </a>
          <span
            v-else
            class="inline-flex items-center gap-1 font-mono text-[12.5px] font-medium text-[#0051c3] whitespace-nowrap"
          >
            {{ r.public_port ? `:${r.public_port} · ${r.hostname}` : `${r.hostname}${r.path_prefix || ''}` }}
          </span>

          <span
            class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-[#f4f4f5] text-[#3f3f46] text-[12px] font-medium whitespace-nowrap"
          >
            <Terminal v-if="protocolBadge(r.protocol).isTCP" class="w-3 h-3 text-[#595959]" />
            <Globe v-else class="w-3 h-3 text-[#595959]" />
            <span>{{ protocolBadge(r.protocol).label }}</span>
          </span>
        </div>

        <div v-if="hiddenCount > 0" class="text-[12px] text-[#737373] pr-2">
          另有 {{ hiddenCount }} 条路由未展开，点击右上角「查看全部」
        </div>
      </div>

      <!-- Right: Central tunnel hub pill -->
      <div
        ref="hubRef"
        class="relative z-10 inline-flex items-center gap-2.5 px-5 py-3 rounded-full bg-white border border-[#d4d4d8] shadow-[0_1px_2px_rgba(0,0,0,0.04)] shrink-0"
      >
        <span
          class="w-2 h-2 rounded-full shrink-0"
          :class="props.tunnel.status === 'online' ? 'bg-[#16a34a]' : 'bg-[#a1a1aa]'"
        ></span>
        <Server class="w-4 h-4 text-[#595959] shrink-0" />
        <span class="font-semibold text-[14px] text-[#1d1d1f] whitespace-nowrap">{{ props.tunnel.name }}</span>
      </div>
    </div>
  </div>
</template>

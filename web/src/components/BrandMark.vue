<script setup lang="ts">
import { useId } from 'vue'

withDefaults(
  defineProps<{
    size?: number
  }>(),
  { size: 36 },
)

const uid = useId()
const tileId = `qz-tile-${uid}`
const keelId = `qz-keel-${uid}`
const maskId = `qz-mask-${uid}`
</script>

<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 64 64"
    fill="none"
    aria-hidden="true"
    class="shrink-0 select-none"
  >
    <defs>
      <linearGradient :id="tileId" x1="6" y1="4" x2="58" y2="60" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#0b1f44" />
        <stop offset="55%" stop-color="#0f47a8" />
        <stop offset="100%" stop-color="#1d6ff2" />
      </linearGradient>
      <linearGradient :id="keelId" x1="14" y1="32" x2="54" y2="40" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#38bdf8" />
        <stop offset="100%" stop-color="#67e8f9" />
      </linearGradient>
      <mask :id="maskId">
        <rect width="64" height="64" fill="#ffffff" />
        <path d="M9 20.5L58 32L9 43.5L18.5 32Z" fill="#000000" />
      </mask>
    </defs>
    <rect x="2" y="2" width="60" height="60" rx="16" :fill="`url(#${tileId})`" />
    <rect x="2.75" y="2.75" width="58.5" height="58.5" rx="15.25" stroke="#ffffff" stroke-opacity="0.18" stroke-width="1.5" />
    <circle
      cx="29"
      cy="32"
      r="15.5"
      stroke="#ffffff"
      stroke-opacity="0.92"
      stroke-width="6"
      :mask="`url(#${maskId})`"
    />
    <path d="M12 22.5L54 32H21.5L12 22.5Z" fill="#ffffff" />
    <path d="M12 41.5L54 32H21.5L12 41.5Z" :fill="`url(#${keelId})`" />
  </svg>
</template>

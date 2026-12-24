<script setup lang="ts">
import { AlertCircle, CheckCircle2, Info } from 'lucide-vue-next'
import { useToast } from '@/composables/useToast'

const { toasts } = useToast()
</script>

<template>
  <teleport to="body">
    <div
      class="fixed top-5 left-1/2 -translate-x-1/2 z-[100] flex flex-col items-center gap-2 pointer-events-none px-4"
      aria-live="polite"
    >
      <transition-group
        enter-active-class="transition duration-150 ease-out"
        enter-from-class="opacity-0 -translate-y-2 scale-95"
        enter-to-class="opacity-100 translate-y-0 scale-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100 translate-y-0 scale-100"
        leave-to-class="opacity-0 -translate-y-2 scale-95"
      >
        <div
          v-for="t in toasts"
          :key="t.id"
          role="status"
          class="inline-flex items-center gap-2 px-3.5 py-2 rounded-[8px] shadow-lg border text-[13px] font-medium whitespace-nowrap"
          :class="{
            'bg-[#18181b] text-white border-[#27272a]': t.type === 'success',
            'bg-[#fef3f2] text-[#b42318] border-[#fecdca]': t.type === 'error',
            'bg-white text-[#1d1d1f] border-[#e5e5e5]': t.type === 'info',
          }"
        >
          <CheckCircle2 v-if="t.type === 'success'" class="w-4 h-4 text-[#4ade80] shrink-0" />
          <AlertCircle v-else-if="t.type === 'error'" class="w-4 h-4 text-[#b42318] shrink-0" />
          <Info v-else class="w-4 h-4 text-[#0051c3] shrink-0" />
          <span>{{ t.message }}</span>
        </div>
      </transition-group>
    </div>
  </teleport>
</template>

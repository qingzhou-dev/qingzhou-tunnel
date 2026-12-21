<script setup lang="ts">
import { AlertTriangle, X } from 'lucide-vue-next'

withDefaults(
  defineProps<{
    title: string
    message: string
    confirmLabel?: string
    danger?: boolean
  }>(),
  {
    confirmLabel: '确认',
    danger: false,
  },
)

const emit = defineEmits<{
  confirm: []
  cancel: []
}>()
</script>

<template>
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/35 backdrop-blur-[2px] p-4"
    @click.self="emit('cancel')"
  >
    <div
      role="alertdialog"
      aria-modal="true"
      class="w-full max-w-[28rem] bg-white rounded-xl border border-[#e2e8f0] shadow-xl overflow-hidden"
    >
      <div class="px-6 py-4 border-b border-[#e2e8f0] flex items-center justify-between">
        <div class="flex items-center gap-2.5">
          <AlertTriangle v-if="danger" class="w-4 h-4 text-[#b42318] shrink-0" />
          <h3 class="text-[1.143rem] font-semibold text-[#0f172a]">{{ title }}</h3>
        </div>
        <button
          @click="emit('cancel')"
          aria-label="关闭"
          class="p-1.5 rounded-lg text-[#475569] hover:bg-[#eef2f6] cursor-pointer ui-transition"
        >
          <X class="w-4 h-4" />
        </button>
      </div>
      <div class="px-6 py-5 text-[1rem] text-[#475569] leading-relaxed">
        {{ message }}
      </div>
      <div class="px-6 py-3.5 bg-[#f5f7fa] border-t border-[#e2e8f0] flex justify-end gap-2.5">
        <button type="button" @click="emit('cancel')" class="btn-secondary">取消</button>
        <button
          type="button"
          @click="emit('confirm')"
          :class="danger ? 'btn-danger' : 'btn-primary'"
        >
          {{ confirmLabel }}
        </button>
      </div>
    </div>
  </div>
</template>

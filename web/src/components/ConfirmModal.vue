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
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4"
    @click.self="emit('cancel')"
  >
    <div
      role="alertdialog"
      aria-modal="true"
      class="w-full max-w-[26rem] bg-white rounded-[10px] border border-[#e5e5e5] shadow-xl overflow-hidden"
    >
      <div class="px-5 py-4 border-b border-[#e5e5e5] flex items-center justify-between">
        <div class="flex items-center gap-2">
          <AlertTriangle v-if="danger" class="w-4 h-4 text-[#b42318] shrink-0" />
          <h3 class="text-[15px] font-semibold text-[#1d1d1f]">{{ title }}</h3>
        </div>
        <button
          @click="emit('cancel')"
          aria-label="关闭"
          class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] cursor-pointer"
        >
          <X class="w-4 h-4" />
        </button>
      </div>
      <div class="px-5 py-4 text-[13.5px] text-[#595959] leading-relaxed">
        {{ message }}
      </div>
      <div class="px-5 py-3 bg-[#fafafa] border-t border-[#e5e5e5] flex justify-end gap-2">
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

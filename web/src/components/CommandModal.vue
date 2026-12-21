<script setup lang="ts">
import { ref } from 'vue'
import { Check, Copy, X } from 'lucide-vue-next'
import type { AgentCommands } from '@/types'

const props = defineProps<{
  title: string
  token: string
  commands: AgentCommands
}>()
const emit = defineEmits<{ close: [] }>()

const tab = ref<'cli' | 'docker' | 'systemd'>('cli')
const copiedKey = ref('')

async function copy(key: string, text: string) {
  await navigator.clipboard.writeText(text)
  copiedKey.value = key
  setTimeout(() => {
    if (copiedKey.value === key) copiedKey.value = ''
  }, 1800)
}
</script>

<template>
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/35 p-4" @click.self="emit('close')">
    <div class="w-full max-w-2xl bg-white rounded-xl border border-[#e2e6ec] shadow-xl overflow-hidden">
      <div class="px-6 py-4 border-b border-[#e2e6ec] flex items-center justify-between">
        <h3 class="text-[16px] font-semibold text-[#111827]">{{ props.title }}</h3>
        <button @click="emit('close')" class="p-1.5 rounded-lg text-[#526072] hover:bg-[#f0f2f5] cursor-pointer">
          <X class="w-4 h-4" />
        </button>
      </div>

      <div class="p-6 space-y-5">
        <p class="text-[13px] text-[#a15c07] bg-[#fffbeb] border border-[#fde68a] rounded-lg px-3.5 py-2.5">
          Token 明文仅显示这一次，请妥善保存；若遗失可在隧道列表重新轮换。
        </p>

        <div>
          <div class="flex items-center justify-between mb-1.5">
            <span class="text-[13px] font-medium text-[#526072]">Tunnel Token</span>
            <button
              @click="copy('token', props.token)"
              class="inline-flex items-center gap-1 text-[13px] font-medium text-[#0f52ba] cursor-pointer"
            >
              <Check v-if="copiedKey === 'token'" class="w-3.5 h-3.5" />
              <Copy v-else class="w-3.5 h-3.5" />
              <span>{{ copiedKey === 'token' ? '已复制' : '复制' }}</span>
            </button>
          </div>
          <pre class="font-mono text-[12px] bg-[#f6f7f9] border border-[#e2e6ec] rounded-lg p-3 overflow-x-auto text-[#111827]">{{ props.token }}</pre>
        </div>

        <div>
          <div class="flex items-center justify-between border-b border-[#e2e6ec] mb-3">
            <div class="flex gap-5">
              <button
                v-for="item in [
                  { k: 'cli', label: '命令行' },
                  { k: 'docker', label: 'Docker' },
                  { k: 'systemd', label: 'systemd' },
                ]"
                :key="item.k"
                @click="tab = item.k as 'cli' | 'docker' | 'systemd'"
                class="pb-2 text-[13px] font-medium border-b-2 -mb-px cursor-pointer ui-transition"
                :class="tab === item.k ? 'border-[#0f52ba] text-[#0f52ba]' : 'border-transparent text-[#526072] hover:text-[#111827]'"
              >
                {{ item.label }}
              </button>
            </div>
            <button
              @click="copy(tab, props.commands[tab])"
              class="inline-flex items-center gap-1 text-[13px] font-medium text-[#0f52ba] pb-2 cursor-pointer"
            >
              <Check v-if="copiedKey === tab" class="w-3.5 h-3.5" />
              <Copy v-else class="w-3.5 h-3.5" />
              <span>{{ copiedKey === tab ? '已复制' : '复制命令' }}</span>
            </button>
          </div>
          <pre class="font-mono text-[12px] leading-relaxed bg-[#111827] text-[#f3f4f6] rounded-lg p-4 overflow-x-auto whitespace-pre-wrap break-all">{{ props.commands[tab] }}</pre>
        </div>
      </div>

      <div class="px-6 py-3.5 bg-[#f6f7f9] border-t border-[#e2e6ec] flex justify-end">
        <button @click="emit('close')" class="btn-primary">我已保存，关闭</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ArrowUpRight, Check, Copy, X } from 'lucide-vue-next'
import type { AgentCommands } from '@/types'

const props = defineProps<{
  title: string
  token: string
  commands: AgentCommands
}>()
const emit = defineEmits<{ close: []; 'go-routes': [] }>()

type CommandTab =
  | 'download_linux_amd64'
  | 'download_linux_arm64'
  | 'download_darwin_arm64'
  | 'download_windows'
  | 'cli'
  | 'docker'
  | 'systemd'

const tabs: { k: CommandTab; label: string }[] = [
  { k: 'download_linux_amd64', label: 'Linux (x64)' },
  { k: 'download_linux_arm64', label: 'Linux (ARM64)' },
  { k: 'download_darwin_arm64', label: '苹果 macOS' },
  { k: 'download_windows', label: 'Windows' },
  { k: 'cli', label: '仅启动命令' },
  { k: 'docker', label: '容器运行' },
  { k: 'systemd', label: '系统服务' },
]

const tab = ref<CommandTab>('download_linux_amd64')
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
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/35 backdrop-blur-[2px] p-4"
    @click.self="emit('close')"
  >
    <div
      role="dialog"
      aria-modal="true"
      class="w-full max-w-[48rem] bg-white rounded-xl border border-[#e2e8f0] shadow-xl overflow-hidden"
    >
      <div class="px-6 py-4 border-b border-[#e2e8f0] flex items-center justify-between">
        <h3 class="text-[1.143rem] font-semibold text-[#0f172a]">{{ props.title }}</h3>
        <button
          @click="emit('close')"
          aria-label="关闭"
          class="p-1.5 rounded-lg text-[#475569] hover:bg-[#eef2f6] cursor-pointer ui-transition"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <div class="p-6 space-y-5">
        <p class="text-[0.9375rem] text-[#a15c07] bg-[#fffbeb] border border-[#fde68a] rounded-lg px-3.5 py-2.5">
          连接密钥明文仅显示这一次，请妥善保存；若遗失可在隧道列表重新轮换密钥。
        </p>

        <div>
          <div class="flex items-center justify-between mb-1.5">
            <span class="text-[0.9375rem] font-medium text-[#475569]">隧道连接密钥</span>
            <button
              @click="copy('token', props.token)"
              class="inline-flex items-center gap-1.5 text-[0.9375rem] font-medium text-[#0f52ba] hover:text-[#0a3f94] cursor-pointer ui-transition"
            >
              <Check v-if="copiedKey === 'token'" class="w-3.5 h-3.5" />
              <Copy v-else class="w-3.5 h-3.5" />
              <span>{{ copiedKey === 'token' ? '已复制' : '复制' }}</span>
            </button>
          </div>
          <pre class="font-mono text-[0.9375rem] bg-[#f5f7fa] border border-[#e2e8f0] rounded-lg p-3 overflow-x-auto text-[#0f172a]">{{ props.token }}</pre>
        </div>

        <div>
          <div class="flex flex-wrap items-center justify-between gap-3 border-b border-[#e2e8f0] mb-3">
            <div role="tablist" class="flex flex-wrap gap-4">
              <button
                v-for="item in tabs"
                :key="item.k"
                role="tab"
                :aria-selected="tab === item.k"
                @click="tab = item.k"
                class="pb-2.5 text-[0.9375rem] font-medium border-b-2 -mb-px cursor-pointer ui-transition whitespace-nowrap"
                :class="tab === item.k ? 'border-[#0f52ba] text-[#0f52ba]' : 'border-transparent text-[#475569] hover:text-[#0f172a]'"
              >
                {{ item.label }}
              </button>
            </div>
            <button
              @click="copy(tab, props.commands[tab])"
              class="inline-flex items-center gap-1.5 text-[0.9375rem] font-medium text-[#0f52ba] hover:text-[#0a3f94] pb-2.5 cursor-pointer ui-transition shrink-0"
            >
              <Check v-if="copiedKey === tab" class="w-3.5 h-3.5" />
              <Copy v-else class="w-3.5 h-3.5" />
              <span>{{ copiedKey === tab ? '已复制' : '复制命令' }}</span>
            </button>
          </div>
          <pre class="font-mono text-[0.9375rem] leading-relaxed bg-[#0f172a] text-[#f8fafc] rounded-lg p-4 overflow-x-auto whitespace-pre-wrap break-all">{{ props.commands[tab] }}</pre>
        </div>
      </div>

      <div class="px-6 py-3.5 bg-[#f5f7fa] border-t border-[#e2e8f0] flex items-center justify-between gap-3">
        <button @click="emit('go-routes')" class="btn-secondary">
          <span>前往配置路由</span>
          <ArrowUpRight class="w-4 h-4" />
        </button>
        <button @click="emit('close')" class="btn-primary">我已保存，关闭</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { ArrowUpRight, Check, Copy, X } from 'lucide-vue-next'
import type { AgentCommands } from '@/types'
import { copyToClipboard } from '@/composables/useToast'

const props = defineProps<{
  title: string
  token: string
  commands: AgentCommands
  notice?: string
}>()
const emit = defineEmits<{ close: []; 'go-routes': [] }>()

type CommandTab =
  | 'download_linux_amd64'
  | 'download_linux_arm64'
  | 'download_darwin_arm64'
  | 'download_darwin_amd64'
  | 'download_windows'
  | 'service'
  | 'cli'

const tabs: { k: CommandTab; label: string }[] = [
  { k: 'download_linux_amd64', label: 'Linux (x64)' },
  { k: 'download_linux_arm64', label: 'Linux (ARM64)' },
  { k: 'download_darwin_arm64', label: 'macOS (Apple 芯片)' },
  { k: 'download_darwin_amd64', label: 'macOS (Intel)' },
  { k: 'download_windows', label: 'Windows' },
  { k: 'service', label: '服务管理' },
  { k: 'cli', label: '前台运行' },
]

const tab = ref<CommandTab>('download_linux_amd64')
const copiedKey = ref('')

const tabHint = computed(() => {
  switch (tab.value) {
    case 'download_linux_amd64':
    case 'download_linux_arm64':
      return '会自动注册 systemd 服务并立即启动，实现开机自启（root 用户可省略 sudo）。'
    case 'download_darwin_arm64':
    case 'download_darwin_amd64':
      return '默认注册为当前用户 LaunchAgent（登录自启，无需 sudo）；如需系统开机自启，请加 sudo 运行。'
    case 'download_windows':
      return '请以管理员身份打开 PowerShell 执行，会自动注册为系统开机自启计划任务并立即启动。'
    case 'service':
      return '同一台机器部署多个隧道时，可给 install / status / uninstall 加上 --name <服务名> 区分。'
    case 'cli':
      return '仅在前台运行，适合临时调试；关闭终端或重启后不会自动恢复。'
    default:
      return ''
  }
})

async function copy(key: string, text: string) {
  const label = key === 'token' ? '隧道令牌' : '命令'
  const ok = await copyToClipboard(text, label)
  if (!ok) return
  copiedKey.value = key
  setTimeout(() => {
    if (copiedKey.value === key) copiedKey.value = ''
  }, 1800)
}
</script>

<template>
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4"
    @click.self="emit('close')"
  >
    <div
      role="dialog"
      aria-modal="true"
      class="w-full max-w-[46rem] bg-white rounded-[10px] border border-[#e5e5e5] shadow-xl overflow-hidden"
    >
      <div class="px-5 py-4 border-b border-[#e5e5e5] flex items-center justify-between">
        <h3 class="text-[15px] font-semibold text-[#1d1d1f]">{{ props.title }}</h3>
        <button
          @click="emit('close')"
          aria-label="关闭"
          class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] cursor-pointer"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <div class="p-5 space-y-4">
        <p
          v-if="props.notice"
          class="text-[13px] text-[#595959] bg-[#fafafa] border border-[#e5e5e5] rounded-[7px] px-3.5 py-2"
        >
          {{ props.notice }}
        </p>

        <div>
          <div class="flex items-center justify-between mb-1.5">
            <span class="text-[12.5px] font-medium text-[#595959]">隧道令牌</span>
            <button
              @click="copy('token', props.token)"
              class="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-[#0051c3] hover:text-[#003c91] cursor-pointer"
            >
              <Check v-if="copiedKey === 'token'" class="w-3.5 h-3.5" />
              <Copy v-else class="w-3.5 h-3.5" />
              <span>{{ copiedKey === 'token' ? '已复制' : '复制' }}</span>
            </button>
          </div>
          <pre class="font-mono text-[12px] bg-[#fafafa] border border-[#e5e5e5] rounded-[7px] p-3 overflow-x-auto text-[#1d1d1f]">{{ props.token }}</pre>
        </div>

        <div>
          <div class="flex flex-wrap items-center justify-between gap-3 border-b border-[#e5e5e5] mb-3">
            <div role="tablist" class="flex flex-wrap gap-4">
              <button
                v-for="item in tabs"
                :key="item.k"
                role="tab"
                :aria-selected="tab === item.k"
                @click="tab = item.k"
                class="pb-2 text-[12.5px] font-medium border-b-2 -mb-px cursor-pointer ui-transition whitespace-nowrap"
                :class="tab === item.k ? 'border-[#0051c3] text-[#0051c3]' : 'border-transparent text-[#595959] hover:text-[#1d1d1f]'"
              >
                {{ item.label }}
              </button>
            </div>
            <button
              @click="copy(tab, props.commands[tab])"
              class="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-[#0051c3] hover:text-[#003c91] pb-2 cursor-pointer shrink-0"
            >
              <Check v-if="copiedKey === tab" class="w-3.5 h-3.5" />
              <Copy v-else class="w-3.5 h-3.5" />
              <span>{{ copiedKey === tab ? '已复制' : '复制命令' }}</span>
            </button>
          </div>
          <pre class="font-mono text-[12px] leading-relaxed bg-[#18181b] text-[#f4f4f5] rounded-[7px] p-3.5 overflow-x-auto whitespace-pre-wrap break-all">{{ props.commands[tab] }}</pre>
          <p v-if="tabHint" class="mt-2 text-[12px] text-[#737373] leading-relaxed">
            {{ tabHint }}
          </p>
        </div>
      </div>

      <div class="px-5 py-3 bg-[#fafafa] border-t border-[#e5e5e5] flex items-center justify-between gap-3">
        <button @click="emit('go-routes')" class="btn-secondary">
          <span>前往配置路由</span>
          <ArrowUpRight class="w-4 h-4" />
        </button>
        <button @click="emit('close')" class="btn-primary">完成</button>
      </div>
    </div>
  </div>
</template>

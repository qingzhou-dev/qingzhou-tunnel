<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Check, Copy } from 'lucide-vue-next'
import { api } from '@/api'
import type { Settings } from '@/types'

const settings = ref<Settings>({
  base_domain: '',
  panel_host: '',
  public_edge_url: '',
  public_tunnel_addr: '',
  acme_email: '',
  tls_mode: 'http',
  default_not_found_msg: '',
})
const fingerprint = ref('')
const savedMsg = ref('')
const copied = ref(false)

const oldPassword = ref('')
const newPassword = ref('')
const pwMsg = ref('')
const pwErr = ref('')

async function load() {
  const res = await api.getSettings()
  settings.value = res.settings
  fingerprint.value = res.server_fingerprint
}

async function save() {
  savedMsg.value = ''
  await api.saveSettings(settings.value)
  savedMsg.value = '已保存设置'
  setTimeout(() => (savedMsg.value = ''), 2500)
}

async function updatePassword() {
  pwMsg.value = ''
  pwErr.value = ''
  try {
    await api.changePassword(oldPassword.value, newPassword.value)
    oldPassword.value = ''
    newPassword.value = ''
    pwMsg.value = '密码已更新'
  } catch (e) {
    pwErr.value = e instanceof Error ? e.message : '修改失败'
  }
}

async function copyFP() {
  await navigator.clipboard.writeText(fingerprint.value)
  copied.value = true
  setTimeout(() => (copied.value = false), 1500)
}

onMounted(load)
</script>

<template>
  <div class="space-y-6 max-w-3xl">
    <div>
      <h1 class="text-[24px] font-semibold tracking-tight text-[#111827]">系统设置</h1>
      <p class="text-[14px] text-[#526072] mt-1">配置公网隧道接入地址、证书指纹与管理员安全选项</p>
    </div>

    <section class="bg-white border border-[#e2e6ec] rounded-xl p-6 space-y-5">
      <h2 class="text-[16px] font-semibold text-[#111827]">公网接入信息</h2>

      <form @submit.prevent="save" class="space-y-4">
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label class="block text-[13px] font-medium text-[#526072] mb-1.5">隧道接入地址（Agent --server）</label>
            <input v-model="settings.public_tunnel_addr" placeholder="tunnel.example.com:7844" class="input-base font-mono" />
          </div>
          <div>
            <label class="block text-[13px] font-medium text-[#526072] mb-1.5">公网边缘 URL（TCP/SSH --edge）</label>
            <input v-model="settings.public_edge_url" placeholder="https://tunnel.example.com" class="input-base font-mono" />
          </div>
        </div>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label class="block text-[13px] font-medium text-[#526072] mb-1.5">默认根域名</label>
            <input v-model="settings.base_domain" placeholder="example.com" class="input-base font-mono" />
          </div>
          <div>
            <label class="block text-[13px] font-medium text-[#526072] mb-1.5">ACME 邮箱</label>
            <input v-model="settings.acme_email" type="email" placeholder="admin@example.com" class="input-base" />
          </div>
        </div>

        <div class="flex items-center gap-3 pt-2">
          <button type="submit" class="btn-primary">保存设置</button>
          <span v-if="savedMsg" class="text-[13px] text-[#0d7a4e]">{{ savedMsg }}</span>
        </div>
      </form>

      <div v-if="fingerprint" class="pt-4 border-t border-[#e2e6ec]">
        <div class="flex items-center justify-between mb-1.5">
          <span class="text-[13px] font-medium text-[#526072]">隧道 TLS 证书指纹（SHA-256 Pinning）</span>
          <button @click="copyFP" class="inline-flex items-center gap-1 text-[13px] font-medium text-[#0f52ba] cursor-pointer">
            <Check v-if="copied" class="w-3.5 h-3.5" />
            <Copy v-else class="w-3.5 h-3.5" />
            <span>{{ copied ? '已复制' : '复制' }}</span>
          </button>
        </div>
        <pre class="font-mono text-[12px] bg-[#f6f7f9] border border-[#e2e6ec] rounded-lg p-3 overflow-x-auto text-[#111827]">{{ fingerprint }}</pre>
      </div>
    </section>

    <section class="bg-white border border-[#e2e6ec] rounded-xl p-6 space-y-4">
      <h2 class="text-[16px] font-semibold text-[#111827]">修改管理员密码</h2>
      <form @submit.prevent="updatePassword" class="space-y-4 max-w-sm">
        <div>
          <label class="block text-[13px] font-medium text-[#526072] mb-1.5">当前密码</label>
          <input v-model="oldPassword" type="password" required class="input-base" />
        </div>
        <div>
          <label class="block text-[13px] font-medium text-[#526072] mb-1.5">新密码（至少 6 位）</label>
          <input v-model="newPassword" type="password" required minlength="6" class="input-base" />
        </div>
        <p v-if="pwErr" class="text-[13px] text-[#b42318]">{{ pwErr }}</p>
        <p v-if="pwMsg" class="text-[13px] text-[#0d7a4e]">{{ pwMsg }}</p>
        <button type="submit" class="btn-secondary">更新密码</button>
      </form>
    </section>
  </div>
</template>

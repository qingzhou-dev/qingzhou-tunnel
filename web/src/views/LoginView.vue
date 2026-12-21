<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()

const username = ref('admin')
const password = ref('')
const loading = ref(false)
const error = ref('')

async function handleSubmit() {
  error.value = ''
  loading.value = true
  try {
    await auth.login(username.value, password.value)
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
    router.push(redirect)
  } catch (e) {
    error.value = e instanceof Error ? e.message : '登录失败'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-[#f6f7f9] px-4">
    <div class="w-full max-w-sm bg-white border border-[#e2e6ec] rounded-xl p-8">
      <div class="flex items-center gap-3 mb-6">
        <div class="w-9 h-9 rounded-lg bg-[#0f52ba] text-white flex items-center justify-center font-semibold text-base">
          轻
        </div>
        <div>
          <h1 class="text-[20px] font-semibold tracking-tight text-[#111827]">轻舟隧道</h1>
          <p class="text-[13px] text-[#707e91]">Qingzhou Tunnel 控制台</p>
        </div>
      </div>

      <form @submit.prevent="handleSubmit" class="space-y-4">
        <div>
          <label class="block text-[13px] font-medium text-[#526072] mb-1.5">用户名</label>
          <input v-model="username" type="text" required autocomplete="username" class="input-base" />
        </div>
        <div>
          <label class="block text-[13px] font-medium text-[#526072] mb-1.5">密码</label>
          <input
            v-model="password"
            type="password"
            required
            autocomplete="current-password"
            placeholder="请输入管理员密码"
            class="input-base"
          />
        </div>

        <p v-if="error" class="text-[13px] text-[#b42318] bg-[#fef3f2] border border-[#fecdca] rounded-lg px-3 py-2">
          {{ error }}
        </p>

        <button type="submit" :disabled="loading" class="btn-primary w-full py-2.5">
          {{ loading ? '正在登录...' : '登录控制台' }}
        </button>
      </form>
    </div>
  </div>
</template>

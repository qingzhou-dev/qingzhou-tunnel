<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Eye, EyeOff, Lock } from 'lucide-vue-next'
import { ApiError } from '@/api'
import { useAuthStore } from '@/stores/auth'
import BrandMark from '@/components/BrandMark.vue'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()

const username = ref('')
const password = ref('')
const showPassword = ref(false)
const loading = ref(false)
const error = ref('')
const expired = computed(() => route.query.expired === '1' && !error.value)

async function handleSubmit() {
  error.value = ''
  loading.value = true
  try {
    await auth.login(username.value, password.value)
    const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/')
      ? route.query.redirect
      : '/'
    router.replace(redirect)
  } catch (e) {
    if (e instanceof ApiError) {
      if (e.status === 429) {
        error.value = e.retryAfter
          ? `登录失败次数过多，已临时锁定，请 ${e.retryAfter} 秒后重试`
          : '登录尝试过于频繁，请稍后再试'
      } else if (e.status === 401) {
        error.value = '用户名或密码错误'
      } else {
        error.value = e.message
      }
    } else {
      error.value = e instanceof Error ? e.message : '登录失败'
    }
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="min-h-screen login-backdrop flex items-center justify-center px-4 py-10">
    <div class="w-full max-w-[390px] bg-white border border-[#e5e5e5] rounded-[12px] shadow-[0_4px_24px_rgba(0,0,0,0.05)] p-8">
      <div class="flex items-center gap-3 mb-6">
        <BrandMark :size="38" />
        <div>
          <h1 class="text-[19px] font-semibold tracking-tight text-[#1d1d1f] leading-tight">轻舟隧道</h1>
          <p class="text-[13px] text-[#737373]">内网穿透管理控制台</p>
        </div>
      </div>

      <form @submit.prevent="handleSubmit" class="space-y-4">
        <div>
          <label for="login-username" class="block text-[12.5px] font-medium text-[#595959] mb-1.5">用户名</label>
          <input id="login-username" v-model="username" type="text" required autofocus autocomplete="username" placeholder="请输入用户名" class="input-base" />
        </div>
        <div>
          <label for="login-password" class="block text-[12.5px] font-medium text-[#595959] mb-1.5">密码</label>
          <div class="relative">
            <input
              id="login-password"
              v-model="password"
              :type="showPassword ? 'text' : 'password'"
              required
              autocomplete="current-password"
              placeholder="请输入管理员密码"
              class="input-base pr-10"
            />
            <button
              type="button"
              @click="showPassword = !showPassword"
              class="absolute inset-y-0 right-0 px-3 flex items-center text-[#737373] hover:text-[#1d1d1f] cursor-pointer"
            >
              <EyeOff v-if="showPassword" class="w-4 h-4" />
              <Eye v-else class="w-4 h-4" />
            </button>
          </div>
        </div>

        <p v-if="expired" role="status" class="text-[13px] text-[#b45309] bg-[#fef3c7]/60 border border-[#fde68a] rounded-[7px] px-3 py-2">
          登录状态已失效，请重新登录
        </p>

        <p v-if="error" role="alert" class="text-[13px] text-[#b42318] bg-[#fef3f2] border border-[#fecdca] rounded-[7px] px-3 py-2">
          {{ error }}
        </p>

        <button type="submit" :disabled="loading" class="btn-primary w-full py-2.5">
          <Lock class="w-4 h-4" />
          <span>{{ loading ? '正在验证...' : '登录控制台' }}</span>
        </button>
      </form>
    </div>
  </div>
</template>

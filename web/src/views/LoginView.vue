<script setup lang="ts">
import { ref } from 'vue'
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

async function handleSubmit() {
  error.value = ''
  loading.value = true
  try {
    await auth.login(username.value, password.value)
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
    router.push(redirect)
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
    <div class="w-full max-w-[27.5rem] 2xl:max-w-[30rem]">
      <div class="bg-white border border-[#e2e8f0] rounded-2xl shadow-[0_14px_40px_-14px_rgba(15,23,42,0.12)] p-8 sm:p-9">
        <div class="flex items-center gap-4 mb-7">
          <BrandMark :size="48" />
          <div>
            <h1 class="text-[1.6rem] font-semibold tracking-[-0.025em] text-[#0f172a] leading-tight">
              轻舟隧道
            </h1>
            <p class="text-[0.9375rem] text-[#475569] mt-0.5">内网穿透管理控制台</p>
          </div>
        </div>

        <form @submit.prevent="handleSubmit" class="space-y-4">
          <div>
            <label for="login-username" class="block text-[0.9375rem] font-medium text-[#475569] mb-1.5">
              用户名
            </label>
            <input
              id="login-username"
              v-model="username"
              type="text"
              required
              autofocus
              autocomplete="username"
              placeholder="请输入用户名"
              class="input-base"
            />
          </div>

          <div>
            <label for="login-password" class="block text-[0.9375rem] font-medium text-[#475569] mb-1.5">
              密码
            </label>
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
                :aria-label="showPassword ? '隐藏密码' : '显示密码'"
                class="absolute inset-y-0 right-0 px-3 flex items-center text-[#64748b] hover:text-[#0f172a] cursor-pointer ui-transition"
              >
                <EyeOff v-if="showPassword" class="w-[1.1rem] h-[1.1rem]" />
                <Eye v-else class="w-[1.1rem] h-[1.1rem]" />
              </button>
            </div>
          </div>

          <p
            v-if="error"
            role="alert"
            class="text-[0.9375rem] text-[#b42318] bg-[#fef3f2] border border-[#fecdca] rounded-lg px-3.5 py-2.5"
          >
            {{ error }}
          </p>

          <button type="submit" :disabled="loading" class="btn-primary w-full py-2.5 mt-1">
            <Lock class="w-4 h-4" />
            <span>{{ loading ? '正在验证...' : '登录控制台' }}</span>
          </button>
        </form>
      </div>
    </div>
  </div>
</template>

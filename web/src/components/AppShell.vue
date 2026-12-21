<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Activity,
  GitBranch,
  Globe,
  LayoutDashboard,
  LogOut,
  Menu,
  Settings,
  ShieldCheck,
  X,
} from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'
import BrandMark from '@/components/BrandMark.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const mobileOpen = ref(false)

const navItems = [
  { name: 'dashboard', to: '/', label: '概览', icon: LayoutDashboard },
  { name: 'tunnels', to: '/tunnels', label: '隧道', icon: GitBranch },
  { name: 'routes', to: '/routes', label: '域名与路由', icon: Globe },
  { name: 'inspector', to: '/inspector', label: '实时请求', icon: Activity },
  { name: 'audit', to: '/audit', label: '审计日志', icon: ShieldCheck },
  { name: 'settings', to: '/settings', label: '系统设置', icon: Settings },
]

const userInitial = computed(() => {
  const name = auth.user?.username?.trim()
  return name ? name[0].toUpperCase() : 'U'
})

async function handleLogout() {
  await auth.logout()
  router.push('/login')
}
</script>

<template>
  <div class="min-h-screen flex bg-[#f5f7fa] text-[#0f172a]">
    <!-- Desktop Sidebar -->
    <aside class="hidden md:flex md:flex-col md:w-64 2xl:w-72 md:fixed md:inset-y-0 bg-white border-r border-[#e2e8f0]">
      <div class="h-[4.25rem] px-5 flex items-center gap-3 border-b border-[#e2e8f0]">
        <BrandMark :size="38" />
        <div class="leading-tight min-w-0">
          <div class="font-bold text-[1.2rem] tracking-[-0.02em] text-[#0f172a] truncate">轻舟隧道</div>
          <div class="text-[0.9375rem] text-[#64748b] truncate">内网穿透控制台</div>
        </div>
      </div>

      <nav class="flex-1 px-3.5 py-4 space-y-1" aria-label="主导航">
        <router-link
          v-for="item in navItems"
          :key="item.name"
          :to="item.to"
          class="group relative flex items-center gap-3 px-3.5 py-2.5 rounded-lg text-[1rem] font-medium ui-transition"
          :class="
            route.name === item.name
              ? 'bg-[#eef4ff] text-[#0f52ba]'
              : 'text-[#475569] hover:bg-[#eef2f6] hover:text-[#0f172a]'
          "
        >
          <span
            v-if="route.name === item.name"
            class="absolute left-0 top-2 bottom-2 w-[3px] rounded-r bg-[#0f52ba]"
          ></span>
          <component :is="item.icon" class="w-[1.125rem] h-[1.125rem] shrink-0" />
          <span>{{ item.label }}</span>
        </router-link>
      </nav>

      <div class="p-4 border-t border-[#e2e8f0] flex items-center justify-between gap-2">
        <div class="flex items-center gap-2.5 min-w-0">
          <div
            class="w-9 h-9 rounded-full bg-[#eef4ff] text-[#0f52ba] font-semibold text-[0.9375rem] flex items-center justify-center shrink-0"
          >
            {{ userInitial }}
          </div>
          <div class="min-w-0">
            <div class="text-[1rem] font-medium text-[#0f172a] truncate">{{ auth.user?.username }}</div>
            <div class="text-[0.9375rem] text-[#64748b]">管理员</div>
          </div>
        </div>
        <button
          @click="handleLogout"
          class="p-2 rounded-lg text-[#475569] hover:bg-[#eef2f6] hover:text-[#0f172a] cursor-pointer ui-transition"
          title="退出登录"
          aria-label="退出登录"
        >
          <LogOut class="w-[1.1rem] h-[1.1rem]" />
        </button>
      </div>
    </aside>

    <!-- Mobile Top Bar -->
    <header class="md:hidden fixed top-0 inset-x-0 z-30 h-14 bg-white border-b border-[#e2e8f0] px-4 flex items-center justify-between">
      <div class="flex items-center gap-2.5">
        <BrandMark :size="30" />
        <span class="font-bold text-[1.14rem] tracking-[-0.02em] text-[#0f172a]">轻舟隧道</span>
      </div>
      <button
        @click="mobileOpen = !mobileOpen"
        aria-label="打开导航菜单"
        class="p-2 rounded-lg text-[#475569] hover:bg-[#eef2f6] cursor-pointer ui-transition"
      >
        <X v-if="mobileOpen" class="w-5 h-5" />
        <Menu v-else class="w-5 h-5" />
      </button>
    </header>

    <!-- Mobile Drawer -->
    <div
      v-if="mobileOpen"
      class="md:hidden fixed inset-0 z-20 bg-slate-950/30 pt-14"
      @click.self="mobileOpen = false"
    >
      <nav class="bg-white border-b border-[#e2e8f0] p-3 space-y-1 shadow-lg">
        <router-link
          v-for="item in navItems"
          :key="item.name"
          :to="item.to"
          @click="mobileOpen = false"
          class="flex items-center gap-2.5 px-3 py-2.5 rounded-lg text-[1rem] font-medium ui-transition"
          :class="
            route.name === item.name
              ? 'bg-[#eef4ff] text-[#0f52ba]'
              : 'text-[#475569] hover:bg-[#eef2f6]'
          "
        >
          <component :is="item.icon" class="w-4 h-4" />
          <span>{{ item.label }}</span>
        </router-link>
        <div class="pt-2 mt-2 border-t border-[#e2e8f0]">
          <button
            @click="handleLogout"
            class="w-full flex items-center gap-2.5 px-3 py-2.5 rounded-lg text-[1rem] font-medium text-[#b42318] hover:bg-[#fef3f2] cursor-pointer ui-transition"
          >
            <LogOut class="w-4 h-4" />
            <span>退出登录</span>
          </button>
        </div>
      </nav>
    </div>

    <!-- Main Workspace -->
    <main class="flex-1 md:pl-64 2xl:pl-72 pt-14 md:pt-0 min-w-0">
      <div class="w-full max-w-[1680px] mx-auto px-4 sm:px-8 xl:px-10 2xl:px-12 py-6 sm:py-8 2xl:py-10">
        <router-view />
      </div>
    </main>
  </div>
</template>

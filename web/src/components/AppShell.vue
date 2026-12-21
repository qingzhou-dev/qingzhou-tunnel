<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Activity,
  GitBranch,
  Globe,
  LayoutDashboard,
  LogOut,
  Menu,
  Settings,
  X,
} from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const mobileOpen = ref(false)

const navItems = [
  { name: 'dashboard', to: '/', label: '概览', icon: LayoutDashboard },
  { name: 'tunnels', to: '/tunnels', label: '隧道', icon: GitBranch },
  { name: 'routes', to: '/routes', label: '域名与路由', icon: Globe },
  { name: 'inspector', to: '/inspector', label: '实时请求', icon: Activity },
  { name: 'settings', to: '/settings', label: '系统设置', icon: Settings },
]

async function handleLogout() {
  await auth.logout()
  router.push('/login')
}
</script>

<template>
  <div class="min-h-screen flex bg-[#f6f7f9] text-[#111827]">
    <!-- Desktop Sidebar -->
    <aside class="hidden md:flex md:flex-col md:w-60 md:fixed md:inset-y-0 bg-white border-r border-[#e2e6ec]">
      <div class="h-16 px-5 flex items-center gap-2.5 border-b border-[#e2e6ec]">
        <div class="w-8 h-8 rounded-lg bg-[#0f52ba] text-white flex items-center justify-center font-semibold text-sm">
          轻
        </div>
        <div class="leading-tight">
          <div class="font-semibold text-[15px] tracking-tight text-[#111827]">轻舟隧道</div>
          <div class="text-[12px] text-[#707e91]">Qingzhou Tunnel</div>
        </div>
      </div>

      <nav class="flex-1 px-3 py-4 space-y-0.5">
        <router-link
          v-for="item in navItems"
          :key="item.name"
          :to="item.to"
          class="flex items-center gap-2.5 px-3 py-2 rounded-lg text-[14px] font-medium ui-transition"
          :class="
            route.name === item.name
              ? 'bg-[#eef4ff] text-[#0f52ba]'
              : 'text-[#526072] hover:bg-[#f0f2f5] hover:text-[#111827]'
          "
        >
          <component :is="item.icon" class="w-4 h-4 shrink-0" />
          <span>{{ item.label }}</span>
        </router-link>
      </nav>

      <div class="p-3 border-t border-[#e2e6ec] flex items-center justify-between gap-2">
        <div class="min-w-0 px-2">
          <div class="text-[13px] font-medium text-[#111827] truncate">{{ auth.user?.username }}</div>
          <div class="text-[12px] text-[#707e91]">管理员</div>
        </div>
        <button
          @click="handleLogout"
          class="p-2 rounded-lg text-[#526072] hover:bg-[#f0f2f5] hover:text-[#111827] cursor-pointer ui-transition"
          title="退出登录"
        >
          <LogOut class="w-4 h-4" />
        </button>
      </div>
    </aside>

    <!-- Mobile Top Bar -->
    <div class="md:hidden fixed top-0 inset-x-0 z-30 h-14 bg-white border-b border-[#e2e6ec] px-4 flex items-center justify-between">
      <div class="flex items-center gap-2">
        <div class="w-7 h-7 rounded-md bg-[#0f52ba] text-white flex items-center justify-center font-semibold text-xs">
          轻
        </div>
        <span class="font-semibold text-[15px]">轻舟隧道</span>
      </div>
      <button @click="mobileOpen = !mobileOpen" class="p-2 rounded-lg text-[#526072] cursor-pointer">
        <X v-if="mobileOpen" class="w-5 h-5" />
        <Menu v-else class="w-5 h-5" />
      </button>
    </div>

    <!-- Mobile Drawer -->
    <div v-if="mobileOpen" class="md:hidden fixed inset-0 z-20 bg-black/25 pt-14" @click.self="mobileOpen = false">
      <nav class="bg-white border-b border-[#e2e6ec] p-3 space-y-1">
        <router-link
          v-for="item in navItems"
          :key="item.name"
          :to="item.to"
          @click="mobileOpen = false"
          class="flex items-center gap-2.5 px-3 py-2.5 rounded-lg text-[14px] font-medium"
          :class="
            route.name === item.name
              ? 'bg-[#eef4ff] text-[#0f52ba]'
              : 'text-[#526072]'
          "
        >
          <component :is="item.icon" class="w-4 h-4" />
          <span>{{ item.label }}</span>
        </router-link>
        <button
          @click="handleLogout"
          class="w-full flex items-center gap-2.5 px-3 py-2.5 rounded-lg text-[14px] font-medium text-[#b42318]"
        >
          <LogOut class="w-4 h-4" />
          <span>退出登录</span>
        </button>
      </nav>
    </div>

    <!-- Main Workspace -->
    <main class="flex-1 md:pl-60 pt-14 md:pt-0 min-w-0">
      <div class="max-w-6xl mx-auto px-4 sm:px-8 py-6 sm:py-8">
        <router-view />
      </div>
    </main>
  </div>
</template>

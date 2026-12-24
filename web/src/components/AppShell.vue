<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Activity,
  ChevronDown,
  Globe,
  LayoutDashboard,
  LogOut,
  Menu,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Settings,
  ShieldCheck,
  X,
} from 'lucide-vue-next'
import { api } from '@/api'
import { useAuthStore } from '@/stores/auth'
import BrandMark from '@/components/BrandMark.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const mobileOpen = ref(false)
const collapsed = ref(false)
const networkOpen = ref(true)

const userInitial = computed(() => {
  const name = auth.user?.username?.trim()
  return name ? name[0].toUpperCase() : 'A'
})

const isTunnelActive = computed(
  () => route.name === 'tunnels' || route.name === 'tunnel-detail',
)

async function handleLogout() {
  await auth.logout()
  router.push('/login')
}

function handleVisibilityOrFocus() {
  if (document.visibilityState === 'visible') {
    void api.verifySession(5000)
  }
}

onMounted(() => {
  document.addEventListener('visibilitychange', handleVisibilityOrFocus)
  window.addEventListener('focus', handleVisibilityOrFocus)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', handleVisibilityOrFocus)
  window.removeEventListener('focus', handleVisibilityOrFocus)
})
</script>

<template>
  <div class="min-h-screen flex bg-[#fafafa] text-[#1d1d1f]">
    <!-- Desktop Sidebar (Cloudflare Zero Trust inspired) -->
    <aside
      class="hidden md:flex md:flex-col md:fixed md:inset-y-0 bg-white border-r border-[#e5e5e5] z-20 ui-transition"
      :class="collapsed ? 'md:w-16' : 'md:w-[232px]'"
    >
      <!-- Account / Brand header -->
      <div
        class="h-14 px-3.5 flex items-center border-b border-[#e5e5e5] shrink-0"
        :class="collapsed ? 'justify-center' : 'gap-2.5'"
      >
        <BrandMark :size="28" />
        <div v-if="!collapsed" class="min-w-0 leading-tight">
          <div class="font-semibold text-[14px] text-[#1d1d1f] truncate">轻舟隧道</div>
          <div class="text-[12px] text-[#737373] truncate">{{ auth.user?.username || '默认账户' }}</div>
        </div>
      </div>

      <!-- Navigation Groups -->
      <nav class="flex-1 overflow-y-auto px-2.5 py-3 space-y-4" aria-label="主导航">
        <!-- Top Overview -->
        <div class="space-y-0.5">
          <router-link
            to="/"
            class="flex items-center gap-2.5 px-2.5 py-1.5 rounded-[7px] text-[13.5px] font-medium ui-transition"
            :class="[
              route.name === 'dashboard'
                ? 'bg-[#f0f0f2] text-[#1d1d1f]'
                : 'text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f]',
              collapsed ? 'justify-center' : '',
            ]"
            title="概览"
          >
            <LayoutDashboard class="w-[16px] h-[16px] shrink-0" />
            <span v-if="!collapsed">概览</span>
          </router-link>
        </div>

        <!-- Protection & Connectivity Group -->
        <div>
          <div v-if="!collapsed" class="px-2.5 mb-1.5 text-[11.5px] font-medium text-[#737373]">
            保护与连接
          </div>

          <!-- Collapsible Networking section (like Cloudflare 联网) -->
          <div v-if="!collapsed">
            <button
              type="button"
              @click="networkOpen = !networkOpen"
              class="w-full flex items-center justify-between px-2.5 py-1.5 rounded-[7px] text-[13.5px] font-medium text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f] cursor-pointer ui-transition"
            >
              <span class="flex items-center gap-2.5">
                <Network class="w-[16px] h-[16px] shrink-0" />
                <span>联网</span>
              </span>
              <ChevronDown
                class="w-3.5 h-3.5 text-[#737373] ui-transition"
                :class="networkOpen ? 'rotate-0' : '-rotate-90'"
              />
            </button>

            <div v-show="networkOpen" class="mt-0.5 ml-3 pl-3 border-l border-[#e5e5e5] space-y-0.5">
              <router-link
                to="/tunnels"
                class="flex items-center justify-between px-2.5 py-1.5 rounded-[7px] text-[13.5px] ui-transition"
                :class="
                  isTunnelActive
                    ? 'bg-[#f0f0f2] text-[#1d1d1f] font-medium'
                    : 'text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f]'
                "
              >
                <span>Tunnels</span>
              </router-link>
              <router-link
                to="/routes"
                class="flex items-center justify-between px-2.5 py-1.5 rounded-[7px] text-[13.5px] ui-transition"
                :class="
                  route.name === 'routes'
                    ? 'bg-[#f0f0f2] text-[#1d1d1f] font-medium'
                    : 'text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f]'
                "
              >
                <span>路由</span>
              </router-link>
              <router-link
                to="/inspector"
                class="flex items-center justify-between px-2.5 py-1.5 rounded-[7px] text-[13.5px] ui-transition"
                :class="
                  route.name === 'inspector'
                    ? 'bg-[#f0f0f2] text-[#1d1d1f] font-medium'
                    : 'text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f]'
                "
              >
                <span>实时日志</span>
              </router-link>
            </div>
          </div>

          <!-- Collapsed icons fallback -->
          <div v-else class="space-y-0.5">
            <router-link
              to="/tunnels"
              class="flex items-center justify-center p-2 rounded-[7px] ui-transition"
              :class="isTunnelActive ? 'bg-[#f0f0f2] text-[#1d1d1f]' : 'text-[#595959] hover:bg-[#f4f4f5]'"
              title="Tunnels"
            >
              <Network class="w-[16px] h-[16px]" />
            </router-link>
            <router-link
              to="/routes"
              class="flex items-center justify-center p-2 rounded-[7px] ui-transition"
              :class="route.name === 'routes' ? 'bg-[#f0f0f2] text-[#1d1d1f]' : 'text-[#595959] hover:bg-[#f4f4f5]'"
              title="路由"
            >
              <Globe class="w-[16px] h-[16px]" />
            </router-link>
            <router-link
              to="/inspector"
              class="flex items-center justify-center p-2 rounded-[7px] ui-transition"
              :class="route.name === 'inspector' ? 'bg-[#f0f0f2] text-[#1d1d1f]' : 'text-[#595959] hover:bg-[#f4f4f5]'"
              title="实时日志"
            >
              <Activity class="w-[16px] h-[16px]" />
            </router-link>
          </div>
        </div>

        <!-- Management Group -->
        <div class="space-y-0.5">
          <div v-if="!collapsed" class="px-2.5 mb-1.5 text-[11.5px] font-medium text-[#737373]">
            安全与系统
          </div>
          <router-link
            to="/audit"
            class="flex items-center gap-2.5 px-2.5 py-1.5 rounded-[7px] text-[13.5px] font-medium ui-transition"
            :class="[
              route.name === 'audit'
                ? 'bg-[#f0f0f2] text-[#1d1d1f]'
                : 'text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f]',
              collapsed ? 'justify-center' : '',
            ]"
            title="审计日志"
          >
            <ShieldCheck class="w-[16px] h-[16px] shrink-0" />
            <span v-if="!collapsed">审计日志</span>
          </router-link>
          <router-link
            to="/settings"
            class="flex items-center gap-2.5 px-2.5 py-1.5 rounded-[7px] text-[13.5px] font-medium ui-transition"
            :class="[
              route.name === 'settings'
                ? 'bg-[#f0f0f2] text-[#1d1d1f]'
                : 'text-[#595959] hover:bg-[#f4f4f5] hover:text-[#1d1d1f]',
              collapsed ? 'justify-center' : '',
            ]"
            title="系统设置"
          >
            <Settings class="w-[16px] h-[16px] shrink-0" />
            <span v-if="!collapsed">系统设置</span>
          </router-link>
        </div>
      </nav>

      <!-- Footer: user + collapse button -->
      <div class="p-2.5 border-t border-[#e5e5e5] space-y-1 shrink-0">
        <div
          v-if="!collapsed"
          class="flex items-center justify-between gap-2 px-2 py-1.5 rounded-[7px]"
        >
          <div class="flex items-center gap-2 min-w-0">
            <div class="w-6 h-6 rounded-full bg-[#f0f0f2] text-[#1d1d1f] text-[12px] font-semibold flex items-center justify-center shrink-0">
              {{ userInitial }}
            </div>
            <span class="text-[13px] font-medium text-[#1d1d1f] truncate">{{ auth.user?.username }}</span>
          </div>
          <button
            @click="handleLogout"
            class="p-1 rounded text-[#737373] hover:bg-[#f4f4f5] hover:text-[#1d1d1f] cursor-pointer ui-transition"
            title="退出登录"
            aria-label="退出登录"
          >
            <LogOut class="w-3.5 h-3.5" />
          </button>
        </div>
        <button
          @click="collapsed = !collapsed"
          class="w-full flex items-center gap-2 px-2 py-1.5 rounded-[7px] text-[12.5px] text-[#737373] hover:bg-[#f4f4f5] hover:text-[#1d1d1f] cursor-pointer ui-transition"
          :class="collapsed ? 'justify-center' : ''"
          :title="collapsed ? '展开侧栏' : '收起侧栏'"
        >
          <PanelLeftOpen v-if="collapsed" class="w-4 h-4" />
          <template v-else>
            <PanelLeftClose class="w-4 h-4" />
            <span>收起导航</span>
          </template>
        </button>
      </div>
    </aside>

    <!-- Mobile Top Bar -->
    <header class="md:hidden fixed top-0 inset-x-0 z-30 h-14 bg-white border-b border-[#e5e5e5] px-4 flex items-center justify-between">
      <div class="flex items-center gap-2.5">
        <BrandMark :size="26" />
        <span class="font-semibold text-[15px] text-[#1d1d1f]">轻舟隧道</span>
      </div>
      <button
        @click="mobileOpen = !mobileOpen"
        aria-label="打开导航菜单"
        class="p-2 rounded-[7px] text-[#595959] hover:bg-[#f4f4f5] cursor-pointer"
      >
        <X v-if="mobileOpen" class="w-5 h-5" />
        <Menu v-else class="w-5 h-5" />
      </button>
    </header>

    <!-- Mobile Drawer -->
    <div
      v-if="mobileOpen"
      class="md:hidden fixed inset-0 z-20 bg-black/25 pt-14"
      @click.self="mobileOpen = false"
    >
      <nav class="bg-white border-b border-[#e5e5e5] p-3 space-y-1 shadow-sm">
        <router-link
          v-for="item in [
            { to: '/', label: '概览', active: route.name === 'dashboard', icon: LayoutDashboard },
            { to: '/tunnels', label: 'Tunnels', active: isTunnelActive, icon: Network },
            { to: '/routes', label: '路由', active: route.name === 'routes', icon: Globe },
            { to: '/inspector', label: '实时日志', active: route.name === 'inspector', icon: Activity },
            { to: '/audit', label: '审计日志', active: route.name === 'audit', icon: ShieldCheck },
            { to: '/settings', label: '系统设置', active: route.name === 'settings', icon: Settings },
          ]"
          :key="item.to"
          :to="item.to"
          @click="mobileOpen = false"
          class="flex items-center gap-2.5 px-3 py-2 rounded-[7px] text-[14px] font-medium"
          :class="item.active ? 'bg-[#f0f0f2] text-[#1d1d1f]' : 'text-[#595959]'"
        >
          <component :is="item.icon" class="w-4 h-4" />
          <span>{{ item.label }}</span>
        </router-link>
        <div class="pt-2 mt-2 border-t border-[#e5e5e5]">
          <button
            @click="handleLogout"
            class="w-full flex items-center gap-2.5 px-3 py-2 rounded-[7px] text-[14px] font-medium text-[#b42318]"
          >
            <LogOut class="w-4 h-4" />
            <span>退出登录</span>
          </button>
        </div>
      </nav>
    </div>

    <!-- Main Workspace -->
    <main
      class="flex-1 pt-14 md:pt-0 min-w-0 ui-transition"
      :class="collapsed ? 'md:pl-16' : 'md:pl-[232px]'"
    >
      <router-view />
    </main>
  </div>
</template>

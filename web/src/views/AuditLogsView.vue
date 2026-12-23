<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ChevronLeft, ChevronRight, RefreshCw } from 'lucide-vue-next'
import { api } from '@/api'
import type { AuditLog } from '@/types'

const logs = ref<AuditLog[]>([])
const total = ref(0)
const loading = ref(false)
const keyword = ref('')
const prefix = ref('')
const page = ref(0)
const pageSize = 30

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)))

async function load() {
  loading.value = true
  try {
    const res = await api.auditLogs(pageSize, page.value * pageSize, prefix.value, keyword.value.trim())
    logs.value = res.logs
    total.value = res.total
  } finally {
    loading.value = false
  }
}

function setCategory(next: string) { prefix.value = next; page.value = 0; load() }
function handleSearch() { page.value = 0; load() }
function prevPage() { if (page.value > 0) { page.value--; load() } }
function nextPage() { if (page.value + 1 < totalPages.value) { page.value++; load() } }

function actionLabel(action: string): string {
  const map: Record<string, string> = {
    'auth.login': '管理员登录',
    'auth.logout': '退出登录',
    'auth.password_change': '修改管理员密码',
    'tunnel.create': '创建隧道',
    'tunnel.update': '更新隧道',
    'tunnel.delete': '删除隧道',
    'tunnel.rotate_token': '轮换隧道令牌',
    'tunnel.kick': '断开客户端连接',
    'rule.create': '创建路由规则',
    'rule.update': '更新路由规则',
    'rule.delete': '删除路由规则',
    'rule.reorder': '调整路由优先级',
    'settings.update': '修改系统设置',
    'system.db_migrate': '执行数据库迁移',
    'system.db_vacuum': '数据库优化压缩',
    'system.db_cleanup': '清理历史数据',
    'system.db_backup': '导出数据库备份',
    'system.tunnel_cert_rotate': '轮换隧道通信证书',
    'system.setup_complete': '完成首次安装初始化',
    'agent.config_sync': '客户端配置同步失败',
  }
  return map[action] ?? action
}

function statusClass(status: string) {
  if (status === 'failed') return 'bg-[#fef3f2] text-[#b42318]'
  if (status === 'blocked') return 'bg-[#fef3c7] text-[#b45309]'
  return 'bg-[#dcfce7] text-[#15803d]'
}

function statusLabel(status: string) {
  if (status === 'failed') return '失败'
  if (status === 'blocked') return '已拦截'
  return '成功'
}

onMounted(load)
</script>

<template>
  <div class="min-h-screen flex flex-col">
    <header class="sticky top-14 md:top-0 z-10 bg-white border-b border-[#e5e5e5] px-4 sm:px-6 h-14 flex items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <h1 class="text-[15px] font-semibold text-[#1d1d1f]">审计日志</h1>
        <span class="hidden sm:inline text-[13px] text-[#737373] tabular-nums">共 {{ total }} 条</span>
      </div>
      <button @click="load" :disabled="loading" class="btn-secondary">
        <RefreshCw class="w-3.5 h-3.5" />
        <span>刷新</span>
      </button>
    </header>

    <div class="p-4 sm:p-6 max-w-[1440px] w-full mx-auto space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <form @submit.prevent="handleSearch" class="flex items-center gap-2">
          <input v-model="keyword" placeholder="搜索操作人、动作、IP..." class="input-base w-60 sm:w-72" />
          <button type="submit" class="btn-secondary whitespace-nowrap">检索</button>
        </form>
        <div role="tablist" class="inline-flex flex-wrap items-center gap-0.5 bg-white border border-[#e5e5e5] rounded-[7px] p-0.5">
          <button
            v-for="opt in [
              { k: '', label: '全部' },
              { k: 'auth.', label: '认证' },
              { k: 'tunnel.', label: '隧道' },
              { k: 'rule.', label: '路由' },
              { k: 'settings.', label: '设置' },
              { k: 'system.', label: '维护' },
            ]"
            :key="opt.k"
            role="tab"
            :aria-selected="prefix === opt.k"
            @click="setCategory(opt.k)"
            class="px-2.5 py-1 rounded-[5px] text-[12.5px] font-medium cursor-pointer ui-transition"
            :class="prefix === opt.k ? 'bg-[#f4f4f5] text-[#1d1d1f]' : 'text-[#595959] hover:text-[#1d1d1f]'"
          >
            {{ opt.label }}
          </button>
        </div>
      </div>

      <section class="cf-card overflow-hidden">
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="bg-[#fafafa] text-[12.5px] text-[#595959] border-b border-[#e5e5e5] whitespace-nowrap">
                <th class="py-2.5 px-4 font-medium">时间</th>
                <th class="py-2.5 px-3 font-medium">操作人</th>
                <th class="py-2.5 px-3 font-medium">事件动作</th>
                <th class="py-2.5 px-3 font-medium">结果</th>
                <th class="py-2.5 px-4 font-medium">详情</th>
                <th class="py-2.5 px-4 font-medium">来源 IP</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#e5e5e5] text-[13px]">
              <tr v-if="!logs.length && !loading">
                <td colspan="6" class="py-14 text-center text-[#737373]">暂无符合条件的审计记录。</td>
              </tr>
              <tr v-for="item in logs" :key="item.id" class="hover:bg-[#fafafa]">
                <td class="py-2.5 px-4 font-mono text-[12px] text-[#737373] tabular-nums whitespace-nowrap">
                  {{ new Date(item.created_at).toLocaleString('zh-CN', { hour12: false }) }}
                </td>
                <td class="py-2.5 px-3 font-medium text-[#1d1d1f] whitespace-nowrap">{{ item.actor }}</td>
                <td class="py-2.5 px-3 text-[#1d1d1f] whitespace-nowrap">{{ actionLabel(item.action) }}</td>
                <td class="py-2.5 px-3 whitespace-nowrap">
                  <span class="inline-flex px-2 py-0.5 rounded-[5px] text-[12px] font-medium" :class="statusClass(item.status)">
                    {{ statusLabel(item.status) }}
                  </span>
                </td>
                <td class="py-2.5 px-4 text-[#595959] max-w-xl truncate">{{ item.detail || '-' }}</td>
                <td class="py-2.5 px-4 font-mono text-[12px] text-[#595959] whitespace-nowrap">{{ item.client_ip || '-' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="px-4 py-3 border-t border-[#e5e5e5] bg-[#fafafa] flex items-center justify-between text-[12.5px] text-[#595959]">
          <span class="tabular-nums">第 {{ page + 1 }} / {{ totalPages }} 页</span>
          <div class="flex items-center gap-2">
            <button @click="prevPage" :disabled="page <= 0" class="btn-secondary py-1 px-2.5 text-[12.5px]">
              <ChevronLeft class="w-3.5 h-3.5" />
              <span>上一页</span>
            </button>
            <button @click="nextPage" :disabled="page + 1 >= totalPages" class="btn-secondary py-1 px-2.5 text-[12.5px]">
              <span>下一页</span>
              <ChevronRight class="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>

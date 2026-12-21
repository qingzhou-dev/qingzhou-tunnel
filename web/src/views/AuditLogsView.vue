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

function setCategory(next: string) {
  prefix.value = next
  page.value = 0
  load()
}

function handleSearch() {
  page.value = 0
  load()
}

function prevPage() {
  if (page.value <= 0) return
  page.value--
  load()
}

function nextPage() {
  if (page.value + 1 >= totalPages.value) return
  page.value++
  load()
}

function actionLabel(action: string): string {
  const map: Record<string, string> = {
    'auth.login': '管理员登录',
    'auth.logout': '退出登录',
    'auth.password_change': '修改管理员密码',
    'tunnel.create': '创建隧道',
    'tunnel.update': '更新隧道',
    'tunnel.delete': '删除隧道',
    'tunnel.rotate_token': '轮换隧道密钥',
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
  }
  return map[action] ?? action
}

function statusClass(status: string) {
  switch (status) {
    case 'failed':
      return 'bg-[#fef3f2] text-[#b42318]'
    case 'blocked':
      return 'bg-[#fffbeb] text-[#a15c07]'
    default:
      return 'bg-[#ecfdf5] text-[#0d7a4e]'
  }
}

function statusLabel(status: string) {
  switch (status) {
    case 'failed':
      return '失败'
    case 'blocked':
      return '已拦截'
    default:
      return '成功'
  }
}

function fmtTime(iso: string) {
  const d = new Date(iso)
  return d.toLocaleString('zh-CN', { hour12: false })
}

onMounted(load)
</script>

<template>
  <div class="space-y-6 2xl:space-y-8">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 class="text-[1.85rem] font-semibold tracking-[-0.025em] text-[#0f172a]">审计日志</h1>
        <p class="text-[1rem] text-[#475569] mt-1">
          持久化记录管理员登录、隧道变更、路由配置与数据库维护操作（共
          <span class="tabular-nums font-medium text-[#0f172a]">{{ total }}</span>
          条）
        </p>
      </div>
      <button @click="load" :disabled="loading" class="btn-secondary">
        <RefreshCw class="w-4 h-4" />
        <span>刷新</span>
      </button>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-3">
      <form @submit.prevent="handleSearch" class="flex items-center gap-2">
        <input
          v-model="keyword"
          aria-label="搜索审计日志"
          placeholder="搜索操作人、动作、IP 或详情..."
          class="input-base w-64 sm:w-72"
        />
        <button type="submit" class="btn-secondary whitespace-nowrap">检索</button>
      </form>

      <div
        role="tablist"
        aria-label="审计事件分类"
        class="inline-flex flex-wrap items-center bg-white border border-[#e2e8f0] rounded-lg p-1"
      >
        <button
          v-for="opt in [
            { k: '', label: '全部' },
            { k: 'auth.', label: '认证安全' },
            { k: 'tunnel.', label: '隧道' },
            { k: 'rule.', label: '路由' },
            { k: 'settings.', label: '设置' },
            { k: 'system.', label: '数据库维护' },
          ]"
          :key="opt.k"
          role="tab"
          :aria-selected="prefix === opt.k"
          @click="setCategory(opt.k)"
          class="px-3 py-1.5 rounded-md text-[0.9375rem] font-medium cursor-pointer ui-transition"
          :class="
            prefix === opt.k
              ? 'bg-[#eef4ff] text-[#0f52ba]'
              : 'text-[#475569] hover:text-[#0f172a]'
          "
        >
          {{ opt.label }}
        </button>
      </div>
    </div>

    <section class="bg-white border border-[#e2e8f0] rounded-xl overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="bg-[#f5f7fa] text-[0.9375rem] text-[#475569] border-b border-[#e2e8f0] whitespace-nowrap">
              <th class="py-3.5 px-4 font-medium">时间</th>
              <th class="py-3.5 px-3 font-medium">操作人</th>
              <th class="py-3.5 px-3 font-medium">事件动作</th>
              <th class="py-3.5 px-3 font-medium">结果</th>
              <th class="py-3.5 px-4 font-medium">操作详情与资源</th>
              <th class="py-3.5 px-4 font-medium">来源地址</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e2e8f0] text-[1rem]">
            <tr v-if="!logs.length && !loading">
              <td colspan="6" class="py-14 text-center text-[#64748b]">暂无符合条件的审计记录。</td>
            </tr>
            <tr v-for="item in logs" :key="item.id" class="hover:bg-[#f5f7fa]/70 ui-transition">
              <td class="py-3 px-4 font-mono text-[0.9375rem] text-[#64748b] tabular-nums whitespace-nowrap">
                {{ fmtTime(item.created_at) }}
              </td>
              <td class="py-3 px-3 font-medium text-[#0f172a] whitespace-nowrap">{{ item.actor }}</td>
              <td class="py-3 px-3 text-[0.9375rem] font-medium text-[#0f172a] whitespace-nowrap">{{ actionLabel(item.action) }}</td>
              <td class="py-3 px-3 whitespace-nowrap">
                <span class="inline-flex px-2 py-0.5 rounded text-[0.9375rem] font-medium" :class="statusClass(item.status)">
                  {{ statusLabel(item.status) }}
                </span>
              </td>
              <td class="py-3 px-4 text-[0.9375rem] text-[#475569] max-w-xl truncate" :title="`${item.detail} ${item.resource_id}`">
                <span>{{ item.detail || '-' }}</span>
                <span v-if="item.resource_id" class="font-mono text-[#64748b] ml-2">({{ item.resource_id.slice(0, 8) }})</span>
              </td>
              <td class="py-3 px-4 font-mono text-[0.9375rem] text-[#475569] whitespace-nowrap">{{ item.client_ip || '-' }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="px-5 py-3.5 border-t border-[#e2e8f0] bg-[#f5f7fa] flex items-center justify-between text-[0.9375rem] text-[#475569]">
        <span class="tabular-nums">第 {{ page + 1 }} / {{ totalPages }} 页</span>
        <div class="flex items-center gap-2">
          <button @click="prevPage" :disabled="page <= 0" class="btn-secondary py-1.5 px-3 disabled:opacity-45">
            <ChevronLeft class="w-4 h-4" />
            <span>上一页</span>
          </button>
          <button @click="nextPage" :disabled="page + 1 >= totalPages" class="btn-secondary py-1.5 px-3 disabled:opacity-45">
            <span>下一页</span>
            <ChevronRight class="w-4 h-4" />
          </button>
        </div>
      </div>
    </section>
  </div>
</template>

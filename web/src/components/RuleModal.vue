<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'
import type { Rule, Tunnel } from '@/types'

const props = defineProps<{
  open: boolean
  editingRule: Rule | null
  tunnels?: Tunnel[]
  fixedTunnelId?: string
  tunnelHostOnly: string
  errorMsg?: string
}>()

const emit = defineEmits<{
  close: []
  save: [payload: Partial<Rule>]
}>()

const DEFAULT_TARGETS: Record<'http' | 'https' | 'tcp' | 'ssh', string> = {
  http: 'http://127.0.0.1:3000',
  https: 'https://127.0.0.1:8443',
  tcp: 'tcp://127.0.0.1:3389',
  ssh: 'ssh://127.0.0.1:22',
}

const form = ref({
  tunnel_id: '',
  hostname: '',
  path_prefix: '',
  protocol: 'http' as 'http' | 'https' | 'tcp' | 'ssh',
  public_port: 0,
  service_url: 'http://127.0.0.1:3000',
  host_override: '',
  origin_tls_verify: true,
  enabled: true,
  priority: 100,
  access_mode: 'none' as 'none' | 'basic_auth' | 'api_key' | 'ip_allowlist',
  basic_user: '',
  basic_pass: '',
  api_key: '',
  ip_allowlist_text: '',
  rate_limit_rps: 0,
})

const isTCP = computed(() => form.value.protocol === 'tcp' || form.value.protocol === 'ssh')
const isDirectTCP = computed(() => isTCP.value && Number(form.value.public_port) > 0)

function initFromProps() {
  const r = props.editingRule
  if (r) {
    form.value = {
      tunnel_id: r.tunnel_id,
      hostname: r.hostname,
      path_prefix: r.path_prefix,
      protocol: r.protocol,
      public_port: r.public_port || 0,
      service_url: r.service_url,
      host_override: r.host_override,
      origin_tls_verify: r.origin_tls_verify,
      enabled: r.enabled,
      priority: r.priority,
      access_mode: r.access.mode || 'none',
      basic_user: r.access.basic_user || '',
      basic_pass: r.access.basic_pass || '',
      api_key: r.access.api_key || '',
      ip_allowlist_text: (r.access.ip_allowlist || []).join('\n'),
      rate_limit_rps: r.access.rate_limit_rps || 0,
    }
    return
  }
  form.value = {
    tunnel_id: props.fixedTunnelId || props.tunnels?.[0]?.id || '',
    hostname: '',
    path_prefix: '',
    protocol: 'http',
    public_port: 0,
    service_url: DEFAULT_TARGETS.http,
    host_override: '',
    origin_tls_verify: true,
    enabled: true,
    priority: 100,
    access_mode: 'none',
    basic_user: '',
    basic_pass: '',
    api_key: '',
    ip_allowlist_text: '',
    rate_limit_rps: 0,
  }
}

watch(
  () => [props.open, props.editingRule?.id],
  ([open]) => {
    if (open) initFromProps()
  },
  { immediate: true },
)

function onProtocolChange() {
  const proto = form.value.protocol
  const cur = form.value.service_url.trim()
  const isDefault = !cur || Object.values(DEFAULT_TARGETS).includes(cur)
  if (isDefault) {
    form.value.service_url = DEFAULT_TARGETS[proto]
  } else if (/^(http|https|tcp|ssh):\/\//i.test(cur)) {
    form.value.service_url = cur.replace(/^(http|https|tcp|ssh):\/\//i, `${proto}://`)
  } else {
    form.value.service_url = `${proto}://${cur}`
  }
  // Reset public_port when switching back to web protocols.
  if (proto === 'http' || proto === 'https') {
    form.value.public_port = 0
  }
}

function handleSubmit() {
  const pubPort = isTCP.value ? Number(form.value.public_port) || 0 : 0
  const hostVal =
    form.value.hostname.trim() ||
    (isTCP.value && pubPort > 0 ? `${form.value.protocol}-${pubPort}` : '')
  emit('save', {
    tunnel_id: props.fixedTunnelId || form.value.tunnel_id,
    hostname: hostVal,
    path_prefix: isTCP.value ? '' : form.value.path_prefix.trim(),
    protocol: form.value.protocol,
    public_port: pubPort,
    service_url: form.value.service_url.trim(),
    host_override: isTCP.value ? '' : form.value.host_override.trim(),
    origin_tls_verify: form.value.origin_tls_verify,
    enabled: form.value.enabled,
    priority: Number(form.value.priority) || 100,
    access: {
      mode: form.value.access_mode,
      basic_user: form.value.basic_user,
      basic_pass: form.value.basic_pass,
      api_key: form.value.api_key,
      ip_allowlist: form.value.ip_allowlist_text
        .split(/[\n,]/)
        .map((s) => s.trim())
        .filter(Boolean),
      rate_limit_rps: Number(form.value.rate_limit_rps) || 0,
    },
  })
}
</script>

<template>
  <div
    v-if="props.open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4"
    @click.self="emit('close')"
  >
    <div
      role="dialog"
      aria-modal="true"
      class="w-full max-w-[36rem] bg-white rounded-[10px] border border-[#e5e5e5] shadow-xl overflow-hidden max-h-[90vh] flex flex-col"
    >
      <div class="px-5 py-4 border-b border-[#e5e5e5] flex items-center justify-between shrink-0">
        <h3 class="text-[15px] font-semibold text-[#1d1d1f]">
          {{ props.editingRule ? '编辑路由' : '添加路由' }}
        </h3>
        <button
          @click="emit('close')"
          aria-label="关闭"
          class="p-1.5 rounded text-[#595959] hover:bg-[#f4f4f5] cursor-pointer"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <form @submit.prevent="handleSubmit" class="p-5 space-y-4 overflow-y-auto">
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div v-if="!props.fixedTunnelId && props.tunnels?.length">
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">所属隧道</label>
            <select v-model="form.tunnel_id" required class="input-base">
              <option v-for="t in props.tunnels" :key="t.id" :value="t.id">{{ t.name }}</option>
            </select>
          </div>
          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">协议类型</label>
            <select v-model="form.protocol" @change="onProtocolChange" class="input-base">
              <option value="http">网页服务 (HTTP / WebSocket)</option>
              <option value="https">加密源站 (HTTPS)</option>
              <option value="tcp">通用端口穿透 (TCP)</option>
              <option value="ssh">远程终端穿透 (SSH)</option>
            </select>
          </div>
          <div v-if="props.fixedTunnelId">
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">优先级（越小越先匹配）</label>
            <input v-model.number="form.priority" type="number" class="input-base tabular-nums" />
          </div>
        </div>

        <!-- Web (HTTP/HTTPS) hostname + path -->
        <div v-if="!isTCP" class="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <div class="sm:col-span-2">
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">公网主机名</label>
            <input
              v-model="form.hostname"
              required
              placeholder="app.example.com 或 *.example.com"
              class="input-base font-mono"
            />
          </div>
          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">路径前缀</label>
            <input v-model="form.path_prefix" placeholder="/api" class="input-base font-mono" />
          </div>
        </div>

        <!-- TCP/SSH direct public port + optional identifier -->
        <template v-else>
          <div class="rounded-[8px] bg-[#fafafa] border border-[#e5e5e5] p-3.5 space-y-2">
            <div class="flex items-center justify-between gap-2">
              <label class="text-[12.5px] font-medium text-[#1d1d1f]">公网直连端口（可选）</label>
              <span class="text-[11.5px] text-[#737373]">留空则仅走 access tcp 安全代理</span>
            </div>
            <input
              v-model.number="form.public_port"
              type="number"
              min="0"
              max="65535"
              :placeholder="form.protocol === 'ssh' ? '例如：2222，0 表示不开启直连' : '例如：13389（RDP），0 表示不开启直连'"
              class="input-base font-mono tabular-nums"
            />
            <p class="text-[12px] text-[#737373]">
              <template v-if="isDirectTCP">
                填写后可直接连接 <code class="font-mono text-[#1d1d1f]">{{ props.tunnelHostOnly }}:{{ form.public_port }}</code>，访问端无需安装客户端。
              </template>
              <template v-else>
                不填写时需在访问端运行 <code class="font-mono text-[#1d1d1f]">qingzhou-agent access tcp</code> 接入。
              </template>
            </p>
          </div>

          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">
              {{ isDirectTCP ? '路由标识 / 备注名（可选）' : '路由标识 / 主机名（access tcp 使用）' }}
            </label>
            <input
              v-model="form.hostname"
              :required="!isDirectTCP"
              :placeholder="isDirectTCP ? `留空自动生成 ${form.protocol}-${form.public_port}` : form.protocol === 'ssh' ? 'ssh.example.com' : 'rdp.example.com'"
              class="input-base font-mono"
            />
          </div>
        </template>

        <div>
          <label class="block text-[12.5px] font-medium text-[#595959] mb-1">内网目标地址</label>
          <input
            v-model="form.service_url"
            required
            :placeholder="DEFAULT_TARGETS[form.protocol]"
            class="input-base font-mono"
          />
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div v-if="!isTCP">
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">覆写 Host 头（可选）</label>
            <input v-model="form.host_override" placeholder="localhost:3000" class="input-base font-mono" />
          </div>
          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">单 IP 限流 (RPS，0 不限)</label>
            <input v-model.number="form.rate_limit_rps" type="number" min="0" class="input-base tabular-nums" />
          </div>
        </div>

        <div class="pt-3 border-t border-[#e5e5e5] space-y-3">
          <div>
            <label class="block text-[12.5px] font-medium text-[#595959] mb-1">访问控制策略</label>
            <select v-model="form.access_mode" class="input-base">
              <option value="none">公开访问</option>
              <option value="basic_auth" :disabled="isDirectTCP">
                Basic Auth 密码保护{{ isDirectTCP ? '（仅 access tcp 生效）' : '' }}
              </option>
              <option value="api_key" :disabled="isDirectTCP">
                API Key 密钥保护{{ isDirectTCP ? '（仅 access tcp 生效）' : '' }}
              </option>
              <option value="ip_allowlist">IP / CIDR 白名单</option>
            </select>
            <p
              v-if="isDirectTCP && (form.access_mode === 'basic_auth' || form.access_mode === 'api_key')"
              class="mt-2 text-[12px] text-[#b45309] bg-[#fef3c7]/60 border border-[#fde68a] rounded-[6px] px-2.5 py-1.5"
            >
              注意：公网直连模式为裸 TCP，不会校验 Basic Auth 或 API Key；直连保护请改用「IP 白名单」或「限流」。
            </p>
          </div>
          <div v-if="form.access_mode === 'basic_auth'" class="grid grid-cols-2 gap-3">
            <input v-model="form.basic_user" placeholder="用户名" class="input-base" />
            <input v-model="form.basic_pass" type="password" placeholder="密码" class="input-base" />
          </div>
          <div v-if="form.access_mode === 'api_key'">
            <input v-model="form.api_key" placeholder="输入自定义 API Key" class="input-base font-mono" />
          </div>
          <div v-if="form.access_mode === 'ip_allowlist'">
            <textarea
              v-model="form.ip_allowlist_text"
              rows="3"
              placeholder="每行一个 IP 或 CIDR"
              class="input-base font-mono"
            ></textarea>
          </div>
        </div>

        <div class="flex items-center gap-5 pt-1">
          <label class="inline-flex items-center gap-2 text-[13px] text-[#595959] cursor-pointer">
            <input v-model="form.enabled" type="checkbox" />
            <span>启用此路由</span>
          </label>
          <label v-if="form.protocol === 'https'" class="inline-flex items-center gap-2 text-[13px] text-[#595959] cursor-pointer">
            <input v-model="form.origin_tls_verify" type="checkbox" />
            <span>校验源站证书</span>
          </label>
        </div>

        <p v-if="props.errorMsg" class="text-[13px] text-[#b42318]">{{ props.errorMsg }}</p>

        <div class="flex justify-end gap-2 pt-3 border-t border-[#e5e5e5]">
          <button type="button" @click="emit('close')" class="btn-secondary">取消</button>
          <button type="submit" class="btn-primary">保存并热推送</button>
        </div>
      </form>
    </div>
  </div>
</template>

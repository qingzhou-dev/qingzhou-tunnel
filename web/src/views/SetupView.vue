<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, ArrowRight, Check, Eye, EyeOff, Rocket } from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'
import BrandMark from '@/components/BrandMark.vue'

const auth = useAuthStore()
const router = useRouter()

const step = ref<1 | 2 | 3>(1)
const submitting = ref(false)
const error = ref('')

// Step 1: Admin Account
const username = ref('admin')
const password = ref('')
const confirmPassword = ref('')
const showPassword = ref(false)

// Step 2: Public Access (3-segment linked config)
const tunnelHost = ref('')
const tunnelPort = ref('7844')
const edgeScheme = ref<'http' | 'https'>('http')
const edgePort = ref('8000')
const baseDomain = ref('')
const panelHost = ref('')
const acmeEmail = ref('')

const publicTunnelAddr = computed(() => {
  const h = tunnelHost.value.trim() || '127.0.0.1'
  const p = tunnelPort.value.trim() || '7844'
  return h.includes(':') && !h.startsWith('[') ? `[${h}]:${p}` : `${h}:${p}`
})

const publicEdgeURL = computed(() => {
  const h = tunnelHost.value.trim() || '127.0.0.1'
  const p = edgePort.value.trim()
  const isDefault =
    (edgeScheme.value === 'http' && (p === '80' || p === '')) ||
    (edgeScheme.value === 'https' && (p === '443' || p === ''))
  return `${edgeScheme.value}://${h}${isDefault ? '' : `:${p}`}`
})

onMounted(() => {
  // Smartly pre-fill from current browser address bar when available.
  const loc = window.location
  const host = loc.hostname || '127.0.0.1'
  const d = auth.setupDefaults
  if (host && host !== 'localhost' && host !== '127.0.0.1') {
    tunnelHost.value = host
    edgeScheme.value = loc.protocol === 'https:' ? 'https' : 'http'
    edgePort.value = loc.protocol === 'https:' ? '443' : '80'
  } else {
    tunnelHost.value = '127.0.0.1'
    edgeScheme.value = 'http'
    edgePort.value = '8000'
  }
  if (d?.base_domain) baseDomain.value = d.base_domain
  if (d?.panel_host) panelHost.value = d.panel_host
  if (d?.acme_email) acmeEmail.value = d.acme_email
})

function setEdgeScheme(next: 'http' | 'https') {
  edgeScheme.value = next
  if (next === 'https' && (edgePort.value === '80' || edgePort.value === '')) {
    edgePort.value = '443'
  } else if (next === 'http' && (edgePort.value === '443' || edgePort.value === '')) {
    edgePort.value = '80'
  }
}

function nextStep() {
  error.value = ''
  if (step.value === 1) {
    if (username.value.trim().length < 3) {
      error.value = '用户名至少需要 3 个字符'
      return
    }
    if (password.value.length < 8) {
      error.value = '密码至少需要 8 个字符'
      return
    }
    if (password.value !== confirmPassword.value) {
      error.value = '两次输入的密码不一致'
      return
    }
    step.value = 2
    return
  }
  if (step.value === 2) {
    if (!tunnelHost.value.trim()) {
      error.value = '请填写公网 IP 或域名'
      return
    }
    step.value = 3
  }
}

async function finish() {
  error.value = ''
  submitting.value = true
  try {
    await auth.completeSetup({
      username: username.value.trim(),
      password: password.value,
      public_tunnel_addr: publicTunnelAddr.value,
      public_edge_url: publicEdgeURL.value,
      base_domain: baseDomain.value.trim(),
      panel_host: panelHost.value.trim(),
      acme_email: acmeEmail.value.trim(),
    })
    router.replace('/')
  } catch (e) {
    error.value = e instanceof Error ? e.message : '初始化失败'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="min-h-screen login-backdrop flex items-center justify-center px-4 py-10">
    <div class="w-full max-w-[540px] bg-white border border-[#e5e5e5] rounded-[12px] shadow-[0_6px_30px_rgba(0,0,0,0.05)] overflow-hidden">
      <!-- Header -->
      <div class="px-7 pt-7 pb-5 border-b border-[#e5e5e5]">
        <div class="flex items-center gap-3">
          <BrandMark :size="38" />
          <div>
            <h1 class="text-[19px] font-semibold tracking-tight text-[#1d1d1f] leading-tight">
              初始化轻舟隧道
            </h1>
            <p class="text-[13px] text-[#737373] mt-0.5">首次启动向导 · 无需手工修改配置文件</p>
          </div>
        </div>

        <!-- Step Indicator -->
        <div class="mt-6 grid grid-cols-3 gap-2">
          <div
            v-for="item in [
              { n: 1, label: '管理员账号' },
              { n: 2, label: '公网接入' },
              { n: 3, label: '确认完成' },
            ]"
            :key="item.n"
            class="space-y-1.5"
          >
            <div
              class="h-1 rounded-full ui-transition"
              :class="step >= item.n ? 'bg-[#0051c3]' : 'bg-[#e5e5e5]'"
            ></div>
            <div
              class="text-[12px] font-medium flex items-center gap-1"
              :class="step >= item.n ? 'text-[#1d1d1f]' : 'text-[#a1a1aa]'"
            >
              <Check v-if="step > item.n" class="w-3 h-3 text-[#15803d]" />
              <span>{{ item.n }}. {{ item.label }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Body -->
      <div class="px-7 py-6">
        <!-- Step 1: Admin -->
        <div v-if="step === 1" class="space-y-4">
          <div>
            <label for="setup-user" class="block text-[12.5px] font-medium text-[#595959] mb-1.5">
              管理员用户名
            </label>
            <input
              id="setup-user"
              v-model="username"
              type="text"
              autocomplete="username"
              placeholder="例如：admin"
              class="input-base"
            />
          </div>

          <div>
            <label for="setup-pass" class="block text-[12.5px] font-medium text-[#595959] mb-1.5">
              管理员密码（至少 8 位）
            </label>
            <div class="relative">
              <input
                id="setup-pass"
                v-model="password"
                :type="showPassword ? 'text' : 'password'"
                autocomplete="new-password"
                placeholder="请设置强密码"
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

          <div>
            <label for="setup-pass-confirm" class="block text-[12.5px] font-medium text-[#595959] mb-1.5">
              确认密码
            </label>
            <input
              id="setup-pass-confirm"
              v-model="confirmPassword"
              :type="showPassword ? 'text' : 'password'"
              autocomplete="new-password"
              placeholder="再次输入密码"
              class="input-base"
              @keyup.enter="nextStep"
            />
          </div>
        </div>

        <!-- Step 2: Public Access -->
        <div v-else-if="step === 2" class="space-y-4">
          <div class="grid grid-cols-1 sm:grid-cols-12 gap-3.5">
            <div class="sm:col-span-8">
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">公网 IP 或域名</label>
              <input v-model="tunnelHost" placeholder="tunnel.example.com" class="input-base font-mono" />
            </div>
            <div class="sm:col-span-4">
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">隧道端口</label>
              <input v-model="tunnelPort" inputmode="numeric" placeholder="7844" class="input-base font-mono tabular-nums" />
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-12 gap-3.5">
            <div class="sm:col-span-6">
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">边缘协议</label>
              <div
                role="radiogroup"
                aria-label="边缘协议"
                class="grid grid-cols-2 gap-1 p-1 rounded-[7px] bg-[#f4f4f5] border border-[#e5e5e5]"
              >
                <button
                  type="button"
                  role="radio"
                  :aria-checked="edgeScheme === 'http'"
                  @click="setEdgeScheme('http')"
                  class="py-1.5 rounded-[5px] text-[12.5px] font-mono font-medium cursor-pointer ui-transition"
                  :class="
                    edgeScheme === 'http'
                      ? 'bg-white text-[#1d1d1f] shadow-xs'
                      : 'text-[#595959] hover:text-[#1d1d1f]'
                  "
                >
                  HTTP
                </button>
                <button
                  type="button"
                  role="radio"
                  :aria-checked="edgeScheme === 'https'"
                  @click="setEdgeScheme('https')"
                  class="py-1.5 rounded-[5px] text-[12.5px] font-mono font-medium cursor-pointer ui-transition"
                  :class="
                    edgeScheme === 'https'
                      ? 'bg-white text-[#1d1d1f] shadow-xs'
                      : 'text-[#595959] hover:text-[#1d1d1f]'
                  "
                >
                  HTTPS
                </button>
              </div>
            </div>
            <div class="sm:col-span-6">
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">边缘端口</label>
              <div class="relative">
                <input
                  v-model="edgePort"
                  inputmode="numeric"
                  :placeholder="edgeScheme === 'https' ? '443' : '8000'"
                  class="input-base font-mono tabular-nums"
                />
              </div>
            </div>
          </div>

          <div class="rounded-[8px] bg-[#fafafa] border border-[#e5e5e5] p-3 text-[12px] space-y-1 font-mono text-[#595959]">
            <div>Agent 接入地址：<span class="text-[#1d1d1f]">{{ publicTunnelAddr }}</span></div>
            <div>TCP/SSH 边缘地址：<span class="text-[#1d1d1f]">{{ publicEdgeURL }}</span></div>
            <div class="font-sans text-[11.5px] text-[#737373] pt-0.5">
              边缘地址仅用于业务域名外链与 access tcp；客户端下载自动跟随当前管理后台端口。
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5 pt-1">
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">默认根域名（可选）</label>
              <input v-model="baseDomain" placeholder="example.com" class="input-base font-mono" />
            </div>
            <div>
              <label class="block text-[12.5px] font-medium text-[#595959] mb-1.5">ACME 邮箱（可选）</label>
              <input v-model="acmeEmail" type="email" placeholder="admin@example.com" class="input-base" />
            </div>
          </div>
          <p class="text-[12px] text-[#737373]">以上接入信息初始化后随时可在「系统设置」中修改。</p>
        </div>

        <!-- Step 3: Summary -->
        <div v-else class="space-y-4">
          <div class="rounded-[8px] border border-[#e5e5e5] divide-y divide-[#e5e5e5] text-[13px]">
            <div class="px-4 py-3 flex items-center justify-between gap-4">
              <span class="text-[#737373]">管理员用户名</span>
              <span class="font-medium text-[#1d1d1f]">{{ username }}</span>
            </div>
            <div class="px-4 py-3 flex items-center justify-between gap-4">
              <span class="text-[#737373]">隧道接入地址</span>
              <span class="font-mono text-[#1d1d1f]">{{ publicTunnelAddr }}</span>
            </div>
            <div class="px-4 py-3 flex items-center justify-between gap-4">
              <span class="text-[#737373]">边缘访问 URL</span>
              <span class="font-mono text-[#1d1d1f]">{{ publicEdgeURL }}</span>
            </div>
            <div v-if="baseDomain" class="px-4 py-3 flex items-center justify-between gap-4">
              <span class="text-[#737373]">默认根域名</span>
              <span class="font-mono text-[#1d1d1f]">{{ baseDomain }}</span>
            </div>
          </div>
          <p class="text-[12.5px] text-[#737373] leading-relaxed">
            点击下方按钮后将写入管理员账号并锁定初始化向导，随后自动登录进入控制台。
          </p>
        </div>

        <p
          v-if="error"
          role="alert"
          class="mt-4 text-[13px] text-[#b42318] bg-[#fef3f2] border border-[#fecdca] rounded-[7px] px-3 py-2"
        >
          {{ error }}
        </p>
      </div>

      <!-- Footer -->
      <div class="px-7 py-4 bg-[#fafafa] border-t border-[#e5e5e5] flex items-center justify-between gap-3">
        <button
          v-if="step > 1"
          type="button"
          @click="error = ''; step = (step - 1) as 1 | 2"
          class="btn-secondary"
        >
          <ArrowLeft class="w-4 h-4" />
          <span>上一步</span>
        </button>
        <span v-else class="text-[12px] text-[#737373]">第 1 / 3 步</span>

        <button v-if="step < 3" type="button" @click="nextStep" class="btn-primary">
          <span>下一步</span>
          <ArrowRight class="w-4 h-4" />
        </button>
        <button v-else type="button" :disabled="submitting" @click="finish" class="btn-primary">
          <Rocket class="w-4 h-4" />
          <span>{{ submitting ? '正在初始化...' : '完成初始化并进入控制台' }}</span>
        </button>
      </div>
    </div>
  </div>
</template>

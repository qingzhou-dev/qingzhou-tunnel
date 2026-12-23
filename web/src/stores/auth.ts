import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '@/api'
import type { Settings, User } from '@/types'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const checked = ref(false)
  const initialized = ref<boolean | null>(null)
  const setupDefaults = ref<Settings | null>(null)

  async function checkSetupStatus() {
    try {
      const res = await api.setupStatus()
      initialized.value = res.initialized
      setupDefaults.value = res.defaults
    } catch {
      initialized.value = true
    }
  }

  async function fetchMe() {
    try {
      const res = await api.me()
      user.value = res.user
    } catch {
      user.value = null
    } finally {
      checked.value = true
    }
  }

  async function login(username: string, password: string) {
    const res = await api.login(username, password)
    user.value = res.user
    initialized.value = true
    checked.value = true
  }

  async function completeSetup(payload: {
    username: string
    password: string
    public_tunnel_addr: string
    public_edge_url: string
    base_domain?: string
    panel_host?: string
    acme_email?: string
    tls_mode?: string
  }) {
    const res = await api.completeSetup(payload)
    user.value = res.user
    initialized.value = true
    checked.value = true
  }

  async function logout() {
    try {
      await api.logout()
    } finally {
      user.value = null
    }
  }

  return {
    user,
    checked,
    initialized,
    setupDefaults,
    checkSetupStatus,
    fetchMe,
    login,
    completeSetup,
    logout,
  }
})

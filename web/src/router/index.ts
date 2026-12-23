import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/setup',
      name: 'setup',
      component: () => import('@/views/SetupView.vue'),
      meta: { public: true, setup: true },
    },
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { public: true },
    },
    {
      path: '/',
      component: () => import('@/components/AppShell.vue'),
      children: [
        { path: '', name: 'dashboard', component: () => import('@/views/DashboardView.vue') },
        { path: 'tunnels', name: 'tunnels', component: () => import('@/views/TunnelsView.vue') },
        { path: 'tunnels/:id', name: 'tunnel-detail', component: () => import('@/views/TunnelDetailView.vue') },
        { path: 'routes', name: 'routes', component: () => import('@/views/RoutesView.vue') },
        { path: 'inspector', name: 'inspector', component: () => import('@/views/InspectorView.vue') },
        { path: 'audit', name: 'audit', component: () => import('@/views/AuditLogsView.vue') },
        { path: 'settings', name: 'settings', component: () => import('@/views/SettingsView.vue') },
      ],
    },
  ],
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (auth.initialized === null) {
    await auth.checkSetupStatus()
  }
  // Force first-run initialization wizard before anything else.
  if (auth.initialized === false) {
    if (to.name !== 'setup') {
      return { name: 'setup' }
    }
    return
  }
  // Once initialized, lock out /setup.
  if (to.name === 'setup') {
    return auth.user ? { name: 'dashboard' } : { name: 'login' }
  }
  if (!auth.checked) {
    await auth.fetchMe()
  }
  if (!to.meta.public && !auth.user) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.name === 'login' && auth.user) {
    return { name: 'dashboard' }
  }
})

export default router

import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import { setUnauthorizedHandler } from './api'
import { useAuthStore } from './stores/auth'
import './style.css'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)
app.use(router)

let redirectingToLogin = false
setUnauthorizedHandler(() => {
  const auth = useAuthStore(pinia)
  auth.user = null
  auth.checked = true
  const current = router.currentRoute.value
  if (current.name === 'login' || current.name === 'setup' || redirectingToLogin) {
    return
  }
  redirectingToLogin = true
  const redirect = current.fullPath && current.fullPath !== '/' ? current.fullPath : undefined
  void router
    .replace({
      name: 'login',
      query: redirect ? { redirect, expired: '1' } : { expired: '1' },
    })
    .finally(() => {
      redirectingToLogin = false
    })
})

app.mount('#app')

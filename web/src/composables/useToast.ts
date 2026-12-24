import { ref } from 'vue'

export interface ToastItem {
  id: number
  message: string
  type: 'success' | 'error' | 'info'
}

const toasts = ref<ToastItem[]>([])
let nextId = 1

export function showToast(message: string, type: ToastItem['type'] = 'success', durationMs = 2200) {
  const id = nextId++
  toasts.value.push({ id, message, type })
  window.setTimeout(() => {
    toasts.value = toasts.value.filter((t) => t.id !== id)
  }, durationMs)
}

function fallbackExecCopy(text: string): boolean {
  const ta = document.createElement('textarea')
  ta.value = text
  ta.setAttribute('readonly', '')
  ta.style.position = 'fixed'
  ta.style.top = '-9999px'
  ta.style.left = '-9999px'
  ta.style.opacity = '0'
  document.body.appendChild(ta)
  ta.focus()
  ta.select()
  ta.setSelectionRange(0, text.length)
  let ok = false
  try {
    ok = document.execCommand('copy')
  } catch {
    ok = false
  } finally {
    document.body.removeChild(ta)
  }
  return ok
}

/**
 * Copies text to clipboard with an HTTP-safe execCommand fallback
 * (navigator.clipboard is unavailable on plain http://<IP> origins)
 * and shows a toast notification for clear user feedback.
 */
export async function copyToClipboard(text: string, label = '内容'): Promise<boolean> {
  if (!text) return false
  let ok = false
  if (typeof navigator !== 'undefined' && window.isSecureContext && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      ok = true
    } catch {
      ok = fallbackExecCopy(text)
    }
  } else {
    ok = fallbackExecCopy(text)
  }

  if (ok) {
    showToast(`已复制${label}`, 'success')
  } else {
    showToast(`复制${label}失败，请手动选中复制`, 'error', 3000)
  }
  return ok
}

export function useToast() {
  return { toasts, showToast, copyToClipboard }
}

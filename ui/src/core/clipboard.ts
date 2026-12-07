import { t } from './i18n.js'
import { toast } from './toast.svelte.js'

export async function copyText(text: string): Promise<boolean> {
  if (typeof navigator !== 'undefined' && typeof navigator.clipboard?.writeText === 'function') {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // Fall through to execCommand fallback for restricted WebViews.
    }
  }
  if (typeof document === 'undefined' || typeof document.execCommand !== 'function') {
    return false
  }
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.setAttribute('readonly', '')
  textarea.style.position = 'fixed'
  textarea.style.top = '-9999px'
  textarea.style.left = '-9999px'
  textarea.style.opacity = '0'
  document.body.appendChild(textarea)
  try {
    textarea.focus()
    textarea.select()
    return Boolean(document.execCommand('copy'))
  } catch {
    return false
  } finally {
    textarea.remove()
  }
}

export async function copyWithToast(text: string, successMessage?: string): Promise<boolean> {
  const ok = await copyText(text)
  if (ok) {
    toast(successMessage ?? t('theme.copied'))
  } else {
    toast(t('common.copy_failed'), 'danger')
  }
  return ok
}

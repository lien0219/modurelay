import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { supportChatRetryDelay } from '@/api/supportChat'

// Kept by the launcher so closing the panel cannot reset a send quota.
export function useSupportChatSendCooldown(state: { sendRetryNotBefore?: number }) {
  const seconds = ref(0)
  let timer: number | undefined
  function update() {
    window.clearTimeout(timer)
    seconds.value = Math.max(0, Math.ceil(((state.sendRetryNotBefore ?? 0) - Date.now()) / 1000))
    if (seconds.value > 0) timer = window.setTimeout(update, 1000)
  }
  function defer(error: unknown) {
    const delay = supportChatRetryDelay(error)
    if (delay > 0) state.sendRetryNotBefore = Math.max(state.sendRetryNotBefore ?? 0, Date.now() + delay)
    update()
  }
  function blocked() { return (state.sendRetryNotBefore ?? 0) > Date.now() }
  watch(() => state.sendRetryNotBefore, update, { immediate: true })
  onMounted(() => document.addEventListener('visibilitychange', update))
  onBeforeUnmount(() => { window.clearTimeout(timer); document.removeEventListener('visibilitychange', update) })
  return { seconds, defer, blocked }
}

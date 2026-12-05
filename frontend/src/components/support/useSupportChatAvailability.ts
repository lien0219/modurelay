import { inject, onBeforeUnmount, onMounted, provide, ref, watch, type InjectionKey } from 'vue'
import { adminSupportChatAPI, newSupportChatID, supportChatErrorStatus, supportChatRetryDelay, visitorSupportChatAPI, type SupportChatAvailability } from '@/api/supportChat'
import { useSupportChatPolling } from './useSupportChatThread'

const AVAILABILITY_DELAY = 15_000
const RENEWAL_DELAY = 20_000

type AcceptanceState = 'idle' | 'connecting' | 'online' | 'retrying' | 'pausing' | 'pauseFailed'
type StaffSession = { userID: number; token: string }
type Lease = StaffSession & { id: string; started: boolean; expiresBy?: number }
const acceptanceKey: InjectionKey<ReturnType<typeof createSupportChatAcceptance>> = Symbol('support chat acceptance')

export function useVisitorSupportAvailability(enabled: () => boolean) {
  const availability = ref<SupportChatAvailability>('unknown')
  const refresh = useSupportChatPolling(enabled, async signal => {
    try {
      const current = await visitorSupportChatAPI.availability(signal)
      if (!signal.aborted) availability.value = current
    } catch (error) {
      if (!signal.aborted) availability.value = 'unknown'
      throw error
    }
  }, AVAILABILITY_DELAY)

  function clear() { availability.value = 'unknown' }
  function clearWhenHidden() { if (document.hidden) clear() }
  watch(enabled, active => { if (!active) clear() }, { flush: 'sync' })
  onMounted(() => {
    document.addEventListener('visibilitychange', clearWhenHidden)
    window.addEventListener('offline', clear)
    window.addEventListener('online', refresh)
  })
  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', clearWhenHidden)
    window.removeEventListener('offline', clear)
    window.removeEventListener('online', refresh)
  })
  return availability
}

export function provideSupportChatAcceptance(session: () => StaffSession | null) {
  provide(acceptanceKey, createSupportChatAcceptance(session))
}

export function useSupportChatAcceptance() {
  const acceptance = inject(acceptanceKey)
  if (!acceptance) throw new Error('Missing support chat acceptance provider')
  return acceptance
}

function createSupportChatAcceptance(session: () => StaffSession | null) {
  const wantingToAccept = ref(false)
  const acceptanceState = ref<AcceptanceState>('idle')
  let lease: Lease | undefined
  let toggleVersion = 0
  let expiryTimer: number | undefined
  let confirmedUntil = 0
  let pauseRetryTimer: number | undefined
  let pauseExpiryTimer: number | undefined
  let disposed = false
  let pausingUserID: number | undefined

  function clearPauseTimers() {
    pausingUserID = undefined
    window.clearTimeout(pauseRetryTimer)
    window.clearTimeout(pauseExpiryTimer)
  }

  function clearConfirmation() {
    window.clearTimeout(expiryTimer)
    confirmedUntil = 0
  }

  function stopAcceptance(reportFailure = false) {
    const version = ++toggleVersion
    clearPauseTimers()
    const current = lease
    clearConfirmation()
    lease = undefined
    wantingToAccept.value = false
    acceptanceState.value = current && reportFailure ? 'pausing' : 'idle'
    if (!current) return
    if (reportFailure) pausingUserID = current.userID
    // Use the lease owner's last credential, not the login which replaced it.
    // The server TTL covers rejected, lost, or cancelled release requests.
    const expiresBy = current.expiresBy ?? Date.now() + 100_000
    let attempts = 0
    function finish() {
      if (version !== toggleVersion || disposed) return
      clearPauseTimers()
      acceptanceState.value = 'idle'
    }
    async function pause() {
      try {
        await adminSupportChatAPI.setAvailability(current!.id, 'stop', current!.token)
        finish()
      } catch (error) {
        if (!reportFailure || disposed || version !== toggleVersion) return
        if (Date.now() >= expiresBy) { finish(); return }
        acceptanceState.value = 'pauseFailed'
        const delay = Math.max(Math.min(30_000, 5_000 * 2 ** attempts++), supportChatRetryDelay(error))
        if (Date.now() + delay < expiresBy && ![401, 403].includes(Number(supportChatErrorStatus(error)))) {
          pauseRetryTimer = window.setTimeout(() => void pause(), delay)
        }
      }
    }
    if (reportFailure && !disposed) pauseExpiryTimer = window.setTimeout(finish, Math.max(0, expiresBy - Date.now()))
    void pause()
  }

  const refresh = useSupportChatPolling(() => wantingToAccept.value, async signal => {
    const current = lease
    const signedIn = session()
    if (!current) return
    if (!signedIn || current.userID !== signedIn.userID) {
      stopAcceptance()
      return
    }
    if (!navigator.onLine) {
      clearConfirmation()
      acceptanceState.value = 'retrying'
      return
    }
    current.token = signedIn.token
    const requestStarted = Date.now()
    // Include the request timeout in the upper bound until a response confirms TTL.
    current.expiresBy = requestStarted + 100_000
    try {
      let result = await adminSupportChatAPI.setAvailability(current.id, current.started ? 'renew' : 'start', current.token, signal)
      if (signal.aborted || lease !== current) return
      if (!result?.accepting && current.started) {
        // Background timers can be suspended. Only an explicitly enabled tab may rejoin.
        current.started = false
        clearConfirmation()
        acceptanceState.value = 'connecting'
        current.expiresBy = Date.now() + 100_000
        result = await adminSupportChatAPI.setAvailability(current.id, 'start', current.token, signal)
        if (signal.aborted || lease !== current) return
      }
      current.started = result?.accepting === true
      clearConfirmation()
      const ttl = result?.lease_ttl_seconds ?? 0
      if (current.started && Number.isFinite(ttl) && ttl > 0) current.expiresBy = Date.now() + ttl * 1000
      confirmedUntil = current.started && Number.isFinite(ttl) ? requestStarted + ttl * 1000 : 0
      const remaining = confirmedUntil - Date.now()
      acceptanceState.value = remaining > 0 ? 'online' : 'retrying'
      if (remaining > 0) expiryTimer = window.setTimeout(checkExpiry, remaining)
    } catch (error) {
      if (signal.aborted || lease !== current) return
      clearConfirmation()
      const status = supportChatErrorStatus(error)
      if (status === 401 || status === 403) stopAcceptance()
      else acceptanceState.value = 'retrying'
      throw error
    }
  }, RENEWAL_DELAY, true)

  function checkExpiry() {
    if (acceptanceState.value === 'online' && Date.now() >= confirmedUntil) {
      clearConfirmation()
      acceptanceState.value = 'connecting'
    }
  }

  function onVisible() { if (!document.hidden) checkExpiry() }
  function onOffline() {
    if (!lease) return
    refresh()
    clearConfirmation()
    acceptanceState.value = 'retrying'
  }
  function onPageHide() { if (lease) stopAcceptance() }

  function onAuthStorage(event: StorageEvent) {
    const owner = lease?.userID ?? pausingUserID
    if (owner === undefined || event.storageArea !== window.localStorage) return
    if (event.key === null || (event.key === 'auth_token' && !event.newValue)) {
      stopAcceptance()
    } else if (event.key === 'auth_user') {
      let actor: number | undefined
      try { actor = JSON.parse(event.newValue ?? 'null')?.id } catch { /* Invalid session */ }
      if (actor !== owner) stopAcceptance()
    }
  }

  watch(() => session()?.userID, userID => {
    const owner = lease?.userID ?? pausingUserID
    if (owner !== undefined && owner !== userID) stopAcceptance()
  })

  onMounted(() => {
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('offline', onOffline)
    window.addEventListener('online', refresh)
    window.addEventListener('pagehide', onPageHide)
    window.addEventListener('storage', onAuthStorage)
  })
  onBeforeUnmount(() => {
    disposed = true
    clearPauseTimers()
    document.removeEventListener('visibilitychange', onVisible)
    window.removeEventListener('offline', onOffline)
    window.removeEventListener('online', refresh)
    window.removeEventListener('pagehide', onPageHide)
    window.removeEventListener('storage', onAuthStorage)
    onPageHide()
  })

  function toggleAcceptance() {
    if (wantingToAccept.value) {
      stopAcceptance(true)
      return
    }
    const current = session()
    if (!current) return
    clearPauseTimers()
    ++toggleVersion
    lease = { ...current, id: newSupportChatID(), started: false }
    acceptanceState.value = 'connecting'
    wantingToAccept.value = true
  }

  return { wantingToAccept, acceptanceState, toggleAcceptance }
}

import { defineStore } from 'pinia'
import { ref, computed, watch } from 'vue'
import { announcementsAPI } from '@/api'
import type { UserAnnouncement } from '@/types'
import { useAuthStore } from './auth'

const THROTTLE_MS = 20 * 60 * 1000 // 20 minutes
const DISMISSED_BROADCASTS_KEY = 'modurelay:dismissed-broadcasts'

export const useAnnouncementStore = defineStore('announcements', () => {
  const authStore = useAuthStore()

  // State
  const announcements = ref<UserAnnouncement[]>([])
  const allBroadcastAnnouncements = ref<UserAnnouncement[]>([])
  const loading = ref(false)
  const lastFetchTime = ref(0)
  const popupQueue = ref<UserAnnouncement[]>([])
  const currentPopup = ref<UserAnnouncement | null>(null)
  const currentDetailAnnouncement = ref<UserAnnouncement | null>(null)
  const dismissedBroadcastIds = ref(new Set<number>())
  let dismissedBroadcastUserId: number | null = null

  function syncDismissedBroadcasts(userId: number | null) {
    if (dismissedBroadcastUserId === userId) return
    dismissedBroadcastUserId = userId
    if (userId === null) {
      dismissedBroadcastIds.value = new Set()
      return
    }

    try {
      const raw = sessionStorage.getItem(`${DISMISSED_BROADCASTS_KEY}:${userId}`)
      const ids: unknown = raw ? JSON.parse(raw) : []
      dismissedBroadcastIds.value = new Set(
        Array.isArray(ids) ? ids.filter((id): id is number => Number.isSafeInteger(id)) : []
      )
    } catch {
      dismissedBroadcastIds.value = new Set()
    }
  }

  watch(
    () => authStore.user?.id ?? null,
    syncDismissedBroadcasts,
    { immediate: true }
  )

  // Session-scoped dedup set — not reactive, used as plain lookup only
  let shownPopupIds = new Set<number>()
  let fetchGeneration = 0

  // Getters
  const unreadCount = computed(() =>
    announcements.value.filter((a) => !a.read_at).length
  )
  const broadcastAnnouncements = computed(() => {
    const seen = new Set<number>()
    return [...allBroadcastAnnouncements.value, ...announcements.value]
      .filter((announcement) => announcement.notify_mode === 'broadcast')
      .filter((announcement) => {
        if (seen.has(announcement.id) || dismissedBroadcastIds.value.has(announcement.id)) return false
        seen.add(announcement.id)
        return true
      })
  })

  // Actions
  async function fetchAnnouncements(force = false) {
    const now = Date.now()
    if (!force && lastFetchTime.value > 0 && now - lastFetchTime.value < THROTTLE_MS) {
      return
    }

    // Set immediately to prevent concurrent duplicate requests
    lastFetchTime.value = now
    const generation = ++fetchGeneration

    try {
      loading.value = true
      const all = await announcementsAPI.list(false)
      if (generation !== fetchGeneration) return
      allBroadcastAnnouncements.value = all.filter((announcement) => announcement.notify_mode === 'broadcast')
      announcements.value = all.slice(0, 20)
      enqueueNewPopups()
    } catch (err: any) {
      if (generation !== fetchGeneration) return
      // Revert throttle timestamp on failure so retry is allowed
      lastFetchTime.value = 0
      console.error('Failed to fetch announcements:', err)
    } finally {
      if (generation === fetchGeneration) loading.value = false
    }
  }

  function enqueueNewPopups() {
    const newPopups = announcements.value.filter(
      (a) => a.notify_mode === 'popup' && !a.read_at && !shownPopupIds.has(a.id)
    )
    if (newPopups.length === 0) return

    for (const p of newPopups) {
      if (!popupQueue.value.some((q) => q.id === p.id)) {
        popupQueue.value.push(p)
      }
    }

    if (!currentPopup.value) {
      showNextPopup()
    }
  }

  function showNextPopup() {
    if (popupQueue.value.length === 0) {
      currentPopup.value = null
      return
    }
    currentPopup.value = popupQueue.value.shift()!
    shownPopupIds.add(currentPopup.value.id)
  }

  function dismissBroadcast(id: number) {
    const next = new Set(dismissedBroadcastIds.value)
    next.add(id)
    dismissedBroadcastIds.value = next

    const userId = authStore.user?.id
    if (userId === undefined || userId === null) return
    try {
      sessionStorage.setItem(
        `${DISMISSED_BROADCASTS_KEY}:${userId}`,
        JSON.stringify([...next])
      )
    } catch {
      // The in-memory dismissal still applies when browser storage is unavailable.
    }
  }

  function openAnnouncementDetails(announcement: UserAnnouncement) {
    currentDetailAnnouncement.value = announcement
    if (!announcement.read_at) void markAsRead(announcement.id)
  }

  function closeAnnouncementDetails() {
    currentDetailAnnouncement.value = null
  }

  async function dismissPopup() {
    if (!currentPopup.value) return
    const id = currentPopup.value.id
    currentPopup.value = null

    // Mark as read (fire-and-forget, UI already updated)
    markAsRead(id)

    // Show next popup after a short delay
    if (popupQueue.value.length > 0) {
      setTimeout(() => showNextPopup(), 300)
    }
  }

  async function markAsRead(id: number) {
    try {
      await announcementsAPI.markRead(id)
      const ann = announcements.value.find((a) => a.id === id)
        ?? allBroadcastAnnouncements.value.find((a) => a.id === id)
      if (ann) {
        ann.read_at = new Date().toISOString()
      }
      return true
    } catch (err: any) {
      console.error('Failed to mark announcement as read:', err)
      return false
    }
  }

  async function markAllAsRead() {
    const unread = announcements.value.filter((a) => !a.read_at)
    if (unread.length === 0) return

    try {
      loading.value = true
      const results = await Promise.allSettled(unread.map(async (a) => {
        await announcementsAPI.markRead(a.id)
        a.read_at = new Date().toISOString()
      }))
      const failure = results.find((result) => result.status === 'rejected')
      if (failure) throw failure.reason
    } catch (err: any) {
      console.error('Failed to mark all as read:', err)
      throw err
    } finally {
      loading.value = false
    }
  }

  function reset() {
    fetchGeneration++
    announcements.value = []
    allBroadcastAnnouncements.value = []
    lastFetchTime.value = 0
    shownPopupIds = new Set()
    popupQueue.value = []
    currentPopup.value = null
    currentDetailAnnouncement.value = null
    dismissedBroadcastIds.value = new Set()
    dismissedBroadcastUserId = null
    syncDismissedBroadcasts(authStore.user?.id ?? null)
    loading.value = false
  }

  return {
    // State
    announcements,
    loading,
    currentPopup,
    currentDetailAnnouncement,
    broadcastAnnouncements,
    // Getters
    unreadCount,
    // Actions
    fetchAnnouncements,
    dismissPopup,
    dismissBroadcast,
    openAnnouncementDetails,
    closeAnnouncementDetails,
    markAsRead,
    markAllAsRead,
    reset,
  }
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAnnouncementStore } from '../announcements'
import { useAuthStore } from '../auth'
import type { UserAnnouncement } from '@/types'

const listAnnouncements = vi.hoisted(() => vi.fn())
const markRead = vi.hoisted(() => vi.fn())
vi.mock('@/api', () => ({ announcementsAPI: { list: listAnnouncements, markRead } }))

const notice = (id: number, notify_mode: string = 'broadcast'): UserAnnouncement => ({
  id,
  title: `Notice ${id}`,
  content: `Details ${id}`,
  notify_mode,
  created_at: '2026-09-18T00:00:00Z',
  updated_at: '2026-09-18T00:00:00Z',
} as UserAnnouncement)

beforeEach(() => {
  setActivePinia(createPinia())
  sessionStorage.clear()
  listAnnouncements.mockReset()
  markRead.mockReset().mockResolvedValue(undefined)
  useAuthStore().user = { id: 7 } as any
})

afterEach(() => vi.restoreAllMocks())

describe('announcement broadcasts', () => {
  it('dismisses only the selected broadcast without marking it read', () => {
    const store = useAnnouncementStore()
    store.announcements = [notice(1), notice(2), notice(3, 'silent')]

    expect(store.broadcastAnnouncements.map(item => item.id)).toEqual([1, 2])

    store.dismissBroadcast(1)

    expect(store.broadcastAnnouncements.map(item => item.id)).toEqual([2])
    expect(markRead).not.toHaveBeenCalled()
  })

  it('keeps other and newly fetched broadcasts visible after a dismissal', () => {
    const store = useAnnouncementStore()
    store.announcements = [notice(1), notice(2)]
    store.dismissBroadcast(1)

    store.announcements.push(notice(3))

    expect(store.broadcastAnnouncements.map(item => item.id)).toEqual([2, 3])
  })

  it('keeps broadcasts beyond the 20-item popup list visible', async () => {
    const store = useAnnouncementStore()
    const recentNotices = Array.from({ length: 20 }, (_, index) => notice(index + 1, 'silent'))
    listAnnouncements.mockResolvedValue([...recentNotices, notice(21)])

    await store.fetchAnnouncements()

    expect(store.announcements).toHaveLength(20)
    expect(store.broadcastAnnouncements.map(item => item.id)).toEqual([21])

    store.openAnnouncementDetails(store.broadcastAnnouncements[0])
    await vi.waitFor(() => expect(store.broadcastAnnouncements[0].read_at).toBeTruthy())
  })

  it('opens broadcast details and marks the announcement read', () => {
    const store = useAnnouncementStore()
    const item = notice(1)
    store.announcements = [item]

    store.openAnnouncementDetails(item)

    expect(store.currentDetailAnnouncement).toEqual(item)
    expect(markRead).toHaveBeenCalledWith(1)

    store.closeAnnouncementDetails()
    expect(store.currentDetailAnnouncement).toBeNull()
  })
})

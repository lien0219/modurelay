import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import AnnouncementBroadcast from '../AnnouncementBroadcast.vue'
import { useAnnouncementStore } from '@/stores/announcements'
import { useAuthStore } from '@/stores/auth'
import type { UserAnnouncement } from '@/types'

const markRead = vi.hoisted(() => vi.fn().mockResolvedValue(undefined))
vi.mock('@/api', () => ({ announcementsAPI: { list: vi.fn(), markRead } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

const announcement = (
  id: number,
  notify_mode: UserAnnouncement['notify_mode'] = 'broadcast',
  created_at = '2026-09-18T00:00:00Z',
  content = `Broadcast details ${id}`
): UserAnnouncement => ({
  id,
  title: `Notice ${id}`,
  content,
  notify_mode,
  created_at,
  updated_at: created_at,
})

beforeEach(() => {
  setActivePinia(createPinia())
  sessionStorage.clear()
  markRead.mockClear()
  useAuthStore().user = { id: 7 } as any
})

describe('AnnouncementBroadcast', () => {
  it('scrolls a long single announcement and keeps the duplicate copy clickable', async () => {
    vi.spyOn(window, 'matchMedia').mockReturnValue({
      matches: false,
      media: '(prefers-reduced-motion: reduce)',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })
    const store = useAnnouncementStore()
    store.announcements = [announcement(1, 'broadcast', undefined, 'A long announcement message')]
    const wrapper = mount(AnnouncementBroadcast, { global: { stubs: { Icon: true } } })
    const viewport = wrapper.get('[data-testid="announcement-broadcast-message"]')
    const copy = wrapper.get('[data-testid="announcement-broadcast-message-copy"]')
    Object.defineProperty(viewport.element, 'clientWidth', { configurable: true, value: 100 })
    Object.defineProperty(copy.element, 'scrollWidth', { configurable: true, value: 300 })
    window.dispatchEvent(new Event('resize'))
    await nextTick()

    expect(wrapper.get('[data-testid="announcement-broadcast-track"]').classes()).toContain('is-scrolling')
    const duplicateCopy = wrapper.get('[data-testid="announcement-broadcast-message-copy-duplicate"]')
    expect(duplicateCopy.attributes('aria-hidden')).toBe('true')

    await duplicateCopy.trigger('click')

    expect(store.currentDetailAnnouncement?.id).toBe(1)
    expect(markRead).toHaveBeenCalledWith(1)
  })

  it('scrolls a short single announcement with enough copies to fill the ticker', async () => {
    vi.spyOn(window, 'matchMedia').mockReturnValue({
      matches: false,
      media: '(prefers-reduced-motion: reduce)',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })
    useAnnouncementStore().announcements = [announcement(1)]
    const wrapper = mount(AnnouncementBroadcast, { global: { stubs: { Icon: true } } })
    const viewport = wrapper.get('[data-testid="announcement-broadcast-message"]')
    const copy = wrapper.get('[data-testid="announcement-broadcast-message-copy"]')
    Object.defineProperty(viewport.element, 'clientWidth', { configurable: true, value: 180 })
    Object.defineProperty(copy.element, 'scrollWidth', { configurable: true, value: 60 })
    window.dispatchEvent(new Event('resize'))
    await nextTick()

    expect(wrapper.get('[data-testid="announcement-broadcast-track"]').classes()).toContain('is-scrolling')
    expect(wrapper.findAll('[data-testid="announcement-broadcast-message-copy-duplicate"]').length).toBeGreaterThan(1)
  })

  it('keeps the announcement still for reduced motion', async () => {
    vi.spyOn(window, 'matchMedia').mockReturnValue({
      matches: true,
      media: '(prefers-reduced-motion: reduce)',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })
    useAnnouncementStore().announcements = [announcement(1)]
    const wrapper = mount(AnnouncementBroadcast, { global: { stubs: { Icon: true } } })

    expect(wrapper.find('[data-testid="announcement-broadcast-track"].is-scrolling').exists()).toBe(false)
    expect(wrapper.find('[data-testid="announcement-broadcast-message-copy-duplicate"]').exists()).toBe(false)

    wrapper.unmount()
    useAnnouncementStore().announcements = [announcement(2, 'broadcast', undefined, 'A long announcement message')]
    const longWrapper = mount(AnnouncementBroadcast, { global: { stubs: { Icon: true } } })
    const viewport = longWrapper.get('[data-testid="announcement-broadcast-message"]')
    const copy = longWrapper.get('[data-testid="announcement-broadcast-message-copy"]')
    Object.defineProperty(viewport.element, 'clientWidth', { configurable: true, value: 100 })
    Object.defineProperty(copy.element, 'scrollWidth', { configurable: true, value: 300 })
    window.dispatchEvent(new Event('resize'))
    await nextTick()

    expect(longWrapper.get('[data-testid="announcement-broadcast"]').classes()).toContain('is-paused')
    expect(longWrapper.find('[data-testid="announcement-broadcast-message-copy-duplicate"]').exists()).toBe(false)
  })

  it('shows one announcement at a time in publication order with manual navigation', async () => {
    const store = useAnnouncementStore()
    store.announcements = [
      announcement(2, 'broadcast', '2026-09-18T00:00:00Z'),
      announcement(1, 'broadcast', '2026-09-19T00:00:00Z'),
      announcement(3, 'popup', '2026-09-20T00:00:00Z'),
    ]
    const wrapper = mount(AnnouncementBroadcast, { global: { stubs: { Icon: true } } })

    expect(wrapper.findAll('[data-testid^="announcement-broadcast-item-"]')).toHaveLength(1)
    expect(wrapper.find('[data-testid="announcement-broadcast-item-1"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="announcement-broadcast-position"]').text()).toBe('1 / 2')
    expect(wrapper.get('[data-testid="announcement-broadcast-previous"]').attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="announcement-broadcast-next"]').trigger('click')

    expect(wrapper.find('[data-testid="announcement-broadcast-item-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="announcement-broadcast-item-2"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="announcement-broadcast-position"]').text()).toBe('2 / 2')
    expect(wrapper.get('[data-testid="announcement-broadcast-next"]').attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="announcement-broadcast-item-2"]').trigger('click')

    expect(store.currentDetailAnnouncement?.id).toBe(2)
    expect(markRead).toHaveBeenCalledWith(2)
  })

  it('dismisses the selected item, advances to the next, and preserves selection when a new item arrives', async () => {
    const store = useAnnouncementStore()
    store.announcements = [announcement(1), announcement(2, 'broadcast', '2026-09-19T00:00:00Z')]
    const wrapper = mount(AnnouncementBroadcast, { global: { stubs: { Icon: true } } })

    await wrapper.get('[data-testid="announcement-broadcast-dismiss"]').trigger('click')

    expect(store.broadcastAnnouncements.map(item => item.id)).toEqual([1])
    expect(wrapper.find('[data-testid="announcement-broadcast-item-1"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="announcement-broadcast-position"]').text()).toBe('1 / 1')
    expect(markRead).not.toHaveBeenCalled()

    store.announcements.push(announcement(3, 'broadcast', '2026-09-20T00:00:00Z'))
    await nextTick()

    expect(wrapper.find('[data-testid="announcement-broadcast-item-1"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="announcement-broadcast-position"]').text()).toBe('2 / 2')

    await wrapper.get('[data-testid="announcement-broadcast-previous"]').trigger('click')

    expect(wrapper.find('[data-testid="announcement-broadcast-item-3"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="announcement-broadcast-position"]').text()).toBe('1 / 2')
  })

  it('opens the selected announcement and excludes other notification modes', async () => {
    const store = useAnnouncementStore()
    store.announcements = [announcement(1), announcement(2, 'popup')]
    const wrapper = mount(AnnouncementBroadcast, { global: { stubs: { Icon: true } } })

    await wrapper.get('[data-testid="announcement-broadcast-item-1"]').trigger('click')

    expect(store.currentDetailAnnouncement?.id).toBe(1)
    expect(markRead).toHaveBeenCalledWith(1)
  })

  it('auto-advances, pausing while hovered or keyboard-focused', async () => {
    vi.useFakeTimers()
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    vi.spyOn(window, 'matchMedia').mockReturnValue({
      matches: false,
      media: '(prefers-reduced-motion: reduce)',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })
    const store = useAnnouncementStore()
    store.announcements = [announcement(1), announcement(2, 'broadcast', '2026-09-19T00:00:00Z')]
    const wrapper = mount(AnnouncementBroadcast, { global: { stubs: { Icon: true } } })
    const region = wrapper.get('[data-testid="announcement-broadcast"]')

    expect(wrapper.find('[data-testid="announcement-broadcast-item-2"]').exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(8000)
    await nextTick()
    expect(wrapper.find('[data-testid="announcement-broadcast-item-1"]').exists()).toBe(true)

    await region.trigger('mouseenter')
    await vi.advanceTimersByTimeAsync(8000)
    expect(wrapper.find('[data-testid="announcement-broadcast-item-1"]').exists()).toBe(true)

    await region.trigger('mouseleave')
    await region.trigger('focusin')
    await vi.advanceTimersByTimeAsync(8000)
    expect(wrapper.find('[data-testid="announcement-broadcast-item-1"]').exists()).toBe(true)

    await region.trigger('focusout')
    await vi.advanceTimersByTimeAsync(8000)
    await nextTick()
    expect(wrapper.find('[data-testid="announcement-broadcast-item-2"]').exists()).toBe(true)
  })

  it('does not auto-advance when reduced motion is enabled', async () => {
    vi.useFakeTimers()
    vi.spyOn(window, 'matchMedia').mockReturnValue({
      matches: true,
      media: '(prefers-reduced-motion: reduce)',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })
    useAnnouncementStore().announcements = [announcement(1), announcement(2, 'broadcast', '2026-09-19T00:00:00Z')]

    const wrapper = mount(AnnouncementBroadcast, { global: { stubs: { Icon: true } } })
    await vi.advanceTimersByTimeAsync(30000)
    await nextTick()

    expect(wrapper.find('[data-testid="announcement-broadcast-item-2"]').exists()).toBe(true)
  })
})

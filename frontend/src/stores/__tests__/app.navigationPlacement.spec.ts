import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useAppStore, type NavigationPlacement } from '@/stores/app'

const storageKey = 'modurelay-navigation-placement'

beforeEach(() => {
  localStorage.clear()
  setActivePinia(createPinia())
})

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
})

describe('navigation placement preference', () => {
  it('defaults to the left and ignores malformed saved values', () => {
    expect(useAppStore().navigationPlacement).toBe('left')
    localStorage.setItem(storageKey, 'floating')
    setActivePinia(createPinia())
    expect(useAppStore().navigationPlacement).toBe('left')
  })

  it.each<NavigationPlacement>(['left', 'right', 'bottom'])('restores a saved %s position without a later layout change', placement => {
    localStorage.setItem(storageKey, placement)
    expect(useAppStore().navigationPlacement).toBe(placement)
  })

  it('persists a valid choice across stores and retains it when transient state resets', () => {
    const store = useAppStore()
    store.setNavigationPlacement('bottom')
    store.reset()
    expect(store.navigationPlacement).toBe('bottom')
    expect(localStorage.getItem(storageKey)).toBe('bottom')
    setActivePinia(createPinia())
    expect(useAppStore().navigationPlacement).toBe('bottom')
  })

  it('rejects invalid runtime input without replacing a valid preference', () => {
    const store = useAppStore()
    store.setNavigationPlacement('right')
    store.setNavigationPlacement('floating' as NavigationPlacement)
    expect(store.navigationPlacement).toBe('right')
    expect(localStorage.getItem(storageKey)).toBe('right')
  })

  it('falls back safely when storage cannot be read', () => {
    vi.spyOn(localStorage, 'getItem').mockImplementation(() => { throw new DOMException('Blocked', 'SecurityError') })
    expect(useAppStore().navigationPlacement).toBe('left')
  })

  it('still changes the active layout when storage is unavailable', () => {
    const store = useAppStore()
    vi.spyOn(localStorage, 'setItem').mockImplementation(() => { throw new DOMException('Full', 'QuotaExceededError') })
    expect(() => store.setNavigationPlacement('bottom')).not.toThrow()
    expect(store.navigationPlacement).toBe('bottom')
  })
})

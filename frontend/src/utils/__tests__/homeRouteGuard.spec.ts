import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Router } from 'vue-router'
import { installHomeRouteGuard } from '../homeRouteGuard'

describe('home route guard', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    document.body.className = ''
    document.body.style.removeProperty('overflow')
    vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
    vi.spyOn(window, 'requestAnimationFrame').mockReturnValue(0)
    vi.spyOn(window, 'setTimeout').mockReturnValue(0)
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('preserves the scroll lock while the home responsibility dialog is open', () => {
    const dialog = document.createElement('div')
    dialog.className = 'home-responsibility-dialog-overlay'
    dialog.setAttribute('role', 'dialog')
    dialog.setAttribute('aria-modal', 'true')
    document.body.append(dialog)
    document.body.classList.add('modal-open')
    document.body.style.overflow = 'hidden'

    const router = {
      currentRoute: { value: { path: '/home' } },
      afterEach: vi.fn()
    } as unknown as Router

    installHomeRouteGuard(router)

    expect(document.body.classList.contains('modal-open')).toBe(true)
    expect(document.body.style.overflow).toBe('hidden')
  })

  it('clears stale modal scroll locks when no home dialog is open', () => {
    document.body.classList.add('modal-open')
    document.body.style.overflow = 'hidden'

    const router = {
      currentRoute: { value: { path: '/home' } },
      afterEach: vi.fn()
    } as unknown as Router

    installHomeRouteGuard(router)

    expect(document.body.classList.contains('modal-open')).toBe(false)
    expect(document.body.style.overflow).toBe('')
  })
})

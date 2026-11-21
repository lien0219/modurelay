import { afterEach, describe, expect, it, vi } from 'vitest'
import { getVisibleViewport } from '@/utils/viewport'

describe('getVisibleViewport', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('uses the layout viewport when the visual viewport API is unavailable', () => {
    vi.stubGlobal('visualViewport', undefined)
    expect(getVisibleViewport()).toEqual({ left: 0, top: 0, right: window.innerWidth, bottom: window.innerHeight, width: window.innerWidth, height: window.innerHeight })
  })

  it('keeps zoomed and keyboard-reduced bounds in layout viewport coordinates', () => {
    vi.stubGlobal('visualViewport', { offsetLeft: 60, offsetTop: 120, width: 280, height: 300 })
    expect(getVisibleViewport()).toEqual({ left: 60, top: 120, right: 340, bottom: 420, width: 280, height: 300 })
  })
})

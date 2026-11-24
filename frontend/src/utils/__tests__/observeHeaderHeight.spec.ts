import { afterEach, describe, expect, it, vi } from 'vitest'

import { observeHeaderHeight } from '../observeHeaderHeight'

describe('observeHeaderHeight', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('updates the layout height when the observed header resizes and disconnects on cleanup', () => {
    let height = 120
    let resize: ResizeObserverCallback | undefined
    const disconnect = vi.fn()

    class ResizeObserverMock {
      constructor(callback: ResizeObserverCallback) {
        resize = callback
      }

      observe = vi.fn()
      unobserve = vi.fn()
      disconnect = disconnect
    }

    vi.stubGlobal('ResizeObserver', ResizeObserverMock)

    const header = document.createElement('header')
    const layout = document.createElement('div')
    vi.spyOn(header, 'getBoundingClientRect').mockImplementation(() => ({ height } as DOMRect))

    const stopObserving = observeHeaderHeight(header, layout)

    expect(layout.style.getPropertyValue('--console-header-height')).toBe('120px')
    expect(resize).toBeDefined()

    height = 164
    resize?.([], {} as ResizeObserver)

    expect(layout.style.getPropertyValue('--console-header-height')).toBe('164px')

    stopObserving()

    expect(disconnect).toHaveBeenCalledOnce()
    expect(layout.style.getPropertyValue('--console-header-height')).toBe('')
  })
})

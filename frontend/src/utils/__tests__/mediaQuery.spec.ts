import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import { getReducedMotionQuery, listenToMediaQuery } from '../mediaQuery'
import { usePrefersReducedMotion } from '@/composables/usePrefersReducedMotion'

afterEach(() => vi.unstubAllGlobals())

describe('media query compatibility', () => {
  it('subscribes and unsubscribes through the modern EventTarget API', () => {
    const media = { addEventListener: vi.fn(), removeEventListener: vi.fn() } as unknown as MediaQueryList
    const listener = vi.fn()
    const stop = listenToMediaQuery(media, listener)
    expect(media.addEventListener).toHaveBeenCalledWith('change', listener)
    stop()
    expect(media.removeEventListener).toHaveBeenCalledWith('change', listener)
  })

  it('keeps reactive reduced motion and cleanup working with legacy WebKit listeners', async () => {
    let matches = false
    let changed: (() => void) | undefined
    const remove = vi.fn()
    vi.stubGlobal('matchMedia', vi.fn(() => ({
      get matches() { return matches },
      addListener: (listener: () => void) => { changed = listener },
      removeListener: remove
    })))
    const wrapper = mount(defineComponent({
      setup() { return { reduced: usePrefersReducedMotion() } },
      template: '<span>{{ reduced }}</span>'
    }))
    expect(wrapper.text()).toBe('false')
    matches = true
    changed?.()
    await nextTick()
    expect(wrapper.text()).toBe('true')
    wrapper.unmount()
    expect(remove).toHaveBeenCalledWith(changed)
  })

  it('allows static content when the query API is unavailable', () => {
    vi.stubGlobal('matchMedia', undefined)
    expect(getReducedMotionQuery()).toBeNull()
    expect(() => listenToMediaQuery(null, vi.fn())()).not.toThrow()
  })
})

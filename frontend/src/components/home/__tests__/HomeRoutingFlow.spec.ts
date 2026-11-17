import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import HomeRoutingFlow from '../HomeRoutingFlow.vue'

const props = {
  name: 'ModuRelay',
  logo: '/logo.svg',
  inputs: ['AI workflows', 'AI product development', 'Custom software'],
  outputs: ['OpenAI', 'Anthropic', 'Gemini', 'DeepSeek'],
  capabilities: ['Compatible API', 'Policy routing', 'Usage records'],
  label: 'Unified relay',
  previewLabel: 'Interactive illustration'
}

const wrappers: VueWrapper[] = []
let intersectionCallback: IntersectionObserverCallback | undefined
let media: MediaQueryList
let motionListeners: Set<(event: MediaQueryListEvent) => void>
let visibility: DocumentVisibilityState
let disconnect: ReturnType<typeof vi.fn>

function mountFlow(overrides: Partial<typeof props> & { locale?: 'zh' | 'en' } = {}) {
  const wrapper = mount(HomeRoutingFlow, { props: { ...props, ...overrides } })
  wrappers.push(wrapper)
  return wrapper
}

async function setVisible(visible: boolean) {
  intersectionCallback?.(
    [
      { isIntersecting: visible, intersectionRatio: visible ? 1 : 0 }
    ] as IntersectionObserverEntry[],
    {} as IntersectionObserver
  )
  await nextTick()
}

async function setReducedMotion(reduced: boolean) {
  Object.defineProperty(media, 'matches', { configurable: true, value: reduced })
  motionListeners.forEach((listener) => listener({ matches: reduced } as MediaQueryListEvent))
  await nextTick()
}

beforeEach(() => {
  vi.useFakeTimers()
  visibility = 'visible'
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility)
  motionListeners = new Set()
  media = {
    matches: false,
    addEventListener: vi.fn((_event, listener) => motionListeners.add(listener)),
    removeEventListener: vi.fn((_event, listener) => motionListeners.delete(listener))
  } as unknown as MediaQueryList
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => media)
  )
  disconnect = vi.fn()
  intersectionCallback = undefined
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(callback: IntersectionObserverCallback) {
        intersectionCallback = callback
      }
      observe = vi.fn()
      disconnect = disconnect
    }
  )
})

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.clearAllTimers()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('HomeRoutingFlow', () => {
  it('keeps route entries visible and uses the illustration label only for accessibility', () => {
    const wrapper = mountFlow()
    for (const text of [
      props.name,
      props.label,
      ...props.inputs,
      ...props.outputs,
      ...props.capabilities
    ]) {
      expect(wrapper.text()).toContain(text)
    }
    expect(wrapper.attributes('aria-label')).toBe(props.previewLabel)
    expect(wrapper.text()).not.toContain(props.previewLabel)
    expect(wrapper.find('.home-flow-hint').exists()).toBe(false)
    expect(wrapper.find('.home-flow-controls').exists()).toBe(false)
    expect(wrapper.find('.home-flow-playback').exists()).toBe(false)
    expect(wrapper.get('svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.findAll('.home-flow-input')).toHaveLength(3)
    expect(wrapper.findAll('.home-flow-output')).toHaveLength(4)
  })

  it('updates the selected route from both sets of accessible buttons', async () => {
    const wrapper = mountFlow()
    await wrapper.findAll('.home-flow-input')[2].trigger('click')
    await wrapper.findAll('.home-flow-output')[1].trigger('click')
    expect(
      wrapper.findAll('.home-flow-input').map((button) => button.attributes('aria-pressed'))
    ).toEqual(['false', 'false', 'true'])
    expect(
      wrapper.findAll('.home-flow-output').map((button) => button.attributes('aria-pressed'))
    ).toEqual(['false', 'true', 'false', 'false'])
    expect(wrapper.get('.home-flow-selection').text()).toContain('Custom software')
    expect(wrapper.get('.home-flow-selection').text()).toContain('Anthropic')
    expect(wrapper.get('.home-flow-trace-input').attributes('d')).toContain('266.667')
    expect(wrapper.get('.home-flow-trace-output').attributes('d')).toContain('120')
  })

  it('lets keyboard-native buttons select the capability displayed on the core', async () => {
    const wrapper = mountFlow()
    await wrapper.findAll('.home-flow-step')[1].trigger('click')
    expect(
      wrapper.get('.home-flow-core:not([aria-hidden]) .home-flow-core-capability').text()
    ).toBe('Policy routing')
    expect(wrapper.findAll('.home-flow-step')[1].attributes('aria-pressed')).toBe('true')
    expect(wrapper.emitted()).not.toHaveProperty('request')
  })

  it('reconciles selections when localized or configured entries change', async () => {
    const wrapper = mountFlow()
    await wrapper.findAll('.home-flow-output')[3].trigger('click')
    await wrapper.setProps({ outputs: ['Enterprise model'], inputs: [], capabilities: [] })
    expect(wrapper.get('.home-flow-output').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('.home-flow-selection').text()).toContain('Enterprise model')
    expect(wrapper.get('.home-flow-core-capability').text()).toBe(props.label)
    expect(wrapper.find('.home-flow-trace-input').exists()).toBe(false)
  })

  it('starts only in view and advances all three selections every four seconds', async () => {
    const wrapper = mountFlow()
    await vi.advanceTimersByTimeAsync(8000)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.findAll('.home-flow-input')[0].attributes('aria-pressed')).toBe('true')

    await setVisible(true)
    expect(wrapper.classes()).toContain('is-playing')
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(3999)
    expect(wrapper.findAll('.home-flow-input')[0].attributes('aria-pressed')).toBe('true')
    await vi.advanceTimersByTimeAsync(1)
    for (const selector of ['.home-flow-input', '.home-flow-output', '.home-flow-step']) {
      expect(wrapper.findAll(selector)[1].attributes('aria-pressed')).toBe('true')
    }
    expect(
      wrapper.get('.home-flow-core:not([aria-hidden]) .home-flow-core-capability').text()
    ).toBe('Policy routing')
    expect(wrapper.get('[role="status"]').text()).toBe('')
    expect(wrapper.get('.home-flow-selection').attributes('aria-live')).toBeUndefined()
  })

  it('restarts the rotation delay after a manual selection and announces only that action', async () => {
    const wrapper = mountFlow()
    await setVisible(true)
    await vi.advanceTimersByTimeAsync(3000)
    await wrapper.findAll('.home-flow-output')[3].trigger('click')
    expect(wrapper.get('[role="status"]').text()).toContain('DeepSeek')

    await vi.advanceTimersByTimeAsync(3999)
    expect(wrapper.findAll('.home-flow-output')[3].attributes('aria-pressed')).toBe('true')
    await vi.advanceTimersByTimeAsync(1)
    expect(wrapper.findAll('.home-flow-output')[0].attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[role="status"]').text()).toContain('DeepSeek')
  })

  it('keeps playing over blank space and pauses only on cards, controls or keyboard focus', async () => {
    const wrapper = mountFlow()
    await setVisible(true)
    await wrapper.trigger('pointerenter', { pointerType: 'mouse' })
    expect(vi.getTimerCount()).toBe(1)
    expect(wrapper.classes()).toContain('is-playing')
    await wrapper.get('.home-flow-stage').trigger('pointerenter', { pointerType: 'mouse' })
    await vi.advanceTimersByTimeAsync(4000)
    expect(wrapper.findAll('.home-flow-input')[1].attributes('aria-pressed')).toBe('true')

    const input = wrapper.findAll('.home-flow-input')[1]
    await input.trigger('pointerenter', { pointerType: 'mouse' })
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-playing')
    expect(wrapper.attributes('style')).toContain('--flow-play-state: paused')
    await vi.advanceTimersByTimeAsync(12000)
    expect(input.attributes('aria-pressed')).toBe('true')

    await input.trigger('pointerleave')
    expect(vi.getTimerCount()).toBe(1)
    await wrapper.get('.home-flow-step').trigger('focusin')
    expect(vi.getTimerCount()).toBe(0)
    await wrapper.trigger('focusout', { relatedTarget: wrapper.get('.home-flow-step').element })
    expect(vi.getTimerCount()).toBe(0)
    await wrapper.trigger('focusout', { relatedTarget: null })
    expect(vi.getTimerCount()).toBe(1)
    await input.trigger('pointerenter', { pointerType: 'touch' })
    expect(wrapper.classes()).toContain('is-playing')

    for (const selector of ['.home-flow-output', '.home-flow-step', '.home-flow-card-stack']) {
      const region = wrapper.get(selector)
      await region.trigger('pointerenter', { pointerType: 'mouse' })
      expect(vi.getTimerCount()).toBe(0)
      await region.trigger('pointerleave')
      expect(vi.getTimerCount()).toBe(1)
    }
  })

  it('stays static without intersection observation while retaining manual selections', async () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const wrapper = mountFlow()
    expect(wrapper.classes()).not.toContain('is-playing')
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
    expect(wrapper.attributes('style')).toContain('--flow-play-state: paused')
    await vi.advanceTimersByTimeAsync(12000)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.findAll('.home-flow-input')[0].attributes('aria-pressed')).toBe('true')

    await wrapper.findAll('.home-flow-input')[2].trigger('click')
    await wrapper.findAll('.home-flow-output')[1].trigger('click')
    await wrapper.findAll('.home-flow-step')[2].trigger('click')
    expect(wrapper.findAll('.home-flow-input')[2].attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('.home-flow-output')[1].attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('.home-flow-step')[2].attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('.home-flow-core-capability').text()).toBe('Usage records')
    expect(wrapper.get('[role="status"]').text()).toContain('Anthropic')
    expect(vi.getTimerCount()).toBe(0)
  })

  it('stops timers and line motion while offscreen or in a hidden browser tab', async () => {
    const wrapper = mountFlow()
    await setVisible(true)
    await setVisible(false)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
    await vi.advanceTimersByTimeAsync(12000)
    expect(wrapper.findAll('.home-flow-input')[0].attributes('aria-pressed')).toBe('true')

    await setVisible(true)
    visibility = 'hidden'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.attributes('style')).toContain('--flow-play-state: paused')
    visibility = 'visible'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(4000)
    expect(wrapper.findAll('.home-flow-input')[1].attributes('aria-pressed')).toBe('true')
  })

  it('keeps reduced motion static while retaining manual node controls', async () => {
    await setReducedMotion(true)
    const wrapper = mountFlow({ locale: 'zh' })
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-playing')
    expect(wrapper.attributes('style')).toContain('--flow-play-state: paused')
    await wrapper.findAll('.home-flow-input')[2].trigger('click')
    expect(wrapper.findAll('.home-flow-input')[2].attributes('aria-pressed')).toBe('true')
    expect(vi.getTimerCount()).toBe(0)

    await setReducedMotion(false)
    expect(vi.getTimerCount()).toBe(1)
    await setReducedMotion(true)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
  })

  it('cleans up the timer, visibility listener, media listener and observer on unmount', async () => {
    const removeEventListener = vi.spyOn(document, 'removeEventListener')
    const wrapper = mountFlow()
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(1)
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
    expect(disconnect).toHaveBeenCalledOnce()
    expect(media.removeEventListener).toHaveBeenCalledWith('change', expect.any(Function))
    expect(removeEventListener).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
  })
})

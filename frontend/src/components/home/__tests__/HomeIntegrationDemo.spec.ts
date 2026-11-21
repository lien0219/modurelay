import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import HomeIntegrationDemo from '../HomeIntegrationDemo.vue'

const wrappers: VueWrapper[] = []
let intersectionCallback: IntersectionObserverCallback | undefined
let media: MediaQueryList
let motionListener: (() => void) | undefined
let reducedMotion: boolean
let visibility: DocumentVisibilityState
let disconnect: ReturnType<typeof vi.fn>
let writeText: ReturnType<typeof vi.fn>
const originalClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard')

function mountDemo(props: { locale?: 'zh' | 'en'; apiBaseUrl?: string } = {}, attachTo?: Element) {
  const wrapper = mount(HomeIntegrationDemo, {
    props: { apiBaseUrl: 'https://relay.example.com/', ...props },
    attachTo
  })
  wrappers.push(wrapper)
  return wrapper
}

async function setVisible(visible: boolean) {
  intersectionCallback?.(
    [{ isIntersecting: visible }] as IntersectionObserverEntry[],
    {} as IntersectionObserver
  )
  await nextTick()
}

async function setReducedMotion(value: boolean) {
  reducedMotion = value
  motionListener?.()
  await nextTick()
}

beforeEach(() => {
  vi.useFakeTimers()
  visibility = 'visible'
  reducedMotion = false
  motionListener = undefined
  intersectionCallback = undefined
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility)
  media = {
    get matches() {
      return reducedMotion
    },
    addEventListener: vi.fn((_event: string, listener: () => void) => {
      motionListener = listener
    }),
    removeEventListener: vi.fn()
  } as unknown as MediaQueryList
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => media)
  )
  disconnect = vi.fn()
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
  writeText = vi.fn().mockResolvedValue(undefined)
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText }
  })
})

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  if (originalClipboard) Object.defineProperty(navigator, 'clipboard', originalClipboard)
  else Reflect.deleteProperty(navigator, 'clipboard')
  vi.clearAllTimers()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('HomeIntegrationDemo', () => {
  it('shows three real setup steps and a standard code example with safe placeholders', () => {
    const wrapper = mountDemo()
    expect(wrapper.findAll('.integration-step strong').map((step) => step.text())).toEqual([
      '创建 API Key',
      '替换 Base URL',
      '配置策略与查询用量'
    ])
    expect(wrapper.findAll('[role="tab"]').map((tab) => tab.text())).toEqual([
      'TypeScript',
      'Python',
      'cURL'
    ])
    expect(wrapper.get('[role="tabpanel"]').text()).toContain('https://relay.example.com/v1')
    expect(wrapper.get('[role="tabpanel"]').text()).toContain('YOUR_API_KEY')
    expect(wrapper.get('[role="tabpanel"]').text()).toContain('YOUR_MODEL')
    expect(wrapper.get('[role="tabpanel"]').text()).toContain('chat.completions.create')
    expect(wrapper.text()).not.toMatch(/DogRouter|metadata|budget|播放|暂停/)
    expect(wrapper.get('[aria-live="polite"]').text()).toBe('')
  })

  it('switches the actual language example and keeps an already versioned base URL intact', async () => {
    const wrapper = mountDemo({ apiBaseUrl: 'https://relay.example.com/v1/' })
    const tabs = wrapper.findAll('[role="tab"]')
    await tabs[1].trigger('click')
    expect(tabs[1].attributes('aria-selected')).toBe('true')
    expect(wrapper.get('pre').text()).toContain('from openai import OpenAI')
    expect(wrapper.get('pre').text()).toContain('base_url="https://relay.example.com/v1"')
    expect(wrapper.get('pre').text()).not.toContain('/v1/v1')
    await tabs[2].trigger('click')
    expect(wrapper.get('pre').text()).toContain(
      "curl 'https://relay.example.com/v1/chat/completions'"
    )
    expect(wrapper.get('pre').text()).toContain('Authorization: Bearer YOUR_API_KEY')
    expect(wrapper.get('pre').text()).toContain('"model": "YOUR_MODEL"')
  })

  it('links manual setup steps to code line highlights', async () => {
    const wrapper = mountDemo()
    const steps = wrapper.findAll('.integration-step')
    await steps[1].trigger('click')
    expect(steps.map((step) => step.attributes('aria-pressed'))).toEqual(['false', 'true', 'false'])
    expect(
      wrapper
        .findAll('.integration-code-line.is-highlighted')
        .map((line) => line.text())
        .join('\n')
    ).toContain('baseURL')
    await steps[2].trigger('click')
    expect(wrapper.get('.integration-step[aria-pressed="true"] strong').text()).toBe(
      '配置策略与查询用量'
    )
    expect(wrapper.get('.integration-code-line.is-highlighted').text()).toContain(
      'chat.completions.create'
    )
  })

  it('supports keyboard tab selection with an associated panel and a single tab stop', async () => {
    const host = document.createElement('div')
    document.body.append(host)
    const wrapper = mountDemo({}, host)
    try {
      const tabs = wrapper.findAll<HTMLButtonElement>('[role="tab"]')
      tabs[0].element.focus()
      await tabs[0].trigger('keydown', { key: 'ArrowRight' })
      expect(document.activeElement).toBe(tabs[1].element)
      expect(tabs[1].attributes('tabindex')).toBe('0')
      expect(tabs[0].attributes('tabindex')).toBe('-1')
      expect(wrapper.get('[role="tabpanel"]').attributes('aria-labelledby')).toBe(
        tabs[1].attributes('id')
      )
      expect(tabs[1].attributes('aria-controls')).toBe(
        wrapper.get('[role="tabpanel"]').attributes('id')
      )
      await tabs[1].trigger('keydown', { key: 'End' })
      expect(document.activeElement).toBe(tabs[2].element)
      await tabs[2].trigger('keydown', { key: 'Home' })
      expect(document.activeElement).toBe(tabs[0].element)
    } finally {
      wrapper.unmount()
      host.remove()
    }
  })

  it('advances steps then languages only in view, without requests or automatic live announcements', async () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    const wrapper = mountDemo()
    expect(vi.getTimerCount()).toBe(0)
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(3200)
    expect(wrapper.findAll('.integration-step')[1].attributes('aria-pressed')).toBe('true')
    await vi.advanceTimersByTimeAsync(3200)
    expect(wrapper.findAll('.integration-step')[2].attributes('aria-pressed')).toBe('true')
    await vi.advanceTimersByTimeAsync(3200)
    expect(wrapper.findAll('.integration-step')[0].attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('[role="tab"]')[1].attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[aria-live="polite"]').text()).toBe('')
    expect(fetch).not.toHaveBeenCalled()
    expect(wrapper.emitted()).not.toHaveProperty('request')
  })

  it('keeps blank space playing and pauses only while controls or code are being used', async () => {
    const wrapper = mountDemo()
    await setVisible(true)
    await wrapper.trigger('pointerenter', { pointerType: 'mouse' })
    expect(vi.getTimerCount()).toBe(1)
    await wrapper.get('.integration-layout').trigger('pointerenter', { pointerType: 'mouse' })
    await vi.advanceTimersByTimeAsync(3200)
    expect(wrapper.findAll('.integration-step')[1].attributes('aria-pressed')).toBe('true')

    const panel = wrapper.get('[role="tabpanel"]')
    await panel.trigger('pointerenter', { pointerType: 'mouse' })
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.attributes('style')).toContain('--integration-play-state: paused')
    await panel.trigger('focusin')
    await panel.trigger('pointerleave')
    expect(vi.getTimerCount()).toBe(0)
    await wrapper.trigger('focusout', { relatedTarget: wrapper.get('[role="tab"]').element })
    expect(vi.getTimerCount()).toBe(0)
    await vi.advanceTimersByTimeAsync(9600)
    expect(wrapper.findAll('.integration-step')[1].attributes('aria-pressed')).toBe('true')
    await wrapper.trigger('focusout', { relatedTarget: null })
    expect(vi.getTimerCount()).toBe(1)
    await panel.trigger('pointerenter', { pointerType: 'touch' })
    expect(vi.getTimerCount()).toBe(1)

    for (const selector of ['.integration-step', '[role="tab"]', '.integration-copy']) {
      const control = wrapper.get(selector)
      await control.trigger('pointerenter', { pointerType: 'mouse' })
      expect(vi.getTimerCount()).toBe(0)
      await control.trigger('pointerleave')
      expect(vi.getTimerCount()).toBe(1)
    }
  })

  it('stops the demonstration offscreen, in the background and under reduced motion', async () => {
    const wrapper = mountDemo()
    await setVisible(true)
    expect(wrapper.classes()).toContain('is-motion-enabled')
    await setVisible(false)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
    await setVisible(true)
    visibility = 'hidden'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
    visibility = 'visible'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(vi.getTimerCount()).toBe(1)
    await setReducedMotion(true)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
    await wrapper.findAll('[role="tab"]')[2].trigger('click')
    expect(wrapper.findAll('[role="tab"]')[2].attributes('aria-selected')).toBe('true')
    await setReducedMotion(false)
    expect(vi.getTimerCount()).toBe(1)
  })

  it('copies the active plain text code with manual success or failure feedback', async () => {
    const wrapper = mountDemo({ locale: 'en' })
    await wrapper.get('.integration-copy').trigger('click')
    expect(writeText).toHaveBeenCalledOnce()
    expect(writeText.mock.calls[0][0]).toContain('apiKey: "YOUR_API_KEY"')
    expect(writeText.mock.calls[0][0]).toContain('baseURL: "https://relay.example.com/v1"')
    expect(writeText.mock.calls[0][0]).not.toContain('<span')
    expect(wrapper.get('[aria-live="polite"]').text()).toBe('Code copied')
    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    expect(wrapper.get('[aria-live="polite"]').text()).toBe('')
    writeText.mockRejectedValueOnce(new Error('clipboard denied'))
    await wrapper.get('.integration-copy').trigger('click')
    expect(wrapper.get('[aria-live="polite"]').text()).toBe(
      'Copy unavailable. Select the code to copy.'
    )
  })

  it('does not report an old clipboard operation as success after its language has changed', async () => {
    let resolve!: () => void
    writeText.mockImplementation(
      () =>
        new Promise<void>((complete) => {
          resolve = complete
        })
    )
    const wrapper = mountDemo()
    await wrapper.get('.integration-copy').trigger('click')
    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    resolve()
    await nextTick()
    expect(wrapper.get('[aria-live="polite"]').text()).toBe('')
  })

  it('cleans up the timer, observer and listeners when unmounted', async () => {
    const remove = vi.spyOn(document, 'removeEventListener')
    const wrapper = mountDemo()
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(1)
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
    expect(disconnect).toHaveBeenCalledOnce()
    expect(media.removeEventListener).toHaveBeenCalledWith('change', expect.any(Function))
    expect(remove).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
  })

  it('keeps a static, manually usable example when observation is unavailable or reduced motion starts enabled', async () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    reducedMotion = true
    const wrapper = mountDemo()
    expect(vi.getTimerCount()).toBe(0)
    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    expect(wrapper.get('pre').text()).toContain('from openai import OpenAI')
    await wrapper.get('.integration-copy').trigger('click')
    expect(wrapper.get('[aria-live="polite"]').text()).toBe('代码已复制')
  })
})

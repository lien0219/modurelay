import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import HomeModelSpectrum from '../HomeModelSpectrum.vue'

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function mountSpectrum(props: Partial<InstanceType<typeof HomeModelSpectrum>['$props']> = {}) {
  return mount(HomeModelSpectrum, {
    props: { locale: 'zh', ...props },
    global: { stubs: { ModelIcon: { template: '<span />' } } }
  })
}

describe('HomeModelSpectrum', () => {
  it('groups text and video families without catalog status copy or shortcut links', () => {
    const wrapper = mountSpectrum()
    expect(wrapper.findAll('[role=tab]').map(tab => tab.attributes('data-category'))).toEqual(['text', 'video'])
    expect(wrapper.findAll('[data-family]')).toHaveLength(20)
    expect(wrapper.get('[data-family=deepseek]').text()).toContain('DeepSeek')
    expect(wrapper.get('[data-family=openai]').text()).toContain('OpenAI')
    expect(wrapper.get('[data-family=deepseek] [data-home-provider-logo]').attributes('data-brand')).toBe('deepseek')
    expect(wrapper.get('[data-family=openai] [data-home-provider-logo]').attributes('data-brand')).toBe('openai')
    expect(wrapper.get('[data-family=mistral] [data-home-provider-logo]').attributes('data-brand')).toBe('mistral')
    expect(wrapper.findAll('[data-family] img')).toHaveLength(20)
    expect(wrapper.findAll('.home-provider-logo-fallback')).toHaveLength(0)
    expect(wrapper.findAll('[data-home-provider-logo] img').every((image) =>
      image.attributes('src').startsWith('/images/home/providers/')
    )).toBe(true)
    expect(wrapper.text()).not.toMatch(/国际模型|国产模型|已上架|按需咨询|可用目录|版本与价格|查看可用模型/)
    expect(wrapper.findAll('a')).toHaveLength(0)
  })

  it('allows category selection with arrow keys and keeps the active tab focusable', async () => {
    const wrapper = mountSpectrum()
    const tabs = wrapper.findAll('[role=tab]')
    await tabs[0].trigger('keydown', { key: 'ArrowRight' })
    expect(tabs[1].attributes('aria-selected')).toBe('true')
    expect(tabs[1].attributes('tabindex')).toBe('0')
    expect(wrapper.get('[role=tabpanel]').attributes('aria-labelledby')).toBe(tabs[1].attributes('id'))
    expect(wrapper.get('[data-family=sora]').exists()).toBe(true)
    expect(wrapper.get('[data-family=sora] [data-home-provider-logo]').attributes('data-brand')).toBe('openai')
    expect(wrapper.get('[data-family=veo] [data-home-provider-logo]').attributes('data-brand')).toBe('gemini')
    expect(wrapper.findAll('[data-family] img')).toHaveLength(8)
    expect(wrapper.findAll('.home-provider-logo-fallback')).toHaveLength(0)
    await tabs[1].trigger('keydown', { key: 'Home' })
    expect(tabs[0].attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-family=deepseek]').exists()).toBe(true)
  })

  it('changes the selected model illustration manually and keeps English copy localized', async () => {
    const wrapper = mountSpectrum({ locale: 'en' })
    await wrapper.get('[data-family=mistral]').trigger('click')
    expect(wrapper.get('[data-family=mistral]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid=model-spectrum-demo]').text()).toContain('Mistral')
    expect(wrapper.get('[data-testid=model-spectrum-demo] img').attributes('src')).toBe(
      wrapper.get('[data-family=mistral] img').attributes('src')
    )
    expect(wrapper.text()).not.toMatch(/[\u4e00-\u9fff]/)
  })

  it('rotates the model illustration without automatically changing the category tab', async () => {
    vi.useFakeTimers()
    let onIntersection: IntersectionObserverCallback | undefined
    vi.stubGlobal('IntersectionObserver', class {
      constructor(callback: IntersectionObserverCallback) { onIntersection = callback }
      observe() {}
      disconnect() {}
    })
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false, addEventListener() {}, removeEventListener() {} } as unknown as MediaQueryList)
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    const wrapper = mountSpectrum()
    onIntersection?.([{ isIntersecting: true }] as IntersectionObserverEntry[], {} as IntersectionObserver)
    await nextTick()
    await vi.advanceTimersByTimeAsync(4800)
    expect(wrapper.get('[data-family=claude]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-category=text]').attributes('aria-selected')).toBe('true')
    await wrapper.trigger('pointerenter', { pointerType: 'mouse' })
    await vi.advanceTimersByTimeAsync(9600)
    expect(wrapper.get('[data-family=claude]').attributes('aria-pressed')).toBe('true')
  })
})

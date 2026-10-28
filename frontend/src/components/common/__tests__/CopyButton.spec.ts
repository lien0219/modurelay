import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import CopyButton from '../CopyButton.vue'

const mockCopyToClipboard = vi.fn()

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard: mockCopyToClipboard
  })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

describe('CopyButton', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.useFakeTimers()
    mockCopyToClipboard.mockReset()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('renders clipboard icon initially without any opacity:0 style', () => {
    const wrapper = mount(CopyButton, {
      props: { text: 'sk-test-12345678' }
    })
    const button = wrapper.find('button')
    expect(button.exists()).toBe(true)

    const span = wrapper.find('span')
    expect(span.exists()).toBe(true)
    expect(span.attributes('style')).toBeUndefined()

    const svg = wrapper.find('svg')
    expect(svg.exists()).toBe(true)
    expect(button.attributes('title')).toBe('keys.copyToClipboard')
  })

  it('switches to check icon and emits copied on click when successful', async () => {
    mockCopyToClipboard.mockResolvedValue(true)

    const wrapper = mount(CopyButton, {
      props: { text: 'sk-test-12345678', successMessage: 'Copied!' }
    })

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(mockCopyToClipboard).toHaveBeenCalledWith('sk-test-12345678', 'Copied!')
    expect(wrapper.emitted('copied')).toEqual([[true]])
    expect(wrapper.find('button').attributes('title')).toBe('common.copied')

    // After resetMs (default 1500ms), resets back
    vi.advanceTimersByTime(1500)
    await wrapper.vm.$nextTick()
    expect(wrapper.find('button').attributes('title')).toBe('keys.copyToClipboard')
  })

  it('does not switch icon if copy fails', async () => {
    mockCopyToClipboard.mockResolvedValue(false)

    const wrapper = mount(CopyButton, {
      props: { text: 'sk-test-12345678' }
    })

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.emitted('copied')).toEqual([[false]])
    expect(wrapper.find('button').attributes('title')).toBe('keys.copyToClipboard')
  })
})

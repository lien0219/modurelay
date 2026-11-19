import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import MemoryGame from './MemoryGame.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('MemoryGame', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks() })

  it('renders a 4 by 4 accessible card board', () => {
    const wrapper = mount(MemoryGame, { props: { bestScore: 0 } })

    expect(wrapper.attributes('data-testid')).toBe('arcade-game-memory')
    expect(wrapper.findAll('[data-testid^="memory-card-"]')).toHaveLength(16)
    expect(wrapper.get('[data-testid="memory-card-0"]').element.tagName).toBe('BUTTON')
    wrapper.unmount()
  })

  it('counts a pair attempt once and hides a mismatch after the reveal delay', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    const wrapper = mount(MemoryGame, { props: { bestScore: 0 } })

    await wrapper.get('[data-testid="memory-card-0"]').trigger('click')
    expect(wrapper.get('[data-testid="arcade-memory-moves"]').text()).toBe('0')
    await wrapper.get('[data-testid="memory-card-2"]').trigger('click')
    expect(wrapper.get('[data-testid="arcade-memory-moves"]').text()).toBe('1')
    expect(wrapper.get('[data-testid="memory-card-0"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="memory-card-2"]').attributes('aria-pressed')).toBe('true')

    await vi.advanceTimersByTimeAsync(900)
    await flushPromises()
    expect(wrapper.get('[data-testid="memory-card-0"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-testid="memory-card-2"]').attributes('aria-pressed')).toBe('false')
    wrapper.unmount()
  })

  it('starts the clock with the first card and restarts the board', async () => {
    const wrapper = mount(MemoryGame, { props: { bestScore: 0 } })

    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:00')

    await wrapper.get('[data-testid="memory-card-0"]').trigger('click')
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:02')

    await wrapper.get('[data-testid="memory-new-game"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="arcade-memory-moves"]').text()).toBe('0')
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:00')
    wrapper.unmount()
  })

  it('pauses while the document is not visible, resumes when visible, and removes its listener', async () => {
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    const addListener = vi.spyOn(document, 'addEventListener')
    const removeListener = vi.spyOn(document, 'removeEventListener')
    const wrapper = mount(MemoryGame, { props: { bestScore: 0 } })
    const changeListener = addListener.mock.calls.find(([type]) => type === 'visibilitychange')?.[1]

    await wrapper.get('[data-testid="memory-card-0"]').trigger('click')
    await vi.advanceTimersByTimeAsync(1000)
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:01')

    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' })
    document.dispatchEvent(new Event('visibilitychange'))
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:01')

    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    document.dispatchEvent(new Event('visibilitychange'))
    await vi.advanceTimersByTimeAsync(1000)
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:02')

    wrapper.unmount()
    expect(removeListener).toHaveBeenCalledWith('visibilitychange', changeListener)
  })
})

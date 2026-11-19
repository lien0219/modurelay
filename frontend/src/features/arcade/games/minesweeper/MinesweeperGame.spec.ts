import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import MinesweeperGame from './MinesweeperGame.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, string | number>) => params
      ? `${key} ${Object.entries(params).map(([name, value]) => `${name}=${value}`).join(' ')}`
      : key
  })
}))

describe('MinesweeperGame', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks() })

  it('renders the easy board and exposes keyboard-operable cell buttons', () => {
    const wrapper = mount(MinesweeperGame, { props: { bestScore: 0 } })

    expect(wrapper.attributes('data-testid')).toBe('arcade-game-minesweeper')
    expect(wrapper.findAll('[data-testid^="minesweeper-cell-"]')).toHaveLength(81)
    expect(wrapper.get('[data-testid="minesweeper-cell-0"]').element.tagName).toBe('BUTTON')
    expect(wrapper.get('[data-testid="minesweeper-cell-0"]').attributes('tabindex')).toBe('0')
    wrapper.unmount()
  })

  it('supports difficulty selection, reveal and flag modes, and right-click flagging', async () => {
    const wrapper = mount(MinesweeperGame, { props: { bestScore: 0 } })

    await wrapper.get('[data-testid="minesweeper-difficulty-hard"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="minesweeper-cell-"]')).toHaveLength(480)

    await wrapper.get('[data-testid="minesweeper-mode-flag"]').trigger('click')
    await wrapper.get('[data-testid="minesweeper-cell-0"]').trigger('click')
    expect(wrapper.get('[data-testid="minesweeper-cell-0"]').attributes('data-flagged')).toBe('true')

    await wrapper.get('[data-testid="minesweeper-mode-reveal"]').trigger('click')
    await wrapper.get('[data-testid="minesweeper-cell-1"]').trigger('contextmenu')
    expect(wrapper.get('[data-testid="minesweeper-cell-1"]').attributes('data-flagged')).toBe('true')
    wrapper.unmount()
  })

  it('labels hidden, flagged, revealed, and mined cells without exposing hidden adjacent counts', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    const wrapper = mount(MinesweeperGame, { props: { bestScore: 0 } })
    const hiddenCell = wrapper.get('[data-testid="minesweeper-cell-0"]')

    expect(hiddenCell.attributes('aria-label')).toContain('arcade.minesweeper.cellHidden')
    expect(hiddenCell.attributes('aria-label')).not.toContain('adjacent=')
    expect(hiddenCell.attributes('title')).not.toContain('adjacent=')
    expect(hiddenCell.attributes('aria-pressed')).toBeUndefined()

    const flaggedCell = wrapper.get('[data-testid="minesweeper-cell-1"]')
    await flaggedCell.trigger('contextmenu')
    expect(flaggedCell.attributes('aria-label')).toContain('arcade.minesweeper.cellFlagged')
    expect(flaggedCell.attributes('aria-label')).not.toContain('adjacent=')
    expect(flaggedCell.attributes('title')).not.toContain('adjacent=')
    expect(flaggedCell.attributes('aria-pressed')).toBe('true')
    await flaggedCell.trigger('contextmenu')

    await hiddenCell.trigger('click')
    const revealedCell = wrapper.get('[data-testid="minesweeper-cell-0"]')
    expect(revealedCell.attributes('aria-label')).toContain('arcade.minesweeper.cellRevealed')
    expect(revealedCell.attributes('aria-label')).toContain('adjacent=3')
    expect(revealedCell.attributes('aria-pressed')).toBeUndefined()

    await wrapper.get('[data-testid="minesweeper-cell-1"]').trigger('click')
    const mineCell = wrapper.get('[data-testid="minesweeper-cell-1"]')
    expect(mineCell.attributes('aria-label')).toContain('arcade.minesweeper.cellMine')
    expect(mineCell.attributes('aria-label')).not.toContain('adjacent=')
    expect(mineCell.attributes('aria-pressed')).toBeUndefined()
    wrapper.unmount()
  })

  it('preserves flags placed before the first safe reveal', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    const wrapper = mount(MinesweeperGame, { props: { bestScore: 0 } })

    await wrapper.get('[data-testid="minesweeper-cell-1"]').trigger('contextmenu')
    await wrapper.get('[data-testid="minesweeper-cell-0"]').trigger('click')

    const flaggedCell = wrapper.get('[data-testid="minesweeper-cell-1"]')
    expect(flaggedCell.attributes('data-flagged')).toBe('true')
    expect(flaggedCell.attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="minesweeper-cell-0"]').attributes('aria-label')).toContain('cellRevealed')
    wrapper.unmount()
  })

  it('starts the timer only after a reveal and resets it with the current game', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    const wrapper = mount(MinesweeperGame, { props: { bestScore: 0 } })

    await vi.advanceTimersByTimeAsync(3000)
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:00')

    await wrapper.get('[data-testid="minesweeper-cell-0"]').trigger('click')
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:02')

    await wrapper.get('[data-testid="minesweeper-new-game"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:00')
    await vi.advanceTimersByTimeAsync(1000)
    expect(wrapper.get('[data-testid="arcade-game-timer"]').text()).toBe('0:00')
    wrapper.unmount()
  })

  it('pauses while the document is not visible, resumes when visible, and removes its listener', async () => {
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    const addListener = vi.spyOn(document, 'addEventListener')
    const removeListener = vi.spyOn(document, 'removeEventListener')
    const wrapper = mount(MinesweeperGame, { props: { bestScore: 0 } })
    const changeListener = addListener.mock.calls.find(([type]) => type === 'visibilitychange')?.[1]

    await wrapper.get('[data-testid="minesweeper-cell-0"]').trigger('click')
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

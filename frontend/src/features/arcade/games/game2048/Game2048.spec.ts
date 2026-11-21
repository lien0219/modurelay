import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import Game2048 from './Game2048.vue'

const engine = vi.hoisted(() => ({
  create2048Game: vi.fn(),
  move2048: vi.fn()
}))

vi.mock('./engine', () => engine)
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const initial = () => ({ board: [2, 0, ...Array(14).fill(0)], score: 0, status: 'playing' as const })

function render(attachTo?: HTMLElement) {
  return mount(Game2048, { attachTo, props: { bestScore: 10 } })
}

function dispatchTouch(board: Element, type: string, touches: TouchPoint[], changedTouches: TouchPoint[] = []) {
  const event = new Event(type, { bubbles: true })
  Object.defineProperties(event, { touches: { value: touches }, changedTouches: { value: changedTouches } })
  board.dispatchEvent(event)
}

type TouchPoint = Pick<Touch, 'identifier' | 'clientX' | 'clientY'>

describe('Game2048 component', () => {
  beforeEach(() => {
    engine.create2048Game.mockReturnValue(initial())
    engine.move2048.mockImplementation((state, direction) => {
      if (direction === 'left' && state.score === 0) {
        return { ...state, board: [0, 2, ...Array(14).fill(0)], score: 4, status: 'playing' }
      }
      return { ...state, status: 'over' }
    })
  })

  afterEach(() => vi.clearAllMocks())

  it('exposes a grouped board and announces numbered tiles without claiming grid navigation', () => {
    const wrapper = render()

    expect(wrapper.get('[data-testid="arcade-game-2048"]').exists()).toBe(true)
    expect(wrapper.get('[role="group"]').attributes('aria-label')).toBe('arcade.game2048.board')
    expect(wrapper.findAll('[role="grid"], [role="gridcell"]')).toHaveLength(0)
    expect(wrapper.findAll('[role="img"]')).toHaveLength(1)
    expect(wrapper.findAll('[aria-hidden="true"][class*="game2048-cell--empty"]')).toHaveLength(15)
    wrapper.unmount()
  })

  it('maps arrow keys and WASD to movement', async () => {
    const wrapper = render()
    const root = wrapper.get('[data-testid="arcade-game-2048"]')

    await root.trigger('keydown', { key: 'ArrowLeft' })
    await root.trigger('keydown', { key: 'w' })

    expect(engine.move2048).toHaveBeenNthCalledWith(1, expect.any(Object), 'left')
    expect(engine.move2048).toHaveBeenNthCalledWith(2, expect.any(Object), 'up')
    wrapper.unmount()
  })

  it('leaves browser and system keyboard shortcuts available', () => {
    const wrapper = render()
    const root = wrapper.get('[data-testid="arcade-game-2048"]').element
    const shortcuts = [
      { key: 'w', ctrlKey: true },
      { key: 'a', metaKey: true },
      { key: 'ArrowLeft', altKey: true },
      { key: 'ArrowDown', shiftKey: true }
    ]

    for (const shortcut of shortcuts) {
      const event = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...shortcut })
      root.dispatchEvent(event)
      expect(event.defaultPrevented).toBe(false)
    }

    expect(engine.move2048).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('only moves the board for a completed single-finger swipe', () => {
    const wrapper = render()
    const board = wrapper.get('[role="group"]').element
    const start = { identifier: 1, clientX: 120, clientY: 40 }
    const left = { identifier: 1, clientX: 40, clientY: 42 }
    const secondFinger = { ...left, identifier: 2 }

    dispatchTouch(board, 'touchstart', [start])
    dispatchTouch(board, 'touchcancel', [], [start])
    dispatchTouch(board, 'touchend', [], [left])
    dispatchTouch(board, 'touchstart', [start])
    dispatchTouch(board, 'touchend', [], [{ ...start, clientX: 118 }])
    dispatchTouch(board, 'touchstart', [start, secondFinger])
    dispatchTouch(board, 'touchend', [], [left, secondFinger])
    dispatchTouch(board, 'touchstart', [start])
    dispatchTouch(board, 'touchend', [], [secondFinger])

    expect(engine.move2048).not.toHaveBeenCalled()

    dispatchTouch(board, 'touchstart', [start])
    dispatchTouch(board, 'touchend', [], [left])

    expect(engine.move2048).toHaveBeenCalledWith(expect.any(Object), 'left')
    wrapper.unmount()
  })

  it('focuses the game on launch and returns focus to it after a restart', async () => {
    const wrapper = render(document.body)
    const root = wrapper.get('[data-testid="arcade-game-2048"]').element
    const restart = wrapper.get<HTMLButtonElement>('button[aria-label="arcade.game2048.newGame"]')

    expect(document.activeElement).toBe(root)
    restart.element.focus()
    await restart.trigger('click')

    expect(document.activeElement).toBe(root)
    expect(engine.create2048Game).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('announces a terminal state and emits updated records', async () => {
    engine.move2048.mockReturnValue({ ...initial(), status: 'over' })
    const wrapper = render()
    await wrapper.get('[data-testid="arcade-game-2048"]').trigger('keydown', { key: 'ArrowLeft' })
    await flushPromises()

    expect(wrapper.get('[role="status"]').text()).toContain('arcade.game2048.gameOver')
    expect(wrapper.emitted('record')).toBeTruthy()
    wrapper.unmount()
  })
})

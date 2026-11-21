import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import SnakeGame from './SnakeGame.vue'

const engine = vi.hoisted(() => ({
  createSnakeGame: vi.fn(),
  changeSnakeDirection: vi.fn(),
  stepSnake: vi.fn()
}))

vi.mock('./engine', () => engine)
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const initial = () => ({
  width: 4,
  height: 3,
  body: [5, 4, 3],
  direction: 'right' as const,
  food: 0,
  score: 0,
  status: 'playing' as const
})

let originalHidden: PropertyDescriptor | undefined
let originalVisibilityState: PropertyDescriptor | undefined

function render(attachTo?: HTMLElement) {
  return mount(SnakeGame, { attachTo, props: { bestScore: 3, bestTimeMs: 12000 } })
}

describe('SnakeGame component', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    originalHidden = Object.getOwnPropertyDescriptor(document, 'hidden')
    originalVisibilityState = Object.getOwnPropertyDescriptor(document, 'visibilityState')
    Object.defineProperty(document, 'hidden', { configurable: true, value: false })
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    engine.createSnakeGame.mockImplementation((_width, _height, _random, direction = 'right') => ({
      ...initial(),
      direction
    }))
    engine.changeSnakeDirection.mockImplementation((state, direction) => ({ ...state, direction }))
    engine.stepSnake.mockImplementation(state => ({ ...state }))
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    if (originalHidden) Object.defineProperty(document, 'hidden', originalHidden)
    else Reflect.deleteProperty(document, 'hidden')
    if (originalVisibilityState) Object.defineProperty(document, 'visibilityState', originalVisibilityState)
    else Reflect.deleteProperty(document, 'visibilityState')
    vi.clearAllMocks()
  })

  it('summarizes the board without exposing every decorative cell as a grid item', () => {
    const wrapper = render()

    expect(wrapper.get('[data-testid="arcade-game-snake"]').exists()).toBe(true)
    expect(wrapper.get('[role="img"]').attributes('aria-label')).toBe('arcade.snake.boardSummary')
    expect(wrapper.findAll('[role="grid"], [role="gridcell"]')).toHaveLength(0)
    expect(wrapper.findAll('.snake-cell[aria-hidden="true"]')).toHaveLength(12)
    expect(wrapper.get('button[aria-label="arcade.snake.controls.up"]').exists()).toBe(true)
    expect(wrapper.get('button[aria-label="arcade.snake.start"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="arcade-game-snake"]').attributes('tabindex')).toBe('0')
    wrapper.unmount()
  })

  it('waits for a start action instead of moving into a wall on load', async () => {
    const wrapper = render()

    expect(vi.getTimerCount()).toBe(0)
    await vi.advanceTimersByTimeAsync(2000)
    expect(engine.stepSnake).not.toHaveBeenCalled()

    await wrapper.get('button[aria-label="arcade.snake.start"]').trigger('click')
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(150)
    expect(engine.stepSnake).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it.each(['click', 'direction'] as const)('keeps arrow keys available after starting from the start button by %s', async activation => {
    const wrapper = render(document.body)
    try {
      const root = wrapper.get('[data-testid="arcade-game-snake"]').element
      const start = wrapper.get('button[aria-label="arcade.snake.start"]')
      start.element.focus()
      if (activation === 'click') await start.trigger('click')
      else await start.trigger('keydown', { key: 'ArrowLeft' })

      expect(document.activeElement).toBe(root)
      document.activeElement?.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }))
      await vi.advanceTimersByTimeAsync(150)
      expect(engine.stepSnake).toHaveBeenCalledWith(expect.objectContaining({ direction: 'up' }))
    } finally {
      wrapper.unmount()
    }
  })

  it('accepts keyboard and touch direction input', async () => {
    const wrapper = render()
    await wrapper.get('[data-testid="arcade-game-snake"]').trigger('keydown', { key: 'w' })
    await wrapper.get('button[aria-label="arcade.snake.controls.left"]').trigger('click')
    await vi.advanceTimersByTimeAsync(150)

    expect(engine.createSnakeGame).toHaveBeenNthCalledWith(2, 4, 3, expect.any(Function), 'up')
    expect(engine.changeSnakeDirection).toHaveBeenCalledWith(expect.any(Object), 'left')
    expect(vi.getTimerCount()).toBe(1)
    wrapper.unmount()
  })

  it.each([
    ['Ctrl', { ctrlKey: true }],
    ['Meta', { metaKey: true }],
    ['Alt', { altKey: true }],
    ['Shift', { shiftKey: true }],
    ['IME composition', { isComposing: true }]
  ] as const)('does not consume direction keys during %s', (_label, modifiers) => {
    const wrapper = render()
    const event = new KeyboardEvent('keydown', { key: 'w', bubbles: true, cancelable: true, ...modifiers })

    wrapper.get('[data-testid="arcade-game-snake"]').element.dispatchEvent(event)
    const prevented = event.defaultPrevented
    const createCalls = engine.createSnakeGame.mock.calls.length
    const directionCalls = engine.changeSnakeDirection.mock.calls.length
    wrapper.unmount()

    expect(prevented).toBe(false)
    expect(createCalls).toBe(1)
    expect(directionCalls).toBe(0)
  })

  it('accepts only one turn between movement ticks', async () => {
    const wrapper = render()
    await wrapper.get('button[aria-label="arcade.snake.start"]').trigger('click')
    const game = wrapper.get('[data-testid="arcade-game-snake"]')

    await game.trigger('keydown', { key: 'ArrowUp' })
    await game.trigger('keydown', { key: 'ArrowLeft' })

    expect(engine.changeSnakeDirection).toHaveBeenCalledTimes(1)
    expect(engine.changeSnakeDirection).toHaveBeenCalledWith(expect.any(Object), 'up')
    await vi.advanceTimersByTimeAsync(150)

    expect(engine.changeSnakeDirection).toHaveBeenCalledTimes(1)
    expect(engine.stepSnake).toHaveBeenCalledWith(expect.objectContaining({ direction: 'up' }))
    wrapper.unmount()
  })

  it('keeps the one-turn limit while pausing and resuming a round', async () => {
    const wrapper = render()
    try {
      await wrapper.get('button[aria-label="arcade.snake.start"]').trigger('click')
      await wrapper.get('button[aria-label="arcade.snake.pause"]').trigger('click')
      const game = wrapper.get('[data-testid="arcade-game-snake"]')
      await game.trigger('keydown', { key: 'ArrowUp' })
      await game.trigger('keydown', { key: 'ArrowLeft' })
      await wrapper.get('button[aria-label="arcade.snake.resume"]').trigger('click')
      await vi.advanceTimersByTimeAsync(150)

      expect(engine.stepSnake).toHaveBeenCalledWith(expect.objectContaining({ direction: 'up' }))
    } finally {
      wrapper.unmount()
    }
  })

  it('starts in the first requested direction even when it reverses the default heading', async () => {
    const wrapper = render()

    await wrapper.get('[data-testid="arcade-game-snake"]').trigger('keydown', { key: 'ArrowLeft' })

    expect(engine.createSnakeGame).toHaveBeenNthCalledWith(2, 4, 3, expect.any(Function), 'left')
    expect(vi.getTimerCount()).toBe(1)
    wrapper.unmount()
  })

  it('runs one timer and pauses and resumes it explicitly', async () => {
    const wrapper = render()
    await wrapper.get('button[aria-label="arcade.snake.start"]').trigger('click')
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(300)
    expect(engine.stepSnake).toHaveBeenCalledTimes(2)

    await wrapper.get('button[aria-label="arcade.snake.pause"]').trigger('click')
    expect(vi.getTimerCount()).toBe(0)
    await vi.advanceTimersByTimeAsync(300)
    expect(engine.stepSnake).toHaveBeenCalledTimes(2)

    await wrapper.get('button[aria-label="arcade.snake.resume"]').trigger('click')
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(150)
    expect(engine.stepSnake).toHaveBeenCalledTimes(3)
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('pauses while hidden, resumes only when visible, and removes its listener on unmount', async () => {
    const wrapper = render()
    await wrapper.get('button[aria-label="arcade.snake.start"]').trigger('click')
    Object.defineProperty(document, 'hidden', { configurable: true, value: true })
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' })
    document.dispatchEvent(new Event('visibilitychange'))
    await vi.advanceTimersByTimeAsync(500)

    expect(engine.stepSnake).not.toHaveBeenCalled()
    expect(wrapper.get('button[aria-label="arcade.snake.resume"]').exists()).toBe(true)
    expect(vi.getTimerCount()).toBe(0)

    Object.defineProperty(document, 'hidden', { configurable: true, value: false })
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    document.dispatchEvent(new Event('visibilitychange'))
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(150)
    expect(engine.stepSnake).toHaveBeenCalledTimes(1)

    const removeListener = vi.spyOn(document, 'removeEventListener')
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
    expect(removeListener).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
  })

  it('resets and starts a new round from the restart control', async () => {
    const wrapper = render()
    await wrapper.get('button[aria-label="arcade.snake.start"]').trigger('click')
    await wrapper.get('button[aria-label="arcade.snake.newGame"]').trigger('click')

    expect(engine.createSnakeGame).toHaveBeenCalledTimes(2)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.get('button[aria-label="arcade.snake.start"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('does not start an unplayed round when the tab becomes visible', async () => {
    const wrapper = render()
    Object.defineProperty(document, 'hidden', { configurable: true, value: true })
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' })
    document.dispatchEvent(new Event('visibilitychange'))

    Object.defineProperty(document, 'hidden', { configurable: true, value: false })
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    document.dispatchEvent(new Event('visibilitychange'))

    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.get('button[aria-label="arcade.snake.start"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('keeps a manually paused game paused when the tab becomes visible again', async () => {
    const wrapper = render()
    await wrapper.get('button[aria-label="arcade.snake.start"]').trigger('click')
    await wrapper.get('button[aria-label="arcade.snake.pause"]').trigger('click')

    Object.defineProperty(document, 'hidden', { configurable: true, value: true })
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' })
    document.dispatchEvent(new Event('visibilitychange'))
    Object.defineProperty(document, 'hidden', { configurable: true, value: false })
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    document.dispatchEvent(new Event('visibilitychange'))

    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.get('button[aria-label="arcade.snake.resume"]').exists()).toBe(true)
    wrapper.unmount()
  })
})

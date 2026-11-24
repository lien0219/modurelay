import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import i18n, { loadLocaleMessages } from '@/i18n'
import GoldMinerGame from './GoldMinerGame.vue'

const originalVisibilityState = Object.getOwnPropertyDescriptor(document, 'visibilityState')
const originalMatchMedia = Object.getOwnPropertyDescriptor(window, 'matchMedia')

function createMatchMedia(matches = false) {
  return vi.fn().mockReturnValue({
    matches,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn()
  })
}

function render(attachTo?: HTMLElement) {
  return mount(GoldMinerGame, {
    attachTo,
    props: { bestScore: 0 },
    global: { plugins: [i18n], stubs: { Icon: true } }
  })
}

describe('GoldMinerGame component', () => {
  beforeEach(async () => {
    await loadLocaleMessages('en')
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
    Object.defineProperty(window, 'matchMedia', { configurable: true, value: createMatchMedia() })
    vi.spyOn(window, 'requestAnimationFrame').mockReturnValue(1)
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {})
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    if (originalMatchMedia) Object.defineProperty(window, 'matchMedia', originalMatchMedia)
    else Reflect.deleteProperty(window, 'matchMedia')
    if (originalVisibilityState) Object.defineProperty(document, 'visibilityState', originalVisibilityState)
    else Reflect.deleteProperty(document, 'visibilityState')
  })

  it('shows the level goal, remaining throws, and one launch control before the first shot', () => {
    const wrapper = render()

    try {
      expect(wrapper.get('[data-testid="gold-miner-level"]').text()).toContain('Level1')
      expect(wrapper.get('[data-testid="gold-miner-turns"]').text()).toContain('5')
      expect(wrapper.get('[data-testid="gold-miner-angle"]').text()).toContain('-63')
      expect(wrapper.get('[data-testid="gold-miner-launch"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="gold-miner-aim-left"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="gold-miner-aim-right"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })

  it('shows readable Chinese copy for the gold miner controls', async () => {
    await loadLocaleMessages('zh')
    i18n.global.locale.value = 'zh'
    const wrapper = render()

    try {
      expect(wrapper.text()).toContain('得分')
      expect(wrapper.text()).toContain('关卡')
      expect(wrapper.text()).not.toMatch(/\?{2,}/)
    } finally {
      wrapper.unmount()
      i18n.global.locale.value = 'en'
    }
  })

  it('launches from the keyboard and ignores another launch until the claw returns', async () => {
    const wrapper = render()
    const root = wrapper.get('[data-testid="arcade-game-goldMiner"]')

    try {
      await root.trigger('keydown', { key: ' ' })
      expect(wrapper.get('[data-testid="gold-miner-turns"]').text()).toContain('4')
      await root.trigger('keydown', { key: 'ArrowDown' })
      expect(wrapper.get('[data-testid="gold-miner-turns"]').text()).toContain('4')
    } finally {
      wrapper.unmount()
    }
  })

  it('automatically swings before the shot and launches from the displayed angle', async () => {
    const callbacks: FrameRequestCallback[] = []
    vi.mocked(window.requestAnimationFrame).mockImplementation(callback => {
      callbacks.push(callback)
      return callbacks.length
    })
    const wrapper = render()

    try {
      let timestamp = performance.now()
      for (let frame = 0; frame < 5; frame += 1) {
        timestamp += 100
        const callback = callbacks.shift()
        if (!callback) throw new Error('Expected the idle swing animation to schedule another frame.')
        callback(timestamp)
      }
      await nextTick()
      const angleBeforeLaunch = wrapper.get('[data-testid="gold-miner-angle"]').text()
      expect(angleBeforeLaunch).not.toContain('0°')

      await wrapper.get('[data-testid="gold-miner-launch"]').trigger('click')
      expect(wrapper.get('[data-testid="gold-miner-angle"]').text()).toBe(angleBeforeLaunch)
      expect(wrapper.find('[data-testid="gold-miner-aim-left"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="gold-miner-aim-right"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })

  it('spends exactly one turn when the player launches and locks controls in flight', async () => {
    const wrapper = render()

    try {
      await wrapper.get('[data-testid="gold-miner-launch"]').trigger('click')
      expect(wrapper.get('[data-testid="gold-miner-turns"]').text()).toContain('4')
      expect(wrapper.get('[data-testid="gold-miner-launch"]').element.disabled).toBe(true)
    } finally {
      wrapper.unmount()
    }
  })

  it('saves the cumulative record as soon as a mineral is returned', async () => {
    const callbacks: FrameRequestCallback[] = []
    vi.mocked(window.requestAnimationFrame).mockImplementation(callback => {
      callbacks.push(callback)
      return callbacks.length
    })
    const wrapper = render()

    try {
      let timestamp = performance.now()
      for (let frame = 0; frame < 5; frame += 1) {
        timestamp += 100
        const callback = callbacks.shift()
        if (!callback) throw new Error('Expected the idle swing animation to schedule another frame.')
        callback(timestamp)
      }
      await nextTick()
      await wrapper.get('[data-testid="gold-miner-launch"]').trigger('click')
      for (let frame = 0; frame < 22; frame += 1) {
        timestamp += 100
        const callback = callbacks.shift()
        if (!callback) throw new Error('Expected the active claw animation to schedule another frame.')
        callback(timestamp)
      }

      expect(wrapper.emitted('record')?.at(-1)?.[0]).toEqual({ score: 220 })
    } finally {
      wrapper.unmount()
    }
  })

  it('returns focus to the game root when a keyboard launch starts the shot', async () => {
    const wrapper = render(document.body)

    try {
      const root = wrapper.get('[data-testid="arcade-game-goldMiner"]').element
      await wrapper.get('[data-testid="gold-miner-launch"]').trigger('click')
      expect(document.activeElement).toBe(root)
    } finally {
      wrapper.unmount()
    }
  })
})

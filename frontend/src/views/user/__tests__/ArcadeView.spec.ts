import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import i18n, { loadLocaleMessages } from '@/i18n'
import ArcadeView from '../ArcadeView.vue'
import arcadeViewSource from '../ArcadeView.vue?raw'

beforeEach(async () => {
  localStorage.clear()
  i18n.global.locale.value = 'en'
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  await loadLocaleMessages('en')
})

afterEach(() => vi.restoreAllMocks())

function mountArcade(attachTo?: HTMLElement) {
  return mount(ArcadeView, {
    attachTo,
    global: {
      plugins: [createPinia(), i18n],
      stubs: {
        AppLayout: { template: '<div data-testid="app-layout-shell"><slot /></div>' },
        Icon: true
      }
    }
  })
}

describe('arcade collection', () => {
  it('defines success colors for both independent arcade themes', () => {
    const style = arcadeViewSource.match(/<style[^>]*>([\s\S]*?)<\/style>/)?.[1]
    expect(style).toBeDefined()

    const darkTheme = style?.match(/\.arcade-page\s*\{([^}]*)\}/)?.[1]
    const lightTheme = style?.match(/\.arcade-page\[data-theme=['"]light['"]\]\s*\{([^}]*)\}/)?.[1]
    expect(darkTheme).toBeDefined()
    expect(lightTheme).toBeDefined()

    for (const token of ['success', 'success-soft', 'success-border']) {
      const declaration = new RegExp(`--arcade-${token}:\\s*([^;]+);`)
      const darkValue = darkTheme?.match(declaration)?.[1]?.trim()
      const lightValue = lightTheme?.match(declaration)?.[1]?.trim()

      expect(darkValue, `dark theme should define --arcade-${token}`).toBeDefined()
      expect(lightValue, `light theme should define --arcade-${token}`).toBeDefined()
      expect(darkValue).not.toBe(lightValue)
    }
  })

  it('renders as a standalone page without the console shell', () => {
    const wrapper = mountArcade()

    expect(wrapper.get('[data-testid="arcade-root"]').element.tagName).toBe('MAIN')
    expect(wrapper.find('[data-testid="app-layout-shell"]').exists()).toBe(false)
    expect(wrapper.find('.arcade-subtitle').exists()).toBe(false)
    expect(wrapper.find('.arcade-notices').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows five local games and loads the selected game on demand', async () => {
    const wrapper = mountArcade()

    expect(wrapper.findAll('[data-testid^="arcade-game-card-"]')).toHaveLength(5)
    expect(wrapper.find('iframe').exists()).toBe(false)
    expect(wrapper.find('[data-testid="arcade-game-2048"]').exists()).toBe(false)

    await wrapper.get('[data-testid="arcade-play-2048"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.get('[data-testid="arcade-game-2048"]').exists()).toBe(true))

    expect(wrapper.get('[data-testid="arcade-active-game"]').exists()).toBe(true)
    await wrapper.get('[data-testid="arcade-back"]').trigger('click')
    await vi.waitFor(() => expect(wrapper.get('[data-testid="arcade-catalog"]').exists()).toBe(true))
    expect(wrapper.get('[data-testid="arcade-catalog"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('adds Gold Miner to the catalog and loads it inside the same arcade page', async () => {
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
    const wrapper = mountArcade()

    expect(wrapper.findAll('[data-testid^="arcade-game-card-"]')).toHaveLength(5)
    expect(wrapper.get('[data-testid="arcade-game-card-goldMiner"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="arcade-game-goldMiner"]').exists()).toBe(false)

    await wrapper.get('[data-testid="arcade-play-goldMiner"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.get('[data-testid="arcade-game-goldMiner"]').exists()).toBe(true))

    expect(wrapper.get('[data-testid="arcade-active-game"]').exists()).toBe(true)
    expect(wrapper.find('iframe').exists()).toBe(false)
    expect(wrapper.find('.gold-miner-overlay').exists()).toBe(false)
    expect(wrapper.get('[data-testid="gold-miner-turns"]').text()).toContain('5')
    await wrapper.get('[data-testid="gold-miner-launch"]').trigger('click')
    expect(wrapper.get('[data-testid="gold-miner-turns"]').text()).toContain('4')
    expect(wrapper.get('[data-testid="gold-miner-launch"]').attributes('disabled')).toBeDefined()
    await wrapper.get('.arcade-game--gold-miner .arcade-game-toolbar button').trigger('click')
    expect(wrapper.get('[data-testid="gold-miner-turns"]').text()).toContain('5')
    await wrapper.get('[data-testid="arcade-game-goldMiner"]').trigger('keydown', { key: 'ArrowDown' })
    expect(wrapper.get('[data-testid="gold-miner-turns"]').text()).toContain('4')
    expect(wrapper.get('[data-testid="gold-miner-launch"]').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('restores the catalog scroll position and launch button focus when returning from a game', async () => {
    vi.spyOn(window, 'scrollY', 'get').mockReturnValue(420)
    const wrapper = mountArcade(document.body)

    try {
      const initialLaunchButton = wrapper.get('[data-testid="arcade-play-snake"]')
      await initialLaunchButton.trigger('click')
      await vi.waitFor(() => expect(wrapper.find('[data-testid="arcade-game-snake"]').exists()).toBe(true))
      expect(window.scrollTo).toHaveBeenLastCalledWith(0, 0)

      const backButton = wrapper.get('[data-testid="arcade-back"]')
      backButton.element.focus()
      await backButton.trigger('click')
      await vi.waitFor(() => expect(wrapper.find('[data-testid="arcade-catalog"]').exists()).toBe(true))
      await vi.waitFor(() => {
        const launchButton = wrapper.get('[data-testid="arcade-play-snake"]')
        expect(document.activeElement).toBe(launchButton.element)
      })
      expect(window.scrollTo).toHaveBeenLastCalledWith(0, 420)
    } finally {
      wrapper.unmount()
    }
  })

  it.each(['2048', 'snake'] as const)('moves keyboard focus into the selected %s game', async gameId => {
    const wrapper = mountArcade(document.body)
    const launchButton = wrapper.get(`[data-testid="arcade-play-${gameId}"]`)
    launchButton.element.focus()

    await launchButton.trigger('click')
    await vi.waitFor(() => expect(wrapper.find(`[data-testid="arcade-game-${gameId}"]`).exists()).toBe(true))
    const gameRoot = wrapper.get(`[data-testid="arcade-game-${gameId}"]`)
    const activeElement = document.activeElement

    wrapper.unmount()
    expect(activeElement).toBe(gameRoot.element)
  })

  it('receives Snake movement keys immediately after loading and reopening the game', async () => {
    const wrapper = mountArcade(document.body)

    try {
      for (const key of ['ArrowUp', 'a']) {
        await wrapper.get('[data-testid="arcade-play-snake"]').trigger('click')
        await vi.waitFor(() => {
          const game = wrapper.find('[data-testid="arcade-game-snake"]')
          expect(game.exists()).toBe(true)
          expect(document.activeElement).toBe(game.element)
        })
        const cells = wrapper.findAll('.snake-cell')
        const headIndex = () => cells.findIndex(cell => cell.classes('snake-cell--head'))
        const initialHead = headIndex()
        const keydown = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })
        document.activeElement?.dispatchEvent(keydown)
        expect(keydown.defaultPrevented).toBe(true)
        await vi.waitFor(() => expect(headIndex()).toBeLessThan(initialHead))
        expect((initialHead - headIndex()) % 18 === 0).toBe(key === 'ArrowUp')
        await wrapper.get('[data-testid="arcade-back"]').trigger('click')
        await vi.waitFor(() => expect(wrapper.find('[data-testid="arcade-catalog"]').exists()).toBe(true))
      }
    } finally {
      wrapper.unmount()
    }
  })

  it('switches locale in place while keeping the active game mounted', async () => {
    const previousLocale = i18n.global.locale.value
    await loadLocaleMessages('zh')
    i18n.global.locale.value = 'zh'
    const wrapper = mountArcade()

    try {
      expect(wrapper.get('h1').text()).toBe('\u6e38\u620f\u4e2d\u5fc3')
      await wrapper.get('[data-testid="arcade-play-snake"]').trigger('click')
      await vi.waitFor(() => expect(wrapper.get('[data-testid="arcade-game-snake"]').exists()).toBe(true))
      expect(wrapper.get('#arcade-current-game').text()).toBe('\u8d2a\u5403\u86c7')
      expect(wrapper.get('[data-testid="arcade-language-toggle"]').text()).toBe('EN')
      expect(wrapper.get('[data-testid="arcade-language-toggle"]').attributes('aria-label')).toBe('\u5207\u6362\u5230\u82f1\u6587')
      const snakeActions = wrapper.get('[data-testid="arcade-game-snake"] .snake-actions')
      await snakeActions.find('button').trigger('click')
      await snakeActions.find('button').trigger('click')

      expect(wrapper.get('[data-testid="arcade-game-snake"] .snake-status').text()).toBe('\u6e38\u620f\u5df2\u6682\u505c')
      await wrapper.get('[data-testid="arcade-language-toggle"]').trigger('click')
      await flushPromises()

      expect(wrapper.get('h1').text()).toBe('Arcade')
      expect(wrapper.get('#arcade-current-game').text()).toBe('Snake')
      expect(wrapper.get('[data-testid="arcade-game-snake"] .snake-status').text()).toBe('Game paused')
      expect(wrapper.get('[data-testid="arcade-language-toggle"]').text()).toBe('\u4e2d\u6587')
      expect(wrapper.get('[data-testid="arcade-language-toggle"]').attributes('aria-label')).toBe('Switch to Chinese')
      await vi.waitFor(() => expect((wrapper.get('[data-testid="arcade-language-toggle"]').element as HTMLButtonElement).disabled).toBe(false))
      expect(localStorage.getItem('sub2api_locale')).toBe('en')
      expect(document.documentElement.lang).toBe('en')

      await wrapper.get('[data-testid="arcade-language-toggle"]').trigger('click')
      await flushPromises()
      await vi.waitFor(() => expect((wrapper.get('[data-testid="arcade-language-toggle"]').element as HTMLButtonElement).disabled).toBe(false))

      expect(wrapper.get('#arcade-current-game').text()).toBe('\u8d2a\u5403\u86c7')
      expect(wrapper.get('[data-testid="arcade-game-snake"] .snake-status').text()).toBe('\u6e38\u620f\u5df2\u6682\u505c')
      expect(wrapper.get('[data-testid="arcade-language-toggle"]').text()).toBe('EN')
      expect(localStorage.getItem('sub2api_locale')).toBe('zh')
      expect(document.documentElement.lang).toBe('zh')
    } finally {
      wrapper.unmount()
      i18n.global.locale.value = previousLocale
      document.documentElement.setAttribute('lang', previousLocale)
    }
  })

  it('keeps its independent appearance preference in local storage', async () => {
    const wrapper = mountArcade()
    expect(wrapper.get('[data-testid="arcade-root"]').attributes('data-theme')).toBe('dark')

    await wrapper.get('[data-testid="arcade-theme-toggle"]').trigger('click')

    expect(wrapper.get('[data-testid="arcade-root"]').attributes('data-theme')).toBe('light')
    expect(localStorage.getItem('modurelay.arcade.theme.v1')).toBe('light')
    wrapper.unmount()
  })
})

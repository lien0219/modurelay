import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import i18n, { loadLocaleMessages } from '@/i18n'
import ArcadeView from '../ArcadeView.vue'

beforeEach(async () => {
  localStorage.clear()
  await loadLocaleMessages('en')
})

function mountArcade() {
  return mount(ArcadeView, {
    global: {
      plugins: [i18n],
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Icon: true
      }
    }
  })
}

describe('arcade collection', () => {
  it('shows four local games and loads the selected game on demand', async () => {
    const wrapper = mountArcade()

    expect(wrapper.findAll('[data-testid^="arcade-game-card-"]')).toHaveLength(4)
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

  it('keeps its independent appearance preference in local storage', async () => {
    const wrapper = mountArcade()
    expect(wrapper.get('[data-testid="arcade-root"]').attributes('data-theme')).toBe('dark')

    await wrapper.get('[data-testid="arcade-theme-toggle"]').trigger('click')

    expect(wrapper.get('[data-testid="arcade-root"]').attributes('data-theme')).toBe('light')
    expect(localStorage.getItem('modurelay.arcade.theme.v1')).toBe('light')
    wrapper.unmount()
  })
})

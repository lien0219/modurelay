import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick } from 'vue'
import i18n, { loadLocaleMessages } from '@/i18n'
import { useAppStore } from '@/stores/app'
import NavigationPlacementControl from '../NavigationPlacementControl.vue'

const wrappers: ReturnType<typeof mount>[] = []

async function mountControl() {
  await loadLocaleMessages('en')
  const pinia = createPinia()
  setActivePinia(pinia)
  const wrapper = mount(NavigationPlacementControl, {
    attachTo: document.body,
    global: { plugins: [pinia, i18n] }
  })
  wrappers.push(wrapper)
  return { wrapper, app: useAppStore() }
}

beforeEach(() => localStorage.clear())

afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.innerHTML = ''
  localStorage.clear()
  vi.restoreAllMocks()
})

describe('navigation placement control', () => {
  it('opens at the selected option and changes placement with keyboard activation', async () => {
    const { wrapper, app } = await mountControl()
    app.setNavigationPlacement('right')
    const trigger = wrapper.get<HTMLButtonElement>('.console-navigation-trigger')
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await nextTick()
    const items = wrapper.findAll<HTMLButtonElement>('[role="menuitemradio"]')
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(items.map(item => item.attributes('aria-checked'))).toEqual(['false', 'true', 'false'])
    expect(document.activeElement).toBe(items[1].element)
    await items[1].trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement).toBe(items[2].element)
    // Native buttons expose Enter/Space activation as a click.
    await items[2].trigger('click')
    expect(app.navigationPlacement).toBe('bottom')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)
  })

  it('cycles arrows and supports Home, End and Escape without changing the preference', async () => {
    const { wrapper, app } = await mountControl()
    const trigger = wrapper.get<HTMLButtonElement>('.console-navigation-trigger')
    await trigger.trigger('click')
    await nextTick()
    const items = wrapper.findAll<HTMLButtonElement>('[role="menuitemradio"]')
    await items[0].trigger('keydown', { key: 'ArrowUp' })
    expect(document.activeElement).toBe(items[2].element)
    await items[2].trigger('keydown', { key: 'Home' })
    expect(document.activeElement).toBe(items[0].element)
    await items[0].trigger('keydown', { key: 'End' })
    expect(document.activeElement).toBe(items[2].element)
    await items[2].trigger('keydown', { key: 'Escape' })
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)
    expect(app.navigationPlacement).toBe('left')
  })

  it('closes on native Tab, outside pointer activation and focus leaving the control', async () => {
    const { wrapper } = await mountControl()
    const trigger = wrapper.get<HTMLButtonElement>('.console-navigation-trigger')
    await trigger.trigger('click')
    await nextTick()
    await wrapper.get('[role="menuitemradio"]').trigger('keydown', { key: 'Tab' })
    expect(trigger.attributes('aria-expanded')).toBe('false')

    await trigger.trigger('click')
    await nextTick()
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await nextTick()
    expect(trigger.attributes('aria-expanded')).toBe('false')

    await trigger.trigger('click')
    await nextTick()
    const outside = document.createElement('button')
    document.body.append(outside)
    outside.focus()
    await nextTick()
    expect(trigger.attributes('aria-expanded')).toBe('false')
  })

  it('gives independent controls unique menu ids and removes outside listeners on unmount', async () => {
    const removeListener = vi.spyOn(document, 'removeEventListener')
    await loadLocaleMessages('en')
    const pinia = createPinia()
    setActivePinia(pinia)
    const Host = defineComponent({
      components: { NavigationPlacementControl },
      template: '<NavigationPlacementControl /><NavigationPlacementControl />'
    })
    const first = mount(Host, { attachTo: document.body, global: { plugins: [pinia, i18n] } })
    wrappers.push(first)
    const triggers = first.findAll('.console-navigation-trigger')
    const firstTrigger = triggers[0]
    expect(firstTrigger.attributes('aria-controls')).not.toBe(triggers[1].attributes('aria-controls'))
    await firstTrigger.trigger('click')
    first.unmount()
    wrappers.splice(wrappers.indexOf(first), 1)
    expect(removeListener).toHaveBeenCalledWith('pointerdown', expect.any(Function))
  })
})

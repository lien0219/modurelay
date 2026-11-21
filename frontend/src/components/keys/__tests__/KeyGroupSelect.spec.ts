import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import KeyGroupSelect from '../KeyGroupSelect.vue'
import { buildKeyGroupOptions } from '@/utils/key-group-options'
import type { Group } from '@/types'
import * as groupOptions from '@/utils/key-group-options'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: null }) }))

const groups = [
  { id: 7, name: 'Enterprise blocked', platform: 'openai', rate_multiplier: 0.12, user_whitelist_enabled: true, user_whitelist_allowed: false },
  { id: 4, name: 'Regular slow', description: 'Shared description', platform: 'openai', rate_multiplier: 2, user_whitelist_enabled: false },
  { id: 8, name: 'Enterprise allowed', platform: 'openai', rate_multiplier: 0.06, user_whitelist_enabled: true, user_whitelist_allowed: true },
  { id: 3, name: 'Regular fast', description: 'Shared description', platform: 'openai', rate_multiplier: 0.07, user_whitelist_enabled: false }
] as Group[]
const options = () => buildKeyGroupOptions(groups, {}, (key) => key)
let wrapper: ReturnType<typeof mount>
afterEach(() => { wrapper?.unmount(); document.body.innerHTML = ''; vi.restoreAllMocks(); vi.unstubAllGlobals() })
const popup = () => document.querySelector<HTMLElement>('.key-group-popup')!
const ids = () => [...popup().querySelectorAll<HTMLElement>('[role="option"]')].map((option) => Number(option.dataset.groupId))

async function open(modelValue: number | null = null) {
  wrapper = mount(KeyGroupSelect, { attachTo: document.body, props: { modelValue, options: options() } })
  await wrapper.get('button').trigger('click')
  await flushPromises()
}

async function search(value: string) {
  const input = popup().querySelector<HTMLInputElement>('input')!
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}

async function press(key: string) {
  document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  await flushPromises()
}

describe('KeyGroupSelect', () => {
  it('searches names and descriptions while preserving sections and sorted order', async () => {
    await open()
    expect(ids()).toEqual([3, 4, 8, 7])
    await search('  enterprise  ')
    expect(ids()).toEqual([8, 7])
    expect(popup().querySelector('[data-group-category="regular"]')).toBeNull()
    expect(popup().querySelector('[data-group-category="enterprise"]')).not.toBeNull()
    await search('SHARED')
    expect(ids()).toEqual([3, 4])
    await search('missing')
    expect(ids()).toEqual([])
    expect(popup().textContent).toContain('keys.noGroupFound')
  })

  it('collapses categories with keyboard and temporarily expands matching search results', async () => {
    await open(8)
    const header = popup().querySelector<HTMLButtonElement>('[data-group-category="enterprise"] .key-group-heading')!
    header.focus()
    await press('Enter')
    expect(header.getAttribute('aria-expanded')).toBe('false')
    expect(ids()).toEqual([3, 4])
    await search('enterprise')
    expect(ids()).toEqual([8, 7])
    await search('')
    expect(ids()).toEqual([3, 4])
    header.click()
    await nextTick()
    expect(ids()).toEqual([3, 4, 8, 7])
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect(wrapper.props('modelValue')).toBe(8)
  })

  it('keeps denied names and rates visible, rejects clicks and skips denied keyboard choices', async () => {
    await open()
    const denied = popup().querySelector<HTMLButtonElement>('[data-group-id="7"]')!
    expect(denied.textContent).toContain('Enterprise blocked')
    expect(denied.textContent).toContain('0.12x')
    expect(denied.textContent).toContain('common.groupUnauthorized')
    expect(denied.getAttribute('title')).toContain('common.groupUnauthorizedHint')
    expect(denied.getAttribute('aria-disabled')).toBe('true')
    denied.click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect(popup().querySelector('[role="status"]')?.textContent).toContain('common.groupUnauthorizedHint')
    denied.focus()
    await press('Enter')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    popup().querySelector<HTMLInputElement>('input')!.focus()
    await press('End')
    await press('Enter')
    expect(wrapper.emitted('update:modelValue')).toEqual([[8]])
  })

  it('does not close when focusout is moving from the search field into an option', async () => {
    await open()
    const input = popup().querySelector<HTMLInputElement>('input')!
    const denied = popup().querySelector<HTMLButtonElement>('[data-group-id="7"]')!
    document.body.focus()
    input.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: denied }))
    await flushPromises()
    expect(popup()).not.toBeNull()
  })

  it('never rebinds a selected group when options reorder, rates change or access is revoked', async () => {
    await open(8)
    const replacement = options().reverse().map((option) => option.value === 8
      ? { ...option, rate: 20, userWhitelistAllowed: false, disabled: true, disabledReason: 'common.groupUnauthorizedHint' }
      : option)
    await wrapper.setProps({ options: replacement })
    await search('Regular')
    await press('Escape')
    expect(wrapper.props('modelValue')).toBe(8)
    expect(wrapper.get('button').text()).toContain('Enterprise allowed')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    await wrapper.setProps({ options: options().filter((option) => option.value !== 8) })
    expect(wrapper.props('modelValue')).toBe(8)
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('explains all-denied results without emitting a value and restores focus on Escape', async () => {
    await open(7)
    await search('blocked')
    await press('ArrowDown')
    await press('Enter')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    await press('Escape')
    expect(wrapper.get('button').attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(wrapper.get('button').element)
  })

  it('sorts lazily and reuses the cached order while searching, collapsing and reopening', async () => {
    const sort = vi.spyOn(groupOptions, 'buildKeyGroupSections')
    wrapper = mount(KeyGroupSelect, { attachTo: document.body, props: { modelValue: 8, options: options() } })
    expect(sort).not.toHaveBeenCalled()
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(sort).toHaveBeenCalledTimes(1)
    await search('regular')
    await search('enterprise')
    await search('')
    popup().querySelector<HTMLButtonElement>('.key-group-heading')!.click()
    await nextTick()
    await press('Escape')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(sort).toHaveBeenCalledTimes(1)
    await wrapper.setProps({ options: options().reverse() })
    expect(sort).toHaveBeenCalledTimes(2)
  })

  it('reveals a truncated name on hover for authorized and denied groups', async () => {
    await open()
    for (const id of [3, 7]) {
      const option = popup().querySelector<HTMLElement>(`[data-group-id="${id}"]`)!
      const name = id === 3 ? 'Regular fast' : 'Enterprise blocked'
      const nameElement = option.querySelector<HTMLElement>('.groupOptionItemBadge > span.truncate')!
      expect(nameElement.getAttribute('title')).toBe(name)
    }
  })

  it('matches popup width to a wider trigger', async () => {
    wrapper = mount(KeyGroupSelect, { attachTo: document.body, props: { modelValue: null, options: options() } })
    vi.spyOn(wrapper.get('button').element, 'getBoundingClientRect').mockReturnValue({
      left: 120, right: 920, top: 180, bottom: 220, width: 800, height: 40, x: 120, y: 180, toJSON: () => ({})
    })
    vi.stubGlobal('innerWidth', 1280)
    vi.stubGlobal('innerHeight', 768)

    await wrapper.get('button').trigger('click')
    await flushPromises()

    expect(popup().style.width).toBe('800px')
    expect(popup().style.left).toBe('120px')
  })

  it('bounds a long-list popup at the lower-right viewport edge and follows resize', async () => {
    wrapper = mount(KeyGroupSelect, { attachTo: document.body, props: {
      modelValue: null,
      options: buildKeyGroupOptions(Array.from({ length: 1000 }, (_, i) => ({
        id: i + 1, name: `Long group ${i}`, platform: 'openai', rate_multiplier: (1000 - i) / 1000,
        user_whitelist_enabled: i % 2 === 0
      })) as Group[], {}, (key) => key)
    } })
    vi.spyOn(wrapper.get('button').element, 'getBoundingClientRect').mockReturnValue({
      left: 345, right: 385, top: 620, bottom: 660, width: 40, height: 40, x: 345, y: 620, toJSON: () => ({})
    })
    vi.stubGlobal('innerWidth', 390)
    vi.stubGlobal('innerHeight', 700)
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(parseFloat(popup().style.left)).toBeGreaterThanOrEqual(8)
    expect(parseFloat(popup().style.left) + parseFloat(popup().style.width)).toBeLessThanOrEqual(382)
    expect(popup().style.bottom).toBe('84px')
    expect(parseFloat(popup().style.maxHeight)).toBeLessThanOrEqual(608)
    expect(ids()).toHaveLength(1000)
    vi.stubGlobal('innerWidth', 320)
    window.dispatchEvent(new Event('resize'))
    await flushPromises()
    expect(parseFloat(popup().style.left) + parseFloat(popup().style.width)).toBeLessThanOrEqual(312)
    vi.unstubAllGlobals()
  })

  it.each([0, 100])('keeps the popup inside a keyboard-shrunken visual viewport with offset %i', async (offsetTop) => {
    await open()
    await press('Escape')
    vi.spyOn(wrapper.get('button').element, 'getBoundingClientRect').mockReturnValue({
      left: 345, right: 385, top: 620, bottom: 660, width: 40, height: 40, x: 345, y: 620, toJSON: () => ({})
    })
    vi.stubGlobal('innerWidth', 390)
    vi.stubGlobal('innerHeight', 700)
    const viewport = new EventTarget()
    Object.assign(viewport, { width: 390, height: 300, offsetLeft: 0, offsetTop })
    vi.stubGlobal('visualViewport', viewport)
    await wrapper.get('button').trigger('click')
    await flushPromises()
    const bottom = 700 - parseFloat(popup().style.bottom)
    const top = bottom - parseFloat(popup().style.maxHeight)
    expect(top).toBeGreaterThanOrEqual(offsetTop + 8)
    expect(bottom).toBeLessThanOrEqual(offsetTop + 292)

    Object.assign(viewport, { height: 240 })
    viewport.dispatchEvent(new Event('resize'))
    await flushPromises()
    const resizedBottom = 700 - parseFloat(popup().style.bottom)
    expect(resizedBottom - parseFloat(popup().style.maxHeight)).toBeGreaterThanOrEqual(offsetTop + 8)
    expect(resizedBottom).toBeLessThanOrEqual(offsetTop + 232)
  })
})

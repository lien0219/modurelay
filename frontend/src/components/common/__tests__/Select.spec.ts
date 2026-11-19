import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

import Select from '../Select.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

const originalInnerWidth = window.innerWidth
const originalInnerHeight = window.innerHeight
let unmountWrapper: (() => void) | undefined

const setViewportWidth = (width: number) => {
  Object.defineProperty(window, 'innerWidth', {
    configurable: true,
    value: width,
  })
}

const mockTriggerRect = (left: number, width: number, top = 20) => {
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({
    x: left,
    y: top,
    top,
    right: left + width,
    bottom: top + 40,
    left,
    width,
    height: 40,
    toJSON: () => ({}),
  })
}

const openSelect = async () => {
  const wrapper = mount(Select, {
    props: {
      modelValue: null,
      options: [
        {
          value: 'example',
          label: 'very-long-unbroken-option-value-that-must-not-overflow',
        },
      ],
    },
  })
  unmountWrapper = () => wrapper.unmount()

  await wrapper.get('button').trigger('click')
  await nextTick()

  return document.body.querySelector<HTMLElement>('.select-dropdown-portal')
}

afterEach(() => {
  unmountWrapper?.()
  unmountWrapper = undefined
  document.body.innerHTML = ''
  setViewportWidth(originalInnerWidth)
  Object.defineProperty(window, 'innerHeight', { configurable: true, value: originalInnerHeight })
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('Select dropdown viewport constraints', () => {
  it('keeps labels associated with unique triggers when multiple selects share a page', async () => {
    const wrapper = mount({
      components: { Select },
      template: '<div><Select label="First" :model-value="null" :options="[]" /><Select label="Second" :model-value="null" :options="[]" /><Select id="explicit-select" label="Explicit" :model-value="null" :options="[]" /></div>',
    })
    unmountWrapper = () => wrapper.unmount()

    const buttons = wrapper.findAll('.select-trigger')
    const labels = wrapper.findAll('label')
    const ids = buttons.map(button => button.attributes('id'))
    expect(new Set(ids).size).toBe(3)
    expect(labels.map(label => label.attributes('for'))).toEqual(ids)
    expect(ids[2]).toBe('explicit-select')

    await buttons[1].trigger('click')
    await nextTick()
    const menu = document.body.querySelector('[role="listbox"]')
    expect(buttons[1].attributes('aria-controls')).toBe(menu?.id)
  })

  it('allows an enclosing field label to name the trigger without a generic aria override', () => {
    const wrapper = mount({
      components: { Select },
      template: '<label>Workspace language<Select :model-value="null" :options="[]" /></label>',
    })
    unmountWrapper = () => wrapper.unmount()
    expect(wrapper.get('.select-trigger').attributes('aria-label')).toBeUndefined()
  })

  it('preserves the existing 200px minimum width when space is available', async () => {
    setViewportWidth(1024)
    mockTriggerRect(20, 80)

    const dropdown = await openSelect()

    expect(dropdown).not.toBeNull()
    expect(dropdown?.style.left).toBe('20px')
    expect(dropdown?.style.minWidth).toBe('200px')
    expect(dropdown?.style.maxWidth).toBe('996px')
  })

  it('shrinks the minimum width to fit near the right viewport edge', async () => {
    setViewportWidth(320)
    mockTriggerRect(220, 80)

    const dropdown = await openSelect()

    expect(dropdown).not.toBeNull()
    expect(dropdown?.style.left).toBe('220px')
    expect(dropdown?.style.minWidth).toBe('92px')
    expect(dropdown?.style.maxWidth).toBe('92px')
  })

  it('clamps a trigger left of the viewport to the safe padding', async () => {
    setViewportWidth(320)
    mockTriggerRect(-20, 80)

    const dropdown = await openSelect()

    expect(dropdown).not.toBeNull()
    expect(dropdown?.style.left).toBe('8px')
    expect(dropdown?.style.minWidth).toBe('200px')
    expect(dropdown?.style.maxWidth).toBe('304px')
  })

  it('clamps an offscreen-right trigger position to the viewport boundary', async () => {
    setViewportWidth(320)
    mockTriggerRect(400, 80)

    const dropdown = await openSelect()

    expect(dropdown).not.toBeNull()
    expect(dropdown?.style.left).toBe('312px')
    expect(dropdown?.style.minWidth).toBe('0px')
    expect(dropdown?.style.maxWidth).toBe('0px')
  })

  it('uses the larger space above and bounds a long menu when neither side can fit it', async () => {
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 300 })
    mockTriggerRect(20, 200, 140)
    const dropdown = await openSelect()
    await flushPromises()

    expect(dropdown?.style.top).toBe('')
    expect(dropdown?.style.bottom).toBe('164px')
    expect(dropdown?.style.maxHeight).toBe('128px')
  })

  it('keeps the safe bottom inset and recalculates available height after resize', async () => {
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 300 })
    mockTriggerRect(20, 200, 60)
    const dropdown = await openSelect()
    await flushPromises()

    expect(dropdown?.style.top).toBe('104px')
    expect(dropdown?.style.maxHeight).toBe('188px')
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 200 })
    window.dispatchEvent(new Event('resize'))
    await flushPromises()
    expect(dropdown?.style.top).toBe('104px')
    expect(dropdown?.style.maxHeight).toBe('88px')
  })

  it('repositions above the soft keyboard when only the visual viewport resizes', async () => {
    const viewport = Object.assign(new EventTarget(), { offsetLeft: 0, offsetTop: 0, width: 390, height: 800 })
    vi.stubGlobal('visualViewport', viewport)
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 800 })
    mockTriggerRect(20, 200, 260)
    const dropdown = await openSelect()
    await flushPromises()
    expect(dropdown?.style.top).toBe('304px')

    viewport.height = 360
    viewport.dispatchEvent(new Event('resize'))
    await flushPromises()
    expect(dropdown?.style.top).toBe('')
    expect(dropdown?.style.bottom).toBe('544px')
    expect(dropdown?.style.maxHeight).toBe('248px')
  })

  it('bounds the menu to the panned visual viewport and removes viewport listeners on close', async () => {
    const viewport = Object.assign(new EventTarget(), { offsetLeft: 80, offsetTop: 120, width: 250, height: 300 })
    const remove = vi.spyOn(viewport, 'removeEventListener')
    vi.stubGlobal('visualViewport', viewport)
    mockTriggerRect(20, 200, 150)
    const dropdown = await openSelect()
    await flushPromises()
    expect(dropdown?.style.left).toBe('88px')
    expect(dropdown?.style.maxWidth).toBe('234px')
    expect(dropdown?.style.top).toBe('194px')
    expect(dropdown?.style.maxHeight).toBe('218px')
    unmountWrapper?.()
    unmountWrapper = undefined
    expect(remove.mock.calls.map(call => call[0])).toEqual(expect.arrayContaining(['resize', 'scroll']))
  })

  it('batches scroll measurements per frame and cancels pending work on unmount', async () => {
    const frames: FrameRequestCallback[] = []
    vi.stubGlobal('requestAnimationFrame', vi.fn((callback: FrameRequestCallback) => { frames.push(callback); return frames.length }))
    const cancel = vi.fn()
    vi.stubGlobal('cancelAnimationFrame', cancel)
    mockTriggerRect(20, 200)
    await openSelect()
    await flushPromises()
    const initialFrameCount = frames.length
    const measure = vi.mocked(HTMLElement.prototype.getBoundingClientRect)
    measure.mockClear()
    window.dispatchEvent(new Event('scroll'))
    window.dispatchEvent(new Event('scroll'))
    window.dispatchEvent(new Event('scroll'))
    expect(frames).toHaveLength(initialFrameCount + 1)
    expect(measure).not.toHaveBeenCalled()
    frames[initialFrameCount](0)
    await flushPromises()
    expect(measure.mock.contexts.filter(element => (element as HTMLElement).classList.contains('select-trigger'))).toHaveLength(1)
    window.dispatchEvent(new Event('scroll'))
    const pendingFrameId = frames.length
    unmountWrapper?.()
    unmountWrapper = undefined
    expect(cancel).toHaveBeenCalledWith(pendingFrameId)
  })
})

describe('Select opening and keyboard continuation', () => {
  it('notifies consumers when the portal opens and closes after a selection', async () => {
    const wrapper = mount(Select, {
      props: { modelValue: null, options: [{ value: 'alpha', label: 'Alpha' }] },
      attachTo: document.body,
    })
    unmountWrapper = () => wrapper.unmount()
    expect(wrapper.emitted('openChange')).toBeUndefined()

    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('openChange')).toEqual([[true]])

    document.body.querySelector<HTMLElement>('[role="option"]')!.click()
    await flushPromises()
    expect(wrapper.emitted('openChange')).toEqual([[true], [false]])
    expect(wrapper.emitted('update:modelValue')).toEqual([['alpha']])
  })

  it('notifies consumers when a disabled field closes its open portal', async () => {
    const wrapper = mount(Select, {
      props: { modelValue: null, options: [] },
    })
    unmountWrapper = () => wrapper.unmount()

    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('openChange')).toEqual([[true]])

    await wrapper.setProps({ disabled: true })
    expect(wrapper.emitted('openChange')).toEqual([[true], [false]])
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it.each([false, true])('shows the current selection when a long list opens (searchable=%s)', async searchable => {
    let listHeight = 120
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const list = this.closest('.select-options') as HTMLElement | null
      const optionIndex = this.getAttribute('role') === 'option'
        ? Array.from(this.parentElement!.children).indexOf(this)
        : -1
      const top = optionIndex >= 0 ? 84 + optionIndex * 40 - (list?.scrollTop ?? 0) : 84
      const height = this.classList.contains('select-options') ? listHeight : 40
      return { x: 20, y: top, top, left: 20, right: 220, bottom: top + height, width: 200, height, toJSON: () => ({}) }
    })
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(function (this: HTMLElement) {
      return this.classList.contains('select-options') ? listHeight : 40
    })
    // A search header offsets the list inside its positioned menu. Scrolling
    // must use the list's viewport, rather than the option's menu-relative top.
    vi.spyOn(HTMLElement.prototype, 'offsetTop', 'get').mockImplementation(function (this: HTMLElement) {
      const index = this.getAttribute('role') === 'option' ? Array.from(this.parentElement!.children).indexOf(this) : 0
      return 24 + index * 40
    })
    const wrapper = mount(Select, {
      props: {
        modelValue: 'choice-19',
        searchable,
        options: Array.from({ length: 20 }, (_, index) => ({ value: `choice-${index}`, label: `Choice ${index}` })),
      },
      attachTo: document.body,
    })
    unmountWrapper = () => wrapper.unmount()
    await wrapper.get('button').trigger('click')
    await flushPromises()

    const list = document.querySelector<HTMLElement>('.select-options')!
    expect(list.scrollTop).toBe(680)
    listHeight = 80
    window.dispatchEvent(new Event('resize'))
    await flushPromises()
    expect(list.scrollTop).toBe(720)
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it.each([false, true].flatMap(searchable => [false, true].map(shiftKey => ({ searchable, shiftKey }))))(
    'returns Tab to its trigger before native focus traversal (searchable=$searchable, reverse=$shiftKey)',
    async ({ searchable, shiftKey }) => {
      const wrapper = mount(Select, {
        props: { modelValue: 'alpha', searchable, options: [{ value: 'alpha', label: 'Alpha' }] },
        attachTo: document.body,
      })
      unmountWrapper = () => wrapper.unmount()
      const trigger = wrapper.get('button').element
      await wrapper.get('button').trigger('click')
      await flushPromises()
      expect(document.activeElement).toBe(document.querySelector(searchable ? '.select-search-input' : '[role="listbox"]'))

      const event = new KeyboardEvent('keydown', { key: 'Tab', shiftKey, bubbles: true, cancelable: true })
      document.activeElement!.dispatchEvent(event)

      // jsdom does not perform native Tab traversal. Returning to the original
      // trigger synchronously lets the browser choose the adjacent page field.
      expect(document.activeElement).toBe(trigger)
      expect(event.defaultPrevented).toBe(false)
      await flushPromises()
      expect(trigger.getAttribute('aria-expanded')).toBe('false')
      expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    },
  )
})

describe('Select remote search', () => {
  const mountRemoteSelect = (props: Record<string, unknown> = {}) => {
    const wrapper = mount(Select, {
      props: {
        modelValue: null,
        remote: true,
        options: [
          { value: 'alpha', label: 'Alpha account' },
          { value: 'beta', label: 'Beta account' },
        ],
        ...props,
      },
    })
    unmountWrapper = () => wrapper.unmount()
    return wrapper
  }

  const openDropdown = async () => {
    const dropdown = document.body.querySelector<HTMLElement>('.select-dropdown-portal')
    expect(dropdown).not.toBeNull()
    return dropdown as HTMLElement
  }

  const typeSearchQuery = async (query: string) => {
    const dropdown = await openDropdown()
    const input = dropdown.querySelector<HTMLInputElement>('.select-search-input')
    expect(input).not.toBeNull()
    input!.value = query
    input!.dispatchEvent(new Event('input'))
    await nextTick()
  }

  it('emits debounced search events and skips local filtering in remote mode', async () => {
    vi.useFakeTimers()
    const wrapper = mountRemoteSelect()
    await wrapper.get('button').trigger('click')
    await nextTick()

    await typeSearchQuery('zzz')

    // 防抖窗口内不触发。
    expect(wrapper.emitted('search')).toBeUndefined()
    await vi.advanceTimersByTimeAsync(300)

    expect(wrapper.emitted('search')).toEqual([['zzz']])
    // 远程模式不做本地过滤：无命中的 query 下选项仍完整展示（由父组件更新 options）。
    const dropdown = await openDropdown()
    const labels = [...dropdown.querySelectorAll('.select-option-label')].map((el) => el.textContent)
    expect(labels).toContain('Alpha account')
    expect(labels).toContain('Beta account')
  })

  it('does not emit search when the dropdown closes and the query resets', async () => {
    vi.useFakeTimers()
    const wrapper = mountRemoteSelect()
    await wrapper.get('button').trigger('click')
    await nextTick()

    await typeSearchQuery('hidden')

    // 关闭下拉：排队中的防抖定时器应被取消，也不应因 query 重置而尾随 emit。
    await wrapper.get('button').trigger('click')
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)

    expect(wrapper.emitted('search')).toBeUndefined()
  })

  it('shows the loading text instead of empty text while loading with no options', async () => {
    const wrapper = mountRemoteSelect({ options: [], loading: true })
    await wrapper.get('button').trigger('click')
    await nextTick()

    const dropdown = await openDropdown()
    expect(dropdown.querySelector('.select-empty')?.textContent).toContain('common.loading')
  })

  it('emits loadMore from a paginated remote option list', async () => {
    const wrapper = mountRemoteSelect({ hasMore: true, loadMoreText: 'Load next page' })
    await wrapper.get('button').trigger('click')
    await nextTick()

    const dropdown = await openDropdown()
    const loadMore = dropdown.querySelector<HTMLElement>('.select-load-more')
    expect(loadMore?.textContent).toContain('Load next page')
    loadMore!.click()
    await nextTick()

    expect(wrapper.emitted('loadMore')).toHaveLength(1)
  })

  it('keeps local filtering and emits nothing when remote is not set', async () => {
    vi.useFakeTimers()
    const wrapper = mount(Select, {
      props: {
        modelValue: null,
        searchable: true,
        options: [
          { value: 'alpha', label: 'Alpha account' },
          { value: 'beta', label: 'Beta account' },
        ],
      },
    })
    unmountWrapper = () => wrapper.unmount()
    await wrapper.get('button').trigger('click')
    await nextTick()

    await typeSearchQuery('alpha')
    await vi.advanceTimersByTimeAsync(300)

    expect(wrapper.emitted('search')).toBeUndefined()
    const dropdown = await openDropdown()
    const labels = [...dropdown.querySelectorAll('.select-option-label')].map((el) => el.textContent)
    expect(labels).toEqual(['Alpha account'])
  })
})

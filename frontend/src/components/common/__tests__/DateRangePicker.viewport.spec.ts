import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import DateRangePicker from '../DateRangePicker.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: ref('en') }) }))

let wrapper: VueWrapper | undefined
let containerLeft = 88.875
let panelWidth = 320
let measure: ReturnType<typeof vi.spyOn>

async function openPicker() {
  wrapper = mount(DateRangePicker, {
    props: { startDate: '2026-11-18', endDate: '2026-11-18' },
    attachTo: document.body,
    global: { stubs: { Icon: true, transition: true } },
  })
  await wrapper.get('.date-picker-trigger').trigger('click')
  await nextTick()
  return wrapper.get<HTMLElement>('.date-picker-dropdown').element
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('innerWidth', 390)
  vi.stubGlobal('innerHeight', 844)
  containerLeft = 88.875
  panelWidth = 320
  measure = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(() => ({
    top: 180, bottom: 222, left: containerLeft, right: containerLeft + 180, width: 180, height: 42,
  }) as DOMRect)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockImplementation(function (this: HTMLElement) {
    return this.classList.contains('date-picker-dropdown') ? panelWidth : 180
  })
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('DateRangePicker viewport boundaries', () => {
  it('moves the dashboard dropdown inside the right gutter without moving it out of its container', async () => {
    const panel = await openPicker()
    expect(containerLeft + Number.parseFloat(panel.style.left) + 320).toBe(382)
    expect(panel.style.minWidth).toBe('320px')
    expect(panel.style.maxWidth).toBe('374px')
    expect(wrapper!.element.contains(panel)).toBe(true)
    expect(wrapper!.emitted('change')).toBeUndefined()
  })

  it('keeps an already fitting dropdown aligned and constrains it after a narrow resize', async () => {
    containerLeft = 24
    const panel = await openPicker()
    expect(panel.style.left).toBe('0px')
    vi.stubGlobal('innerWidth', 320)
    window.dispatchEvent(new Event('resize'))
    await vi.advanceTimersByTimeAsync(20)
    expect(panel.style.minWidth).toBe('304px')
    expect(panel.style.maxWidth).toBe('304px')
    expect(containerLeft + Number.parseFloat(panel.style.left)).toBe(8)
  })

  it('reduces its minimum width and updates when a zoomed viewport resizes or pans', async () => {
    const viewport = Object.assign(new EventTarget(), { offsetLeft: 50, offsetTop: 0, width: 280, height: 500 })
    vi.stubGlobal('visualViewport', viewport)
    const panel = await openPicker()
    expect(panel.style.minWidth).toBe('264px')
    expect(panel.style.maxWidth).toBe('264px')
    expect(containerLeft + Number.parseFloat(panel.style.left)).toBe(58)
    viewport.offsetLeft = 80
    viewport.dispatchEvent(new Event('scroll'))
    await vi.advanceTimersByTimeAsync(20)
    expect(containerLeft + Number.parseFloat(panel.style.left)).toBe(88)
    viewport.width = 240
    viewport.dispatchEvent(new Event('resize'))
    await vi.advanceTimersByTimeAsync(20)
    expect(panel.style.minWidth).toBe('224px')
    expect(panel.style.maxWidth).toBe('224px')
  })

  it('accounts for the restored minimum width when a narrow viewport expands without ResizeObserver', async () => {
    vi.stubGlobal('ResizeObserver', undefined)
    vi.stubGlobal('innerWidth', 280)
    const panel = await openPicker()
    expect(panel.style.minWidth).toBe('264px')
    panelWidth = 264
    vi.stubGlobal('innerWidth', 390)
    window.dispatchEvent(new Event('resize'))
    await vi.advanceTimersByTimeAsync(20)
    expect(panel.style.minWidth).toBe('320px')
    expect(containerLeft + Number.parseFloat(panel.style.left) + 320).toBe(382)
  })

  it('batches ancestor scroll measurements and ignores scrolling within its own panel', async () => {
    const panel = await openPicker()
    measure.mockClear()
    containerLeft = 140
    document.body.dispatchEvent(new Event('scroll'))
    document.body.dispatchEvent(new Event('scroll'))
    expect(measure).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(20)
    expect(measure).toHaveBeenCalledTimes(1)
    expect(containerLeft + Number.parseFloat(panel.style.left)).toBe(62)
    measure.mockClear()
    panel.dispatchEvent(new Event('scroll'))
    await vi.advanceTimersByTimeAsync(20)
    expect(measure).not.toHaveBeenCalled()
  })

  it('removes viewport listeners and cancels pending work on close and unmount', async () => {
    const viewport = Object.assign(new EventTarget(), { offsetLeft: 0, offsetTop: 0, width: 390, height: 844 })
    vi.stubGlobal('visualViewport', viewport)
    const remove = vi.spyOn(viewport, 'removeEventListener')
    await openPicker()
    window.dispatchEvent(new Event('resize'))
    await wrapper!.get('.date-picker-trigger').trigger('click')
    measure.mockClear()
    await vi.advanceTimersByTimeAsync(20)
    expect(measure).not.toHaveBeenCalled()
    expect(remove.mock.calls.map(call => call[0])).toEqual(expect.arrayContaining(['resize', 'scroll']))
    await wrapper!.get('.date-picker-trigger').trigger('click')
    window.dispatchEvent(new Event('resize'))
    wrapper!.unmount()
    wrapper = undefined
    measure.mockClear()
    await vi.advanceTimersByTimeAsync(20)
    expect(measure).not.toHaveBeenCalled()
  })
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import en from '@/i18n/locales/en/tools'
import zh from '@/i18n/locales/zh/tools'
import DoodleWorkspace from '../DoodleWorkspace.vue'

const locale = vi.hoisted(() => ({ value: 'en' as 'en' | 'zh' }))
const drawing = vi.hoisted(() => ({
  clearRect: vi.fn(),
  fillRect: vi.fn(),
  beginPath: vi.fn(),
  moveTo: vi.fn(),
  lineTo: vi.fn(),
  stroke: vi.fn(),
  drawImage: vi.fn(),
  save: vi.fn(),
  restore: vi.fn(),
  setTransform: vi.fn(),
}))

function translate(key: string): string {
  const messages = locale.value === 'zh' ? zh : en
  const value = key.split('.').reduce<unknown>((current, part) => (
    current && typeof current === 'object' ? (current as Record<string, unknown>)[part] : undefined
  ), messages)
  return typeof value === 'string' ? value : key
}

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: translate }) }))
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span aria-hidden="true" />' } }))

enableAutoUnmount(afterEach)
beforeEach(() => {
  locale.value = 'en'
  vi.clearAllMocks()
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(drawing as unknown as CanvasRenderingContext2D)
  vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockReturnValue('data:image/png;base64,drawing')
  Object.defineProperty(HTMLCanvasElement.prototype, 'setPointerCapture', { configurable: true, value: vi.fn() })
  Object.defineProperty(HTMLCanvasElement.prototype, 'releasePointerCapture', { configurable: true, value: vi.fn() })
})
afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

function mountDoodle(selectedLocale: 'en' | 'zh' = 'en') {
  locale.value = selectedLocale
  return mount(DoodleWorkspace, { attachTo: document.body })
}

describe('DoodleWorkspace', () => {
  it.each(['en', 'zh'] as const)('renders localized drawing controls and an accessible canvas in %s', (selectedLocale) => {
    const wrapper = mountDoodle(selectedLocale)
    const canvas = wrapper.get<HTMLCanvasElement>('[data-testid="doodle-canvas"]')
    expect(canvas.attributes('aria-label')).toBe(translate('tools.doodle.canvasLabel'))
    expect(canvas.attributes('tabindex')).toBe('0')
    expect(wrapper.get('[data-testid="doodle-undo"]').attributes('aria-label')).toBe(translate('tools.doodle.undo'))
    expect(wrapper.get('[data-testid="doodle-redo"]').attributes('aria-label')).toBe(translate('tools.doodle.redo'))
    expect(wrapper.get('[data-testid="doodle-export"]').text()).toBe(translate('tools.doodle.export'))
    expect(wrapper.findAll('input, select').length).toBeGreaterThanOrEqual(3)
  })

  it('switches between drawing and flowchart without removing the drawing controls', async () => {
    const wrapper = mountDoodle()
    expect(wrapper.get('[data-testid="doodle-canvas"]').exists()).toBe(true)

    await wrapper.get('[data-testid="doodle-mode-flowchart"]').trigger('click')

    expect(wrapper.get('[data-testid="doodle-flowchart"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="doodle-export"]').exists()).toBe(true)
    await wrapper.get('[data-testid="doodle-mode-drawing"]').trigger('click')
    expect(wrapper.get('[data-testid="doodle-canvas"]').exists()).toBe(true)
  })

  it('uses native fullscreen when available and tracks fullscreenchange', async () => {
    const wrapper = mountDoodle()
    const requestFullscreen = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(wrapper.element, 'requestFullscreen', { configurable: true, value: requestFullscreen })
    const fullscreenButton = wrapper.get('[data-testid="doodle-fullscreen"]')

    await fullscreenButton.trigger('click')

    expect(requestFullscreen).toHaveBeenCalledOnce()
    Object.defineProperty(document, 'fullscreenElement', { configurable: true, value: wrapper.element })
    document.dispatchEvent(new Event('fullscreenchange'))
    await wrapper.vm.$nextTick()
    expect(fullscreenButton.attributes('aria-pressed')).toBe('true')
  })

  it('falls back to a CSS fullscreen mode and exits it with Escape', async () => {
    const wrapper = mountDoodle()
    const fullscreenButton = wrapper.get('[data-testid="doodle-fullscreen"]')

    await fullscreenButton.trigger('click')

    expect(wrapper.classes()).toContain('doodle-workspace--fullscreen')
    await wrapper.trigger('keydown', { key: 'Escape' })
    expect(wrapper.classes()).not.toContain('doodle-workspace--fullscreen')
  })

  it('applies drawing shortcuts when the canvas is active and leaves focused inputs alone', async () => {
    const wrapper = mountDoodle()
    const canvas = wrapper.get('[data-testid="doodle-canvas"]')
    canvas.element.focus()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'r', bubbles: true, cancelable: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="doodle-tool-rectangle"]').attributes('aria-pressed')).toBe('true')

    const colorInput = wrapper.get('[data-testid="doodle-color"]')
    colorInput.element.focus()
    const inputShortcut = new KeyboardEvent('keydown', { key: 'b', bubbles: true, cancelable: true })
    colorInput.element.dispatchEvent(inputShortcut)
    await wrapper.vm.$nextTick()

    expect(inputShortcut.defaultPrevented).toBe(false)
    expect(wrapper.get('[data-testid="doodle-tool-rectangle"]').attributes('aria-pressed')).toBe('true')
  })

  it('draws pointer strokes, supports undo and redo, and clears the canvas', async () => {
    const wrapper = mountDoodle()
    const canvas = wrapper.get<HTMLCanvasElement>('[data-testid="doodle-canvas"]')
    vi.spyOn(canvas.element, 'getBoundingClientRect').mockReturnValue({
      x: 0, y: 0, left: 0, top: 0, right: 400, bottom: 225, width: 400, height: 225,
      toJSON: () => ({}),
    })

    await canvas.trigger('pointerdown', { pointerId: 4, pointerType: 'pen', button: 0, clientX: 20, clientY: 30 })
    await canvas.trigger('pointermove', { pointerId: 4, pointerType: 'pen', clientX: 80, clientY: 90 })
    await canvas.trigger('pointerup', { pointerId: 4, pointerType: 'pen', clientX: 100, clientY: 100 })
    expect(drawing.lineTo.mock.calls.length).toBeGreaterThan(2)
    expect(drawing.stroke).toHaveBeenCalled()

    await wrapper.get('[data-testid="doodle-undo"]').trigger('click')
    expect(drawing.clearRect).toHaveBeenCalled()
    await wrapper.get('[data-testid="doodle-redo"]').trigger('click')
    expect(drawing.stroke.mock.calls.length).toBeGreaterThan(1)
    await wrapper.get('[data-testid="doodle-clear"]').trigger('click')
    expect(wrapper.get('[data-testid="doodle-undo"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="doodle-redo"]').attributes('disabled')).toBeDefined()
  })

  it('clears redo history when Clear is used after undoing every stroke', async () => {
    const wrapper = mountDoodle()
    const canvas = wrapper.get('[data-testid="doodle-canvas"]')
    await canvas.trigger('pointerdown', { pointerId: 8, pointerType: 'mouse', button: 0, clientX: 10, clientY: 10 })
    await canvas.trigger('pointerup', { pointerId: 8, pointerType: 'mouse', button: 0, clientX: 10, clientY: 10 })
    await wrapper.get('[data-testid="doodle-undo"]').trigger('click')
    expect(wrapper.get('[data-testid="doodle-redo"]').attributes('disabled')).toBeUndefined()

    await wrapper.get('[data-testid="doodle-clear"]').trigger('click')

    expect(wrapper.get('[data-testid="doodle-redo"]').attributes('disabled')).toBeDefined()
  })

  it.each([
    { mode: 'white', fill: '#ffffff' },
    { mode: 'dark', fill: '#0d1210' },
  ])('keeps the $mode canvas background opaque when exporting after erasing', async ({ mode, fill }) => {
    const wrapper = mountDoodle()
    const canvas = wrapper.get('[data-testid="doodle-canvas"]')
    vi.spyOn(canvas.element, 'getBoundingClientRect').mockReturnValue({
      x: 0, y: 0, left: 0, top: 0, right: 400, bottom: 225, width: 400, height: 225,
      toJSON: () => ({}),
    })
    window.dispatchEvent(new Event('resize'))
    await wrapper.get('[data-testid="doodle-background"]').setValue(mode)
    await canvas.trigger('pointerdown', { pointerId: 9, pointerType: 'mouse', button: 0, clientX: 20, clientY: 20 })
    await canvas.trigger('pointerup', { pointerId: 9, pointerType: 'mouse', button: 0, clientX: 20, clientY: 20 })
    await wrapper.get('.doodle-tool-toggle').findAll('button')[1]!.trigger('click')
    await canvas.trigger('pointerdown', { pointerId: 10, pointerType: 'mouse', button: 0, clientX: 20, clientY: 20 })
    await canvas.trigger('pointerup', { pointerId: 10, pointerType: 'mouse', button: 0, clientX: 20, clientY: 20 })
    vi.clearAllMocks()

    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    await wrapper.get('[data-testid="doodle-export"]').trigger('click')

    expect(drawing.fillRect).toHaveBeenCalledWith(0, 0, canvas.element.width, canvas.element.height)
    expect(drawing.fillStyle).toBe(fill)
    expect(drawing.drawImage).toHaveBeenCalledWith(canvas.element, 0, 0)
  })

  it('recovers drawing when pointer capture fails and ignores secondary mouse buttons', async () => {
    const wrapper = mountDoodle()
    const canvas = wrapper.get('[data-testid="doodle-canvas"]')
    vi.spyOn(canvas.element, 'getBoundingClientRect').mockReturnValue({
      x: 0, y: 0, left: 0, top: 0, right: 400, bottom: 225, width: 400, height: 225,
      toJSON: () => ({}),
    })
    window.dispatchEvent(new Event('resize'))
    vi.mocked(canvas.element.setPointerCapture).mockImplementation(() => { throw new Error('capture unavailable') })

    await canvas.trigger('pointerdown', { pointerId: 11, pointerType: 'mouse', button: 2, clientX: 20, clientY: 20 })
    expect(drawing.stroke).not.toHaveBeenCalled()

    await canvas.trigger('pointerdown', { pointerId: 12, pointerType: 'mouse', button: 0, clientX: 20, clientY: 20 })
    const pointerEvent = (type: string, clientX: number, clientY: number) => Object.assign(new Event(type), {
      pointerId: 12, pointerType: 'mouse', button: 0, clientX, clientY,
    })
    window.dispatchEvent(pointerEvent('pointermove', 80, 80))
    window.dispatchEvent(pointerEvent('pointerup', 100, 100))

    expect(drawing.stroke).toHaveBeenCalled()
    await nextTick()
    expect(wrapper.get('[data-testid="doodle-undo"]').attributes('disabled')).toBeUndefined()
  })

  it('exports the current canvas as a PNG without uploading it', async () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const wrapper = mountDoodle()
    await wrapper.get('[data-testid="doodle-export"]').trigger('click')
    expect(HTMLCanvasElement.prototype.toDataURL).toHaveBeenCalledWith('image/png')
    expect(click).toHaveBeenCalledOnce()
  })

  it('allows drawing with the keyboard when the canvas has focus', async () => {
    const wrapper = mountDoodle()
    const canvas = wrapper.get('[data-testid="doodle-canvas"]')
    await canvas.trigger('keydown', { key: 'ArrowRight' })
    await canvas.trigger('keydown', { key: 'Enter' })
    await canvas.trigger('keydown', { key: 'ArrowDown' })
    await canvas.trigger('keydown', { key: 'Enter' })
    expect(drawing.stroke).toHaveBeenCalled()
  })

  it('caps canvas resolution at 2x device scale and redraws normalized strokes after resize', async () => {
    let width = 320
    let height = 180
    const observers: ResizeObserverMock[] = []
    class ResizeObserverMock {
      constructor(private readonly callback: ResizeObserverCallback) { observers.push(this) }
      observe() {}
      disconnect() {}
      resize() { this.callback([], this as unknown as ResizeObserver) }
    }
    vi.stubGlobal('ResizeObserver', ResizeObserverMock)
    Object.defineProperty(window, 'devicePixelRatio', { configurable: true, value: 3 })
    const wrapper = mountDoodle()
    const canvas = wrapper.get<HTMLCanvasElement>('[data-testid="doodle-canvas"]')
    vi.spyOn(canvas.element, 'getBoundingClientRect').mockImplementation(() => ({
      x: 0, y: 0, left: 0, top: 0, right: width, bottom: height, width, height, toJSON: () => ({}),
    }))
    const resizeObserver = observers[0]!
    resizeObserver.resize()
    expect(canvas.element.width).toBe(640)
    expect(canvas.element.height).toBe(360)

    await canvas.trigger('pointerdown', { pointerId: 6, pointerType: 'mouse', button: 0, clientX: 20, clientY: 30 })
    await canvas.trigger('pointermove', { pointerId: 6, pointerType: 'mouse', clientX: 80, clientY: 90 })
    await canvas.trigger('pointerup', { pointerId: 6, pointerType: 'mouse', clientX: 80, clientY: 90 })
    const previousStrokeCalls = drawing.stroke.mock.calls.length
    width = 640
    height = 360
    resizeObserver.resize()
    expect(canvas.element.width).toBe(1280)
    expect(canvas.element.height).toBe(720)
    expect(drawing.stroke.mock.calls.length).toBeGreaterThan(previousStrokeCalls)
  })
})

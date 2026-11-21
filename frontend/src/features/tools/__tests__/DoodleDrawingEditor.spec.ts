import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import DoodleDrawingEditor from '../DoodleDrawingEditor.vue'
import type { DrawingTool } from '../doodleDrawing'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span />' } }))

const ctx = { clearRect: vi.fn(), save: vi.fn(), restore: vi.fn(), setTransform: vi.fn(), beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), stroke: vi.fn(), fillRect: vi.fn(), drawImage: vi.fn() }
enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.clearAllMocks()
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as unknown as CanvasRenderingContext2D)
  vi.stubGlobal('ResizeObserver', undefined)
})
afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals() })

function setup(tool: DrawingTool = 'rectangle') {
  const wrapper = mount(DoodleDrawingEditor, { props: { tool }, attachTo: document.body })
  const canvas = wrapper.get<HTMLCanvasElement>('[data-testid="doodle-canvas"]')
  vi.spyOn(canvas.element, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, width: 1000, height: 600, right: 1000, bottom: 600, x: 0, y: 0, toJSON: () => ({}) })
  window.dispatchEvent(new Event('resize'))
  return { wrapper, canvas }
}

describe('DoodleDrawingEditor', () => {
  it('selects, drags, deletes and restores a shape with independent history', async () => {
    const { wrapper, canvas } = setup()
    await canvas.trigger('pointerdown', { pointerId: 1, button: 0, clientX: 100, clientY: 100 })
    await canvas.trigger('pointerup', { pointerId: 1, button: 0, clientX: 300, clientY: 250 })
    await wrapper.setProps({ tool: 'select' })
    await canvas.trigger('pointerdown', { pointerId: 2, button: 0, clientX: 200, clientY: 200 })
    await canvas.trigger('pointerup', { pointerId: 2, button: 0, clientX: 400, clientY: 300 })
    expect(wrapper.get('[data-testid="doodle-selection"]').attributes('style')).toContain('left: 30%')
    await canvas.trigger('keydown', { key: 'Delete' })
    expect(wrapper.find('[data-testid="doodle-selection"]').exists()).toBe(false)
    ctx.stroke.mockClear()
    wrapper.vm.undo()
    expect(ctx.stroke).toHaveBeenCalled()
    wrapper.vm.undo()
    wrapper.vm.redo()
    await nextTick()
    expect(wrapper.emitted('history-change')?.at(-1)).toEqual([{ canUndo: true, canRedo: true }])
  })

  it('pans with Space and does not create a new object', async () => {
    const { wrapper, canvas } = setup('brush')
    await canvas.trigger('keydown', { key: ' ' })
    await canvas.trigger('pointerdown', { pointerId: 3, button: 0, clientX: 100, clientY: 100 })
    await canvas.trigger('pointerup', { pointerId: 3, button: 0, clientX: 200, clientY: 150 })
    await canvas.trigger('keyup', { key: ' ' })
    expect(wrapper.emitted('history-change')?.at(-1)).toEqual([{ canUndo: false, canRedo: false }])
    expect(ctx.stroke).not.toHaveBeenCalled()
  })

  it('preserves editable focus, composition and modifier shortcuts', async () => {
    const { wrapper, canvas } = setup('brush')
    const input = document.createElement('input')
    document.body.append(input)
    const typing = new KeyboardEvent('keydown', { key: 'r', bubbles: true, cancelable: true })
    input.dispatchEvent(typing)
    wrapper.vm.handleKeydown(typing)
    await canvas.trigger('keydown', { key: 'r', isComposing: true })
    await canvas.trigger('keydown', { key: 'r', altKey: true })
    expect(wrapper.emitted('update:tool')).toBeUndefined()
    expect(typing.defaultPrevented).toBe(false)
    await canvas.trigger('keydown', { key: 'r' })
    expect(wrapper.emitted('update:tool')).toEqual([['rectangle']])
    input.remove()
  })

  it('supports keyboard shape creation, nudge and clean export without selection', async () => {
    const { wrapper, canvas } = setup()
    await canvas.trigger('keydown', { key: 'Enter' })
    await canvas.trigger('keydown', { key: 'ArrowRight' })
    await canvas.trigger('keydown', { key: 'ArrowDown' })
    await canvas.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('history-change')?.at(-1)).toEqual([{ canUndo: true, canRedo: false }])
    await wrapper.setProps({ tool: 'select' })
    await canvas.trigger('pointerdown', { pointerId: 4, button: 0, clientX: 505, clientY: 305 })
    await canvas.trigger('pointerup', { pointerId: 4, button: 0, clientX: 505, clientY: 305 })
    await canvas.trigger('keydown', { key: 'ArrowRight', shiftKey: true })
    expect(wrapper.find('[data-testid="doodle-selection"]').exists()).toBe(true)
    const exported = wrapper.vm.getPngCanvas()
    expect(exported).toBeInstanceOf(HTMLCanvasElement)
    expect(exported).not.toBe(canvas.element)
  })

  it('keeps a committed snapshot unchanged when a new stroke is drawn after undo', async () => {
    const { wrapper, canvas } = setup('brush')
    const draw = async (id: number, x: number) => {
      await canvas.trigger('pointerdown', { pointerId: id, button: 0, clientX: x, clientY: 100 })
      await canvas.trigger('pointerup', { pointerId: id, button: 0, clientX: x + 50, clientY: 150 })
    }
    await draw(11, 100)
    await draw(12, 300)
    wrapper.vm.undo()
    await draw(13, 500)
    wrapper.vm.undo()
    ctx.moveTo.mockClear()
    wrapper.vm.redo()
    expect(ctx.moveTo.mock.calls).toContainEqual([100, 100])
    expect(ctx.moveTo.mock.calls).toContainEqual([500, 100])
    expect(ctx.moveTo.mock.calls).not.toContainEqual([300, 100])
  })

  it('restores pointer drafts on cancel and handles capture failure outside the canvas', async () => {
    const { wrapper, canvas } = setup('brush')
    Object.defineProperty(canvas.element, 'setPointerCapture', { configurable: true, value: () => { throw new Error('unsupported') } })
    await canvas.trigger('pointerdown', { pointerId: 20, button: 0, clientX: 100, clientY: 100 })
    window.dispatchEvent(Object.assign(new Event('pointermove'), { pointerId: 20, clientX: 200, clientY: 200 }))
    window.dispatchEvent(Object.assign(new Event('pointercancel'), { pointerId: 20 }))
    await nextTick()
    expect(wrapper.emitted('history-change')?.at(-1)).toEqual([{ canUndo: false, canRedo: false }])
    await canvas.trigger('pointerdown', { pointerId: 21, button: 0, clientX: 100, clientY: 100 })
    window.dispatchEvent(Object.assign(new Event('pointerup'), { pointerId: 21, clientX: 200, clientY: 200 }))
    await nextTick()
    expect(wrapper.emitted('history-change')?.at(-1)).toEqual([{ canUndo: true, canRedo: false }])
  })

  it('does not create undo entries for selecting or panning an existing shape', async () => {
    const { wrapper, canvas } = setup()
    await canvas.trigger('pointerdown', { pointerId: 30, button: 0, clientX: 100, clientY: 100 })
    await canvas.trigger('pointerup', { pointerId: 30, button: 0, clientX: 300, clientY: 250 })
    await wrapper.setProps({ tool: 'select' })
    await canvas.trigger('pointerdown', { pointerId: 31, button: 0, clientX: 200, clientY: 200 })
    await canvas.trigger('pointerup', { pointerId: 31, button: 0, clientX: 200, clientY: 200 })
    await wrapper.setProps({ tool: 'pan' })
    await canvas.trigger('pointerdown', { pointerId: 32, button: 0, clientX: 100, clientY: 100 })
    await canvas.trigger('pointerup', { pointerId: 32, button: 0, clientX: 200, clientY: 150 })
    wrapper.vm.undo()
    await nextTick()
    expect(wrapper.emitted('history-change')?.at(-1)).toEqual([{ canUndo: false, canRedo: true }])
  })

  it('scopes shortcuts and restores transient Space state when inactive', async () => {
    const { wrapper, canvas } = setup('brush')
    await canvas.trigger('keydown', { key: ' ' })
    await wrapper.setProps({ active: false })
    await canvas.trigger('keydown', { key: 'r' })
    expect(wrapper.emitted('update:tool')).toBeUndefined()
    expect(wrapper.find('.doodle-canvas-frame--pan').exists()).toBe(false)
  })
})

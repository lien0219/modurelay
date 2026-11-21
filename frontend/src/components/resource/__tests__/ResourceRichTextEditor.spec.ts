import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import ResourceRichTextEditor from '../ResourceRichTextEditor.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const execCommand = vi.fn()
const originalExecCommand = Object.getOwnPropertyDescriptor(document, 'execCommand')

enableAutoUnmount(afterEach)

beforeEach(() => {
  execCommand.mockReset().mockReturnValue(true)
  Object.defineProperty(document, 'execCommand', { configurable: true, value: execCommand })
})

afterEach(() => {
  vi.restoreAllMocks()
  window.getSelection()?.removeAllRanges()
  if (originalExecCommand) Object.defineProperty(document, 'execCommand', originalExecCommand)
  else Reflect.deleteProperty(document, 'execCommand')
})

async function render(props: Partial<InstanceType<typeof ResourceRichTextEditor>['$props']> = {}) {
  const wrapper = mount(ResourceRichTextEditor, {
    attachTo: document.body,
    props: { modelValue: '<p>Selected text</p>', placeholder: 'Write your response', ...props },
    global: { stubs: { Icon: true } },
  })
  await flushPromises()
  return wrapper
}

function click(button: HTMLButtonElement, detail = 1) {
  button.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail }))
}

describe('ResourceRichTextEditor interactions', () => {
  it('applies formatting and publishes updated HTML for pointer and keyboard-synthesized clicks', async () => {
    const wrapper = await render()
    const surface = wrapper.get<HTMLElement>('[role="textbox"]').element
    execCommand.mockImplementation((command: string) => {
      surface.innerHTML = command === 'bold' ? '<p><strong>Selected text</strong></p>' : '<p><em>Selected text</em></p>'
      return true
    })

    click(wrapper.findAll<HTMLButtonElement>('button')[0].element)
    await flushPromises()
    expect(execCommand).toHaveBeenLastCalledWith('bold', false, undefined)
    expect(wrapper.emitted('update:modelValue')?.slice(-1)[0]).toEqual(['<p><strong>Selected text</strong></p>'])

    const italic = wrapper.findAll<HTMLButtonElement>('button')[1].element
    italic.focus()
    // Browsers turn keyboard activation into a detail=0 click. jsdom does not
    // synthesize that default action from KeyboardEvent, so dispatch it here.
    click(italic, 0)
    await flushPromises()
    expect(execCommand).toHaveBeenCalledTimes(2)
    expect(execCommand).toHaveBeenLastCalledWith('italic', false, undefined)
    expect(wrapper.emitted('update:modelValue')?.slice(-1)[0]).toEqual(['<p><em>Selected text</em></p>'])
    expect(wrapper.emitted('update:textLength')?.slice(-1)[0]).toEqual([13])
  })

  it('prevents toolbar mousedown from losing the selection and executes the command only on click', async () => {
    const wrapper = await render()
    const surface = wrapper.get<HTMLElement>('[role="textbox"]').element
    surface.focus()
    const range = document.createRange()
    range.selectNodeContents(surface)
    const selection = window.getSelection()!
    selection.removeAllRanges()
    selection.addRange(range)
    const button = wrapper.get<HTMLButtonElement>('button').element
    const mousedown = new MouseEvent('mousedown', { bubbles: true, cancelable: true })

    button.dispatchEvent(mousedown)
    expect(mousedown.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(surface)
    expect(selection.toString()).toBe('Selected text')
    expect(execCommand).not.toHaveBeenCalled()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()

    button.dispatchEvent(new MouseEvent('mouseup', { bubbles: true }))
    click(button)
    await flushPromises()
    expect(execCommand).toHaveBeenCalledOnce()
    expect(execCommand).toHaveBeenCalledWith('bold', false, undefined)
    expect(wrapper.emitted('update:modelValue')).toEqual([['<p>Selected text</p>']])
  })

  it('keeps a disabled editor and every formatting tool inactive', async () => {
    const wrapper = await render({ disabled: true })
    expect(wrapper.get('[role="textbox"]').attributes('contenteditable')).toBe('false')
    for (const button of wrapper.findAll<HTMLButtonElement>('button')) {
      expect(button.element.disabled).toBe(true)
      button.element.click()
      click(button.element, 0)
    }
    await flushPromises()
    expect(execCommand).not.toHaveBeenCalled()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('preserves sanitization and rolls back content exceeding the configured text limit', async () => {
    const wrapper = await render({ modelValue: '<p onclick="alert(1)">Safe</p><script>hidden()</script>', maxLength: 6 })
    const surface = wrapper.get<HTMLElement>('[role="textbox"]')
    expect(surface.element.innerHTML).toBe('<p>Safe</p>')
    expect(wrapper.emitted('update:textLength')?.slice(-1)[0]).toEqual([4])

    surface.element.innerHTML = '<p style="color:red" data-extra="bad"><strong>Valid</strong></p><img src=x onerror="alert(1)">'
    await surface.trigger('input')
    expect(wrapper.emitted('update:modelValue')?.slice(-1)[0]).toEqual(['<p><strong>Valid</strong></p>'])
    expect(wrapper.emitted('update:textLength')?.slice(-1)[0]).toEqual([5])
    const updateCount = wrapper.emitted('update:modelValue')?.length

    surface.element.innerHTML = '<p>Too many characters</p>'
    await surface.trigger('input')
    expect(surface.element.innerHTML).toBe('<p><strong>Valid</strong></p>')
    expect(wrapper.emitted('update:modelValue')).toHaveLength(updateCount!)
    expect(wrapper.emitted('update:textLength')?.slice(-1)[0]).toEqual([5])
  })

  it('blurs on Ctrl or Command plus Enter without issuing formatting or model updates', async () => {
    const wrapper = await render()
    const surface = wrapper.get<HTMLElement>('[role="textbox"]').element
    for (const modifier of ['ctrlKey', 'metaKey'] as const) {
      surface.focus()
      expect(document.activeElement).toBe(surface)
      const event = new KeyboardEvent('keydown', { key: 'Enter', [modifier]: true, bubbles: true, cancelable: true })
      surface.dispatchEvent(event)
      expect(event.defaultPrevented).toBe(true)
      expect(document.activeElement).not.toBe(surface)
    }
    expect(execCommand).not.toHaveBeenCalled()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})

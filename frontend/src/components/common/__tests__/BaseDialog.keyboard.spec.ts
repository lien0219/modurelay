import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import BaseDialog from '../BaseDialog.vue'
import Select from '../Select.vue'
import Input from '../Input.vue'
import DateRangePicker from '../DateRangePicker.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }) }))

const mounted: VueWrapper[] = []
const tab = (shiftKey = false) => {
  const event = new KeyboardEvent('keydown', { key: 'Tab', shiftKey, bubbles: true, cancelable: true })
  document.activeElement!.dispatchEvent(event)
  return event
}

afterEach(() => {
  mounted.splice(0).forEach((wrapper) => wrapper.unmount())
  document.body.innerHTML = ''
})

it('wraps Tab and Shift+Tab around the active dialog and skips disabled controls', async () => {
  const wrapper = mount(BaseDialog, {
    attachTo: document.body,
    props: { show: true, title: 'Invoice' },
    slots: { default: '<input aria-label="Invoice title"><button disabled>Unavailable</button><button data-testid="last">Submit</button><div style="display: none"><button>Hidden action</button></div>' }
  })
  mounted.push(wrapper)
  await flushPromises()
  const first = document.querySelector<HTMLButtonElement>('.base-dialog-close')!
  const last = document.querySelector<HTMLButtonElement>('[data-testid="last"]')!
  last.focus()
  expect(tab().defaultPrevented).toBe(true)
  expect(document.activeElement).toBe(first)
  expect(tab(true).defaultPrevented).toBe(true)
  expect(document.activeElement).toBe(last)
})

it('keeps focus on the panel when the dialog has no operable controls', async () => {
  const wrapper = mount(BaseDialog, {
    attachTo: document.body, props: { show: true, title: 'Loading', showCloseButton: false },
    slots: { default: '<p>Loading content</p>' }
  })
  mounted.push(wrapper)
  await flushPromises()
  const panel = document.querySelector<HTMLElement>('.modal-content')!
  expect(document.activeElement).toBe(panel)
  expect(tab().defaultPrevented).toBe(true)
  expect(document.activeElement).toBe(panel)
})

it('wraps only the topmost BaseDialog', async () => {
  const lower = mount(BaseDialog, {
    attachTo: document.body, props: { show: true, title: 'Invoice' },
    slots: { default: '<button data-testid="lower-last">Invoice action</button>' }
  })
  const upper = mount(BaseDialog, {
    attachTo: document.body, props: { show: true, title: 'Refund' },
    slots: { default: '<button data-testid="upper-last">Refund action</button>' }
  })
  mounted.push(upper, lower)
  await flushPromises()
  const upperPanel = document.querySelector('[data-testid="upper-last"]')!.closest('.modal-content')!
  const upperLast = document.querySelector<HTMLButtonElement>('[data-testid="upper-last"]')!
  upperLast.focus()
  tab()
  expect(document.activeElement).toBe(upperPanel.querySelector('.base-dialog-close'))
  tab(true)
  expect(document.activeElement).toBe(upperLast)
})

it.each([false, true])('returns an owned Select portal Tab to the next or previous modal control (searchable=%s)', async searchable => {
  const Host = defineComponent({
    components: { BaseDialog, AppSelect: Select },
    setup: () => ({ value: ref<string | null>(null), searchable, options: [{ value: 'alpha', label: 'Alpha' }] }),
    template: `
      <BaseDialog :show="true" title="Invoice">
        <input data-testid="before-select" aria-label="Before selector" />
        <AppSelect v-model="value" :searchable="searchable" :options="options" />
        <input data-testid="after-select" aria-label="After selector" />
      </BaseDialog>
    `
  })
  const wrapper = mount(Host, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  const select = wrapper.getComponent(Select)
  await select.get('.select-trigger').trigger('click')
  await flushPromises()
  expect(document.activeElement).toBe(document.querySelector(searchable ? '.select-search-input' : '[role="listbox"]'))
  // Native event callbacks can flush Vue's close update before document
  // bubbling; model its already-cleared ARIA ownership link in jsdom too.
  document.querySelector('[role="listbox"]')!.addEventListener('keydown', () => {
    select.get('.select-trigger').element.removeAttribute('aria-controls')
  }, { once: true })
  expect(tab().defaultPrevented).toBe(true)
  await flushPromises()
  expect(select.get('.select-trigger').attributes('aria-expanded')).toBe('false')
  expect(document.activeElement).toBe(document.querySelector('[data-testid="after-select"]'))
  await select.get('.select-trigger').trigger('click')
  await flushPromises()
  document.querySelector('[role="listbox"]')!.addEventListener('keydown', () => {
    select.get('.select-trigger').element.removeAttribute('aria-controls')
  }, { once: true })
  expect(tab(true).defaultPrevented).toBe(true)
  await flushPromises()
  expect(select.get('.select-trigger').attributes('aria-expanded')).toBe('false')
  expect(document.activeElement).toBe(document.querySelector('[data-testid="before-select"]'))
  expect(select.emitted('update:modelValue')).toBeUndefined()
})

it('leaves middle Input and native date-field Tab handling to the browser', async () => {
  const Host = defineComponent({
    components: { BaseDialog, AppInput: Input, DateRangePicker },
    setup: () => ({ text: ref(''), start: ref('2026-11-01'), end: ref('2026-11-17') }),
    template: `
      <BaseDialog :show="true" title="Filter">
        <AppInput v-model="text" label="Invoice title" />
        <DateRangePicker v-model:start-date="start" v-model:end-date="end" />
        <button>Apply filter</button>
      </BaseDialog>
    `
  })
  const wrapper = mount(Host, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  const input = wrapper.getComponent(Input).get<HTMLInputElement>('input')
  input.element.focus()
  expect(tab().defaultPrevented).toBe(false)
  await wrapper.getComponent(DateRangePicker).get('.date-picker-trigger').trigger('click')
  await flushPromises()
  const date = document.querySelector<HTMLInputElement>('.date-picker-dropdown input[type="date"]')!
  date.focus()
  expect(tab().defaultPrevented).toBe(false)
  expect(document.activeElement).toBe(date)
})

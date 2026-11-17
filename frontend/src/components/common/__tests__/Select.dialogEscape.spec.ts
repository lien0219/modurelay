import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref } from 'vue'
import BaseDialog from '../BaseDialog.vue'
import Select from '../Select.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

let wrapper: ReturnType<typeof mount> | undefined

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})

async function pressEscape() {
  document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', {
    key: 'Escape', bubbles: true, cancelable: true
  }))
  await nextTick()
  await nextTick()
}

describe('Select inside a dialog', () => {
  it.each([false, true])('uses separate Escape presses to close the dropdown and dialog (searchable=%s)', async searchable => {
    const Host = defineComponent({
      components: { BaseDialog, AppSelect: Select },
      setup() {
        return {
          show: ref(false),
          value: ref<string | null>(null),
          searchable,
          options: [{ value: 'alpha', label: 'Alpha' }, { value: 'beta', label: 'Beta' }]
        }
      },
      template: `
        <button data-testid="open-dialog" @click="show = true">Open settings</button>
        <BaseDialog :show="show" title="Settings" @close="show = false">
          <AppSelect v-model="value" :searchable="searchable" :options="options" />
        </BaseDialog>
      `
    })
    wrapper = mount(Host, { attachTo: document.body })
    const opener = wrapper.get<HTMLButtonElement>('[data-testid="open-dialog"]')
    opener.element.focus()
    await opener.trigger('click')
    await nextTick()

    const select = wrapper.getComponent(Select)
    const trigger = select.get<HTMLButtonElement>('.select-trigger')
    await trigger.trigger('click')
    await nextTick()
    expect(document.activeElement).toBe(document.querySelector(searchable ? '.select-search-input' : '[role="listbox"]'))

    await pressEscape()

    expect(wrapper.getComponent(BaseDialog).props('show')).toBe(true)
    expect(wrapper.getComponent(BaseDialog).emitted('close')).toBeUndefined()
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)
    expect(document.body.classList.contains('modal-open')).toBe(true)
    expect(select.emitted('update:modelValue')).toBeUndefined()

    await pressEscape()

    expect(wrapper.getComponent(BaseDialog).props('show')).toBe(false)
    expect(wrapper.getComponent(BaseDialog).emitted('close')).toHaveLength(1)
    expect(document.activeElement).toBe(opener.element)
    expect(document.body.classList.contains('modal-open')).toBe(false)
  })
})

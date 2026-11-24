import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import Toggle from '../Toggle.vue'

describe('Toggle', () => {
  it('exposes an accessible compact switch without changing its model contract', async () => {
    const wrapper = mount(Toggle, {
      props: { modelValue: false, size: 'sm', label: 'Enable feature' },
    })
    const button = wrapper.get('button[role="switch"]')

    expect(button.classes()).toContain('mr-toggle--sm')
    expect(button.attributes('aria-label')).toBe('Enable feature')
    expect(button.attributes('aria-checked')).toBe('false')

    await button.trigger('click')

    expect(wrapper.emitted('update:modelValue')).toEqual([[true]])
  })

  it('keeps disabled switches inoperable', async () => {
    const wrapper = mount(Toggle, {
      props: { modelValue: true, disabled: true, label: 'Enable feature' },
    })
    const button = wrapper.get('button[role="switch"]')

    expect(button.attributes('aria-checked')).toBe('true')
    expect((button.element as HTMLButtonElement).disabled).toBe(true)
    await button.trigger('click')

    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})

import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import { afterEach, describe, expect, it } from 'vitest'

import BaseDialog from '../BaseDialog.vue'

enableAutoUnmount(afterEach)

describe('BaseDialog locale updates', () => {
  it('updates the close label in place when the application locale changes', async () => {
    const i18n = createI18n({
      legacy: false,
      locale: 'en',
      messages: { en: { common: { close: 'Close' } }, zh: { common: { close: '关闭' } } },
    })
    mount(BaseDialog, {
      props: { show: true, title: 'Details' },
      slots: { default: '<input aria-label="Draft" value="Keep this draft" />' },
      global: { plugins: [i18n], stubs: { Icon: true } },
    })
    await nextTick()

    const input = document.body.querySelector<HTMLInputElement>('[aria-label="Draft"]')!
    expect(document.body.querySelector('.base-dialog-close')?.getAttribute('aria-label')).toBe('Close')
    i18n.global.locale.value = 'zh'
    await nextTick()

    expect(document.body.querySelector('.base-dialog-close')?.getAttribute('aria-label')).toBe('关闭')
    expect(document.body.querySelector('[aria-label="Draft"]')).toBe(input)
    expect(input.value).toBe('Keep this draft')
  })
})

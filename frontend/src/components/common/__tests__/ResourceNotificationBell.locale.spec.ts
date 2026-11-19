import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import ResourceNotificationBell from '../ResourceNotificationBell.vue'

const state = vi.hoisted(() => ({ listNotifications: vi.fn(), push: vi.fn() }))
vi.mock('@/api/resourceCenter', () => ({ default: { listNotifications: state.listNotifications } }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: state.push }) }))

describe('ResourceNotificationBell date language', () => {
  it('updates a visible notification timestamp when the interface language changes', async () => {
    const createdAt = '2026-11-18T09:00:00Z'
    state.listNotifications.mockResolvedValue([{
      id: 1, post_id: 11, kind: 'reply', read: true,
      actor: { id: 5, username: 'Member', role: 'user' }, created_at: createdAt,
    }])
    const i18n = createI18n({
      legacy: false, locale: 'zh', messages: { zh: {}, en: {} },
      missingWarn: false, fallbackWarn: false,
    })
    const wrapper = mount(ResourceNotificationBell, {
      global: { plugins: [i18n], stubs: { Icon: true } },
    })
    await flushPromises()
    await wrapper.get('button').trigger('click')
    await flushPromises()
    const expected = (language: string) => new Intl.DateTimeFormat(language, {
      dateStyle: 'medium', timeStyle: 'short',
    }).format(new Date(createdAt))
    expect(wrapper.get('time').text()).toBe(expected('zh'))
    i18n.global.locale.value = 'en'
    await nextTick()
    expect(wrapper.get('time').text()).toBe(expected('en'))
    expect(state.push).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

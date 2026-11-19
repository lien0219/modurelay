import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import { describe, expect, it } from 'vitest'
import ResourceCommentItem from '../ResourceCommentItem.vue'
import type { ResourceComment } from '@/types'

describe('ResourceCommentItem date language', () => {
  it('keeps the comment timestamp in sync with the interface language', async () => {
    const i18n = createI18n({
      legacy: false,
      locale: 'zh',
      missingWarn: false,
      fallbackWarn: false,
      messages: { zh: {}, en: {} },
    })
    const comment: ResourceComment = {
      id: 31,
      post_id: 11,
      author: { id: 901, username: 'Member', role: 'user' },
      content: '<p>Discussion</p>',
      like_count: 0,
      liked: false,
      created_at: '2026-11-18T09:00:00Z',
    }
    const wrapper = mount(ResourceCommentItem, {
      props: { comment },
      global: { plugins: [i18n], stubs: { Icon: true, ResourceRichContent: true } },
    })
    const expected = (language: string) => new Intl.DateTimeFormat(language, {
      dateStyle: 'medium', timeStyle: 'short',
    }).format(new Date(comment.created_at))
    expect(wrapper.get('time').text()).toBe(expected('zh'))
    i18n.global.locale.value = 'en'
    await nextTick()
    expect(wrapper.get('time').text()).toBe(expected('en'))
    expect(wrapper.get('time').attributes('datetime')).toBe(comment.created_at)
    wrapper.unmount()
  })
})

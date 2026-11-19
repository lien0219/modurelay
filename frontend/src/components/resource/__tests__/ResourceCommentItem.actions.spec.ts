import { enableAutoUnmount, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach, describe, expect, it } from 'vitest'
import ResourceCommentItem from '../ResourceCommentItem.vue'
import type { ResourceComment } from '@/types'

enableAutoUnmount(afterEach)

const comment: ResourceComment = {
  id: 31, post_id: 11, author: { id: 901, username: 'Member', role: 'user' },
  content: '<p>Discussion</p>', like_count: 12, liked: false, created_at: '2026-11-18T09:00:00Z',
}

function render(canDelete = true, value = comment) {
  const i18n = createI18n({
    legacy: false, locale: 'en', missingWarn: false, fallbackWarn: false,
    messages: { en: { common: { delete: 'Delete' }, resourceCenter: {
      like: 'Like', liked: 'Liked', reply: 'Reply',
    }, admin: { resourceCenter: { deleteComment: 'Delete comment' } } } },
  })
  return mount(ResourceCommentItem, {
    props: { comment: value, canDelete },
    global: { plugins: [i18n], stubs: {
      Icon: { props: ['name'], template: '<svg :data-icon="name" />' },
      ResourceRichContent: true,
    } },
  })
}

describe('ResourceCommentItem actions', () => {
  it('uses a semantic thumb-up action and keeps the count and pressed state in sync', async () => {
    const wrapper = render()
    const like = wrapper.get('.forum-like-action')
    expect(like.element.tagName).toBe('BUTTON')
    expect(like.attributes('type')).toBe('button')
    expect(like.attributes('aria-label')).toBe('Like')
    expect(like.attributes('aria-pressed')).toBe('false')
    expect(like.get('svg').attributes('data-icon')).toBe('thumbsUp')
    expect(like.text()).toBe('12')
    await like.trigger('click')
    expect(wrapper.emitted('like')).toEqual([[comment]])

    await wrapper.setProps({ comment: { ...comment, liked: true, like_count: 13 } })
    expect(like.attributes('aria-label')).toBe('Liked')
    expect(like.attributes('aria-pressed')).toBe('true')
    expect(like.classes()).toContain('is-active')
    expect(like.text()).toBe('13')
  })

  it('places deletion after the conversation actions and preserves its event', async () => {
    const wrapper = render()
    expect(wrapper.find('.resource-comment__header .resource-comment__delete').exists()).toBe(false)
    const actions = wrapper.get('.resource-comment__actions')
    expect(actions.findAll('button').map(button => button.text())).toEqual(['12', 'Reply', 'Delete'])
    const deletion = actions.get('.resource-comment__delete')
    expect(deletion.attributes('title')).toBe('Delete comment')
    expect(deletion.attributes('aria-label')).toBe('Delete comment')
    await deletion.trigger('click')
    expect(wrapper.emitted('delete')).toEqual([[comment]])
    await actions.get('.resource-comment__reply').trigger('click')
    expect(wrapper.emitted('reply')).toEqual([[comment]])
  })

  it('keeps unavailable deletion hidden and hides every action for deleted comments', () => {
    const ordinary = render(false)
    expect(ordinary.find('.resource-comment__delete').exists()).toBe(false)
    expect(ordinary.find('.forum-like-action').exists()).toBe(true)
    const deleted = render(true, { ...comment, status: 'deleted' })
    expect(deleted.findAll('button')).toHaveLength(0)
  })
})

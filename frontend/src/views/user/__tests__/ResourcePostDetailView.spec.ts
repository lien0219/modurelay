import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import type { ResourceComment, ResourcePostDetail } from '@/types'
import ResourcePostDetailView from '../ResourcePostDetailView.vue'

const state = vi.hoisted(() => ({
  auth: { user: { id: 901 }, isAdmin: false },
  route: { params: { id: '11' } },
  api: {
    getPost: vi.fn(), listComments: vi.fn(), createComment: vi.fn(),
    togglePostLike: vi.fn(), toggleCommentLike: vi.fn(), deletePost: vi.fn(), deleteComment: vi.fn(),
  },
  admin: { getPost: vi.fn(), listComments: vi.fn(), deletePost: vi.fn(), deleteComment: vi.fn() },
  push: vi.fn(), replace: vi.fn(), showError: vi.fn(), showSuccess: vi.fn(),
}))

vi.mock('@/api/resourceCenter', () => ({ default: state.api }))
vi.mock('@/api/admin/resourceCenter', () => ({ default: state.admin }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => state.auth }))
vi.mock('@/stores/app', () => ({ useAppStore: () => state }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('vue-router', async () => {
  const { reactive } = await import('vue')
  state.route = reactive(state.route)
  return {
    ...await vi.importActual<typeof import('vue-router')>('vue-router'),
    useRoute: () => state.route,
    useRouter: () => ({ push: state.push, replace: state.replace }),
  }
})
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ locale: { value: 'en' }, t: (key: string, params?: Record<string, unknown>) => params ? key + ' ' + Object.values(params).join(' ') : key }),
}))

function comments(): ResourceComment[] {
  return [
    { id: 31, author: { id: 901, username: 'Current member', role: 'user' as const }, content: '<p>My <strong>comment</strong></p>' },
    { id: 32, author: { id: 902, username: 'Another member', role: 'user' as const }, content: '<p>Another response</p>' },
  ].map(comment => ({ ...comment, post_id: 11, like_count: 2, liked: false, created_at: '2026-11-18T09:00:00Z' }))
}

function detail(): ResourcePostDetail {
  return {
    post: {
      id: 11, title: 'Gateway setup guide',
      category: { id: 1, slug: 'general', name: 'General', description: 'General discussion' },
      author: { id: 901, username: 'Current member', role: 'user' },
      content: '<p>Complete <strong>setup instructions</strong></p>',
      view_count: 24, like_count: 3, comment_count: 20, liked: false,
      created_at: '2026-11-18T08:00:00Z', updated_at: '2026-11-18T08:00:00Z',
    },
    comments: comments(),
    comments_page: { page: 1, page_size: 10, total: 20, has_more: true },
  }
}

enableAutoUnmount(afterEach)

beforeEach(() => {
  vi.resetAllMocks()
  state.route.params.id = '11'
  state.auth.isAdmin = false
  state.auth.user.id = 901
  state.api.getPost.mockImplementation(async () => detail())
  state.admin.getPost.mockImplementation(async () => detail())
  for (const api of [state.api, state.admin]) {
    api.listComments.mockImplementation(async (_id: number, query: { page: number }) => ({ items: comments(), page: query.page, page_size: 10, total: 20, has_more: false }))
    api.deletePost.mockResolvedValue(undefined)
    api.deleteComment.mockResolvedValue(undefined)
  }
  state.api.createComment.mockResolvedValue(comments()[0])
  state.push.mockResolvedValue(undefined)
  state.replace.mockResolvedValue(undefined)
})

afterEach(() => {
  vi.restoreAllMocks()
})

async function render() {
  const wrapper = mount(ResourcePostDetailView, {
    attachTo: document.body,
    global: { stubs: { AppLayout: { template: '<div><slot /></div>' }, Icon: true, RouterLink: RouterLinkStub } },
  })
  await flushPromises()
  return wrapper
}

function commentItem(wrapper: Awaited<ReturnType<typeof render>>, author: string) {
  return wrapper.findAll('.resource-comment').find(comment => comment.text().includes(author))!
}

async function writeComment(wrapper: Awaited<ReturnType<typeof render>>, content: string) {
  const editor = wrapper.get('[contenteditable="true"]')
  editor.element.innerHTML = content
  await editor.trigger('input')
}

describe('ResourcePostDetailView interactions', () => {
  it.each([false, true])('reads post and comment pages using the correct endpoints for administrator=%s', async isAdmin => {
    state.auth.isAdmin = isAdmin
    const wrapper = await render()
    const api = isAdmin ? state.admin : state.api
    expect(api.getPost).toHaveBeenCalledWith(11)
    expect(isAdmin ? state.api.getPost : state.admin.getPost).not.toHaveBeenCalled()
    expect(wrapper.get('h1').text()).toBe('Gateway setup guide')
    expect(wrapper.get('.forum-article__body strong').text()).toBe('setup instructions')
    expect(wrapper.text()).toContain('Another response')
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/resource-center')).toBe(true)

    await wrapper.get('button[aria-label="pagination.next"]').trigger('click')
    await flushPromises()
    expect(api.listComments).toHaveBeenCalledWith(11, { page: 2, page_size: 10 })
    expect(isAdmin ? state.api.listComments : state.admin.listComments).not.toHaveBeenCalled()
  })

  it('redirects an invalid post route without requesting a post', async () => {
    state.route.params.id = 'invalid'
    await render()
    expect(state.replace).toHaveBeenCalledWith('/resource-center')
    expect(state.api.getPost).not.toHaveBeenCalled()
    expect(state.admin.getPost).not.toHaveBeenCalled()
  })

  it('uses the user like endpoints and updates post and comment counts', async () => {
    state.auth.isAdmin = true
    state.api.togglePostLike.mockResolvedValueOnce({ liked: true }).mockResolvedValueOnce({ liked: false })
    state.api.toggleCommentLike.mockResolvedValue({ liked: true })
    const wrapper = await render()
    const likePost = wrapper.get('.forum-article__footer button')
    expect(likePost.text()).toContain('3 resourceCenter.likes')
    expect(likePost.attributes('aria-pressed')).toBe('false')
    await likePost.trigger('click')
    await flushPromises()
    expect(state.api.togglePostLike).toHaveBeenCalledWith(11)
    expect(likePost.text()).toContain('4 resourceCenter.likes')
    expect(likePost.attributes('aria-pressed')).toBe('true')
    await likePost.trigger('click')
    await flushPromises()
    expect(likePost.text()).toContain('3 resourceCenter.likes')
    expect(likePost.attributes('aria-pressed')).toBe('false')

    const comment = commentItem(wrapper, 'Another member')
    const likeComment = comment.get('.resource-comment__actions button')
    await likeComment.trigger('click')
    await flushPromises()
    expect(state.api.toggleCommentLike).toHaveBeenCalledWith(32)
    expect(likeComment.text()).toBe('3')
  })

  it('submits the original rich-text comment without a parent and loads the new last page', async () => {
    const wrapper = await render()
    const submit = wrapper.findAll('button').find(button => button.text() === 'resourceCenter.submitComment')!
    expect(submit.attributes('disabled')).toBeDefined()
    await writeComment(wrapper, '<p>Useful <strong>follow-up</strong></p>')
    expect(submit.attributes('disabled')).toBeUndefined()
    await submit.trigger('click')
    await flushPromises()

    expect(state.api.createComment).toHaveBeenCalledWith(11, { parent_id: undefined, content: '<p>Useful <strong>follow-up</strong></p>' })
    expect(state.api.listComments).toHaveBeenCalledWith(11, { page: 3, page_size: 10 })
    expect(state.showSuccess).toHaveBeenCalledWith('resourceCenter.commentPublished')
    expect(wrapper.get('[contenteditable="true"]').text()).toBe('')
    expect(submit.attributes('disabled')).toBeDefined()
  })

  it.each([false, true])('preserves the selected reply target, with reply cancelled=%s', async cancelReply => {
    const wrapper = await render()
    const target = commentItem(wrapper, 'Another member')
    await target.findAll('button').find(button => button.text() === 'resourceCenter.reply')!.trigger('click')
    expect(wrapper.get('.forum-replying').text()).toContain('resourceCenter.replyTo Another member')
    await writeComment(wrapper, '<p>Reply content</p>')
    if (cancelReply) await wrapper.findAll('button').find(button => button.text() === 'resourceCenter.cancelReply')!.trigger('click')
    await wrapper.findAll('button').find(button => button.text() === 'resourceCenter.submitComment')!.trigger('click')
    await flushPromises()

    expect(state.api.createComment).toHaveBeenCalledWith(11, { parent_id: cancelReply ? undefined : 32, content: '<p>Reply content</p>' })
    expect(wrapper.find('.forum-replying').exists()).toBe(false)
  })

  it('retains an unpublished reply after a rejected comment and translates moderation errors', async () => {
    state.api.createComment.mockRejectedValue({ code: 'RESOURCE_CONTENT_BLOCKED' })
    const wrapper = await render()
    await commentItem(wrapper, 'Another member').findAll('button').find(button => button.text() === 'resourceCenter.reply')!.trigger('click')
    await writeComment(wrapper, '<p>Unpublished reply</p>')
    await wrapper.findAll('button').find(button => button.text() === 'resourceCenter.submitComment')!.trigger('click')
    await flushPromises()

    expect(state.showError).toHaveBeenCalledWith('resourceCenter.blockedContent')
    expect(wrapper.get('[contenteditable="true"]').text()).toBe('Unpublished reply')
    expect(wrapper.get('.forum-replying').text()).toContain('Another member')
    expect(state.api.listComments).not.toHaveBeenCalled()
    expect(state.showSuccess).not.toHaveBeenCalled()
  })

  it.each([false, true])('preserves comment deletion permissions and endpoint for administrator=%s', async isAdmin => {
    state.auth.isAdmin = isAdmin
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const initialDetail = detail()
    initialDetail.comments_page.page = 2
    state.api.getPost.mockResolvedValue(initialDetail)
    state.admin.getPost.mockResolvedValue(initialDetail)
    const wrapper = await render()
    expect(commentItem(wrapper, 'Current member').find('button[title="admin.resourceCenter.deleteComment"]').exists()).toBe(true)
    expect(commentItem(wrapper, 'Another member').find('button[title="admin.resourceCenter.deleteComment"]').exists()).toBe(isAdmin)
    const target = commentItem(wrapper, isAdmin ? 'Another member' : 'Current member')
    await target.get('button[title="admin.resourceCenter.deleteComment"]').trigger('click')
    await flushPromises()
    const api = isAdmin ? state.admin : state.api
    expect(api.deleteComment).toHaveBeenCalledWith(isAdmin ? 32 : 31)
    expect(isAdmin ? state.api.deleteComment : state.admin.deleteComment).not.toHaveBeenCalled()
    expect(api.listComments).toHaveBeenCalledWith(11, { page: 2, page_size: 10 })
  })

  it.each([false, true])('deletes an owned post through the correct endpoint for administrator=%s', async isAdmin => {
    state.auth.isAdmin = isAdmin
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const wrapper = await render()
    await wrapper.get('button[title="admin.resourceCenter.deletePost"]').trigger('click')
    await flushPromises()
    expect(isAdmin ? state.admin.deletePost : state.api.deletePost).toHaveBeenCalledWith(11)
    expect(isAdmin ? state.api.deletePost : state.admin.deletePost).not.toHaveBeenCalled()
    expect(state.push).toHaveBeenCalledWith('/resource-center')
  })

  it('hides deletion for another member and hides actions and composer on deleted content', async () => {
    state.auth.user.id = 999
    const wrapper = await render()
    expect(wrapper.find('button[title="admin.resourceCenter.deletePost"]').exists()).toBe(false)
    expect(wrapper.findAll('button[title="admin.resourceCenter.deleteComment"]')).toHaveLength(0)
    const deleted = detail()
    deleted.post.status = 'deleted'
    deleted.comments = comments().map(comment => ({ ...comment, status: 'deleted' }))
    state.api.getPost.mockResolvedValue(deleted)
    state.route.params.id = '12'
    await flushPromises()
    expect(state.api.getPost).toHaveBeenLastCalledWith(12)
    expect(wrapper.find('.forum-article__footer button').exists()).toBe(false)
    expect(wrapper.find('[contenteditable="true"]').exists()).toBe(false)
    expect(wrapper.findAll('.resource-comment button')).toHaveLength(0)
    expect(wrapper.text()).toContain('resourceCenter.deleted')
  })

  it('collapses and restores discussion without fetching again or losing its unsent draft', async () => {
    const wrapper = await render()
    await writeComment(wrapper, '<p>Draft comment</p>')
    await wrapper.findAll('button').find(button => button.text() === 'resourceCenter.collapseComments')!.trigger('click')
    expect(wrapper.find('.resource-comment').exists()).toBe(false)
    expect(wrapper.find('[contenteditable="true"]').exists()).toBe(false)
    await wrapper.findAll('button').find(button => button.text() === 'resourceCenter.expandComments')!.trigger('click')
    await flushPromises()
    expect(wrapper.get('[contenteditable="true"]').text()).toBe('Draft comment')
    expect(wrapper.findAll('.resource-comment')).toHaveLength(2)
    expect(state.api.listComments).not.toHaveBeenCalled()
    expect(state.api.getPost).toHaveBeenCalledOnce()
  })
})

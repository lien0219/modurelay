import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import type { ResourceCategory, ResourceNotification, ResourcePost } from '@/types'
import ResourceCenterView from '../ResourceCenterView.vue'

const state = vi.hoisted(() => ({
  auth: { user: { id: 901 }, isAdmin: false },
  api: {
    listCategories: vi.fn(), listPosts: vi.fn(), listNotifications: vi.fn(),
    togglePostLike: vi.fn(), deletePost: vi.fn(), createPost: vi.fn(),
    markNotificationRead: vi.fn(), markAllNotificationsRead: vi.fn(),
  },
  adminDeletePost: vi.fn(), push: vi.fn(), showError: vi.fn(), showSuccess: vi.fn(),
}))

vi.mock('@/api/resourceCenter', () => ({ default: state.api }))
vi.mock('@/api/admin/resourceCenter', () => ({ default: { deletePost: state.adminDeletePost } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => state.auth }))
vi.mock('@/stores/app', () => ({ useAppStore: () => state }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('vue-router', async () => ({
  ...await vi.importActual<typeof import('vue-router')>('vue-router'),
  useRouter: () => ({ push: state.push }),
}))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ locale: { value: 'en' }, t: (key: string, params?: Record<string, unknown>) => params ? key + ' ' + Object.values(params).join(' ') : key }),
}))

const categories: ResourceCategory[] = [
  { id: 1, slug: 'general', name: 'General', description: 'General discussion' },
  { id: 2, slug: 'research', name: 'Research', description: 'Research notes' },
]

function posts(): ResourcePost[] {
  return [
    { id: 11, title: 'My integration notes', author: { id: 901, username: 'Current member', role: 'user' as const } },
    { id: 12, title: 'Community question', author: { id: 902, username: 'Another member', role: 'user' as const } },
    { id: 13, title: 'Official announcement', author: { id: 903, username: 'Platform team', role: 'admin' as const } },
  ].map(post => ({
    ...post, category: { ...categories[0] }, content: '<p>Useful <strong>formatted</strong> content</p>',
    view_count: 24, like_count: 2, comment_count: 3, liked: false,
    created_at: '2026-11-18T08:00:00Z', updated_at: '2026-11-18T08:00:00Z',
  }))
}

const notifications: ResourceNotification[] = [
  { id: 21, post_id: 11, comment_id: 31, kind: 'reply', actor: { id: 902, username: 'Reviewer', role: 'user' }, read: false, created_at: '2026-11-18T09:00:00Z' },
  { id: 22, post_id: 12, kind: 'comment', actor: { id: 903, username: 'Maintainer', role: 'admin' }, read: false, created_at: '2026-11-18T10:00:00Z' },
  { id: 23, post_id: 13, kind: 'comment', actor: { id: 904, username: 'Previous reader', role: 'user' }, read: true, created_at: '2026-11-18T07:00:00Z' },
]

enableAutoUnmount(afterEach)

beforeEach(() => {
  vi.resetAllMocks()
  state.auth.isAdmin = false
  state.auth.user.id = 901
  state.api.listCategories.mockResolvedValue(categories)
  state.api.listPosts.mockImplementation(async (query: { page: number }) => ({ items: posts(), page: query.page, page_size: 10, total: 25, has_more: query.page < 3 }))
  state.api.listNotifications.mockResolvedValue(notifications.map(item => ({ ...item })))
  state.api.deletePost.mockResolvedValue(undefined)
  state.adminDeletePost.mockResolvedValue(undefined)
  state.api.markNotificationRead.mockResolvedValue(undefined)
  state.api.markAllNotificationsRead.mockResolvedValue(undefined)
  state.push.mockResolvedValue(undefined)
})

afterEach(() => {
  vi.restoreAllMocks()
})

async function render() {
  const wrapper = mount(ResourceCenterView, {
    attachTo: document.body,
    global: { stubs: { AppLayout: { template: '<div><slot /></div>' }, Icon: true, RouterLink: RouterLinkStub } },
  })
  await flushPromises()
  return wrapper
}

function postCard(wrapper: Awaited<ReturnType<typeof render>>, title: string) {
  return wrapper.findAll('article').find(article => article.text().includes(title))!
}

describe('ResourceCenterView interactions', () => {
  it('renders server-provided post titles, authors, category, counts and original detail routes', async () => {
    const wrapper = await render()
    expect(state.api.listPosts).toHaveBeenCalledWith({ category_id: undefined, q: undefined, sort: 'latest', page: 1, page_size: 10 })
    for (const post of posts()) {
      const card = postCard(wrapper, post.title)
      expect(card.text()).toContain(post.author.username)
      expect(card.text()).toContain('General')
      expect(card.text()).toContain('3 resourceCenter.comments')
      const actions = card.get('.forum-post__actions')
      const likeButton = actions.get('button[aria-label="resourceCenter.like"]')
      expect(likeButton.classes()).toContain('forum-like-action')
      expect(likeButton.find('icon-stub').attributes('name')).toBe('thumbsUp')
      expect(likeButton.text()).toBe('2')
      expect(card.get('.forum-post__main').element.children).toHaveLength(1)
      expect(card.get('.forum-post__footer .forum-post__actions').element.parentElement).toBe(card.get('.forum-post__footer').element)
      expect(card.text()).toContain('24 resourceCenter.views')
    }
    expect(postCard(wrapper, 'Official announcement').text()).toContain('resourceCenter.official')
    const ownPost = postCard(wrapper, 'My integration notes')
    expect(ownPost.get('button[title="admin.resourceCenter.deletePost"]').text()).toContain('common.delete')
    const destinations = wrapper.findAllComponents(RouterLinkStub).map(link => link.props('to'))
    for (const id of [11, 12, 13]) expect(destinations).toContain('/resource-center/posts/' + id)
  })

  it('preserves trimmed search, category and sort when paging, then resets to page one when a filter changes', async () => {
    const wrapper = await render()
    await wrapper.get('input[type="search"]').setValue('  gateway routing  ')
    await wrapper.get('input[type="search"]').trigger('keyup.enter')
    await flushPromises()
    expect(state.api.listPosts).toHaveBeenLastCalledWith({ category_id: undefined, q: 'gateway routing', sort: 'latest', page: 1, page_size: 10 })

    await wrapper.findAll('nav[aria-label="resourceCenter.categories"] button').find(button => button.text() === 'Research')!.trigger('click')
    await flushPromises()
    expect(state.api.listPosts).toHaveBeenLastCalledWith({ category_id: 2, q: 'gateway routing', sort: 'latest', page: 1, page_size: 10 })

    await wrapper.get('button[aria-label="resourceCenter.sortLabel"]').trigger('click')
    await flushPromises()
    const popular = Array.from(document.querySelectorAll<HTMLElement>('[role="option"]')).find(option => option.textContent?.trim() === 'resourceCenter.popular')!
    popular.click()
    await flushPromises()
    expect(state.api.listPosts).toHaveBeenLastCalledWith({ category_id: 2, q: 'gateway routing', sort: 'popular', page: 1, page_size: 10 })

    await wrapper.get('button[aria-label="pagination.next"]').trigger('click')
    await flushPromises()
    expect(state.api.listPosts).toHaveBeenLastCalledWith({ category_id: 2, q: 'gateway routing', sort: 'popular', page: 2, page_size: 10 })
    await wrapper.findAll('nav[aria-label="resourceCenter.categories"] button').find(button => button.text() === 'resourceCenter.allCategories')!.trigger('click')
    await flushPromises()
    expect(state.api.listPosts).toHaveBeenLastCalledWith({ category_id: undefined, q: 'gateway routing', sort: 'popular', page: 1, page_size: 10 })
  })

  it('keeps linked content readable in the preview without nesting author-provided links inside the detail link', async () => {
    const linkedPost = posts()[0]
    linkedPost.content = '<p>Use <a href="https://docs.example.com/setup">setup documentation</a> for <code>relay()</code></p><script>unsafe()</script>'
    state.api.listPosts.mockResolvedValue({ items: [linkedPost], page: 1, page_size: 10, total: 1, has_more: false })
    const wrapper = await render()
    const card = postCard(wrapper, linkedPost.title)
    expect(card.text()).toContain('Use setup documentation for relay()')
    expect(card.get('.forum-post__content').element.tagName).toBe('A')
    expect(card.findAll('a')).toHaveLength(1)
    expect(card.find('a a').exists()).toBe(false)
    expect(card.find('script').exists()).toBe(false)
    expect(card.text()).not.toContain('unsafe()')
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/resource-center/posts/11')).toBe(true)
  })

  it('lets Escape close the teleported category menu before closing the composer and retains the draft', async () => {
    const wrapper = await render()
    const publishTrigger = wrapper.findAll('button').find(button => button.text() === 'resourceCenter.newPost')!
    await publishTrigger.trigger('click')
    await flushPromises()
    const title = wrapper.get<HTMLInputElement>('.forum-composer input')
    await title.setValue('Draft that must remain')
    const editor = wrapper.get('[contenteditable="true"]')
    editor.element.innerHTML = '<p>Keep this draft response</p>'
    await editor.trigger('input')
    const categoryTrigger = wrapper.get<HTMLButtonElement>('.forum-composer button[aria-label="resourceCenter.categories"]')
    await categoryTrigger.trigger('click')
    await flushPromises()
    const menu = document.getElementById(categoryTrigger.attributes('aria-controls'))!
    expect(menu.getAttribute('role')).toBe('listbox')
    expect(wrapper.get('.forum-composer').element.contains(menu)).toBe(false)
    expect(document.activeElement).toBe(menu)

    menu.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()
    expect(wrapper.find('.forum-composer').exists()).toBe(true)
    expect(categoryTrigger.attributes('aria-expanded')).toBe('false')
    await vi.waitFor(() => expect(document.getElementById(menu.id)).toBeNull())
    expect(document.activeElement).toBe(categoryTrigger.element)
    expect(title.element.value).toBe('Draft that must remain')
    expect(editor.text()).toBe('Keep this draft response')
    expect(state.api.createPost).not.toHaveBeenCalled()

    categoryTrigger.element.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()
    expect(wrapper.find('.forum-composer').exists()).toBe(false)
    expect(document.activeElement).toBe(publishTrigger.element)
    await publishTrigger.trigger('click')
    await flushPromises()
    expect(wrapper.get<HTMLInputElement>('.forum-composer input').element.value).toBe('Draft that must remain')
    expect(wrapper.get('[contenteditable="true"]').text()).toBe('Keep this draft response')
  })

  it.each([false, true])('lets the teleported category menu close before native form traversal with Shift=%s', async shiftKey => {
    const wrapper = await render()
    await wrapper.findAll('button').find(button => button.text() === 'resourceCenter.newPost')!.trigger('click')
    await flushPromises()
    await wrapper.get('.forum-composer input').setValue('Unsubmitted draft')
    const categoryTrigger = wrapper.get<HTMLButtonElement>('.forum-composer button[aria-label="resourceCenter.categories"]')
    await categoryTrigger.trigger('click')
    await flushPromises()
    const menu = document.getElementById(categoryTrigger.attributes('aria-controls'))!
    expect(document.activeElement).toBe(menu)

    const event = new KeyboardEvent('keydown', { key: 'Tab', shiftKey, bubbles: true, cancelable: true })
    menu.dispatchEvent(event)
    await flushPromises()
    expect(wrapper.find('.forum-composer').exists()).toBe(true)
    expect(categoryTrigger.attributes('aria-expanded')).toBe('false')
    // jsdom does not perform native Tab traversal. The restored field origin
    // and unprevented default let browsers advance within the form normally.
    expect(event.defaultPrevented).toBe(false)
    await vi.waitFor(() => expect(document.getElementById(menu.id)).toBeNull())
    expect(document.activeElement).toBe(categoryTrigger.element)
    expect(wrapper.get<HTMLInputElement>('.forum-composer input').element.value).toBe('Unsubmitted draft')
    expect(state.api.createPost).not.toHaveBeenCalled()
  })

  it('updates the liked action and displayed count from like and unlike responses', async () => {
    state.api.togglePostLike.mockResolvedValueOnce({ liked: true }).mockResolvedValueOnce({ liked: false })
    const wrapper = await render()
    const card = postCard(wrapper, 'Community question')
    await card.get('.forum-like-action[aria-label="resourceCenter.like"]').trigger('click')
    await flushPromises()
    expect(state.api.togglePostLike).toHaveBeenCalledWith(12)
    expect(card.find('button[aria-label="resourceCenter.liked"]').exists()).toBe(true)
    expect(card.get('button[aria-label="resourceCenter.liked"]').text()).toBe('3')
    await card.get('.forum-like-action[aria-label="resourceCenter.liked"]').trigger('click')
    await flushPromises()
    expect(card.get('button[aria-label="resourceCenter.like"]').text()).toBe('2')
    expect(card.find('button[aria-label="resourceCenter.like"]').exists()).toBe(true)
  })

  it('clears an empty search through the visible reset action and reloads the unfiltered posts', async () => {
    state.api.listPosts.mockImplementation(async (query: { q?: string; page: number }) => ({
      items: query.q ? [] : posts(), page: query.page, page_size: 10, total: query.q ? 0 : 25, has_more: !query.q,
    }))
    const wrapper = await render()
    await wrapper.get('input[type="search"]').setValue('missing topic')
    await wrapper.get('input[type="search"]').trigger('keyup.enter')
    await flushPromises()
    expect(wrapper.text()).toContain('resourceCenter.noResultsTitle')
    await wrapper.findAll('button').find(button => button.text() === 'resourceCenter.clearFilters')!.trigger('click')
    await flushPromises()
    expect(state.api.listPosts).toHaveBeenLastCalledWith({ category_id: undefined, q: undefined, sort: 'latest', page: 1, page_size: 10 })
    expect(wrapper.get<HTMLInputElement>('input[type="search"]').element.value).toBe('')
    expect(wrapper.text()).toContain('Community question')
  })

  it.each([false, true])('preserves ownership visibility and the deletion endpoint for administrator=%s', async isAdmin => {
    state.auth.isAdmin = isAdmin
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const wrapper = await render()
    for (const post of posts()) {
      expect(postCard(wrapper, post.title).find('button[title="admin.resourceCenter.deletePost"]').exists()).toBe(isAdmin || post.author.id === 901)
    }
    const title = isAdmin ? 'Community question' : 'My integration notes'
    await postCard(wrapper, title).get('button[title="admin.resourceCenter.deletePost"]').trigger('click')
    await flushPromises()
    expect(isAdmin ? state.adminDeletePost : state.api.deletePost).toHaveBeenCalledWith(isAdmin ? 12 : 11)
    expect(isAdmin ? state.api.deletePost : state.adminDeletePost).not.toHaveBeenCalled()
    expect(state.api.listPosts).toHaveBeenCalledTimes(2)
    expect(state.showSuccess).toHaveBeenCalledWith('common.deleted')
  })

  it('does not delete or reload posts when confirmation is cancelled', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(false)
    const wrapper = await render()
    await postCard(wrapper, 'My integration notes').get('button[title="admin.resourceCenter.deletePost"]').trigger('click')
    await flushPromises()
    expect(state.api.deletePost).not.toHaveBeenCalled()
    expect(state.adminDeletePost).not.toHaveBeenCalled()
    expect(state.api.listPosts).toHaveBeenCalledOnce()
  })

  it.each([
    { actor: 'Reviewer', id: 21, postId: 11, unread: true },
    { actor: 'Previous reader', id: 23, postId: 13, unread: false },
  ])('opens the notification for $actor and marks only an unread notification', async ({ actor, id, postId, unread }) => {
    const wrapper = await render()
    await wrapper.get('.forum-side-activity').trigger('click')
    const notification = wrapper.findAll('button').find(button => button.text().includes(actor))!
    await notification.trigger('click')
    await flushPromises()
    if (unread) expect(state.api.markNotificationRead).toHaveBeenCalledWith(id)
    else expect(state.api.markNotificationRead).not.toHaveBeenCalled()
    expect(state.push).toHaveBeenCalledWith('/resource-center/posts/' + postId)
    expect(wrapper.find('.forum-notifications').exists()).toBe(false)
  })

  it('marks all notifications read and disables the bulk action once none remain unread', async () => {
    const wrapper = await render()
    await wrapper.get('.forum-side-activity').trigger('click')
    const markAll = wrapper.findAll('button').find(button => button.text() === 'resourceCenter.markAllRead')!
    expect(markAll.attributes('disabled')).toBeUndefined()
    await markAll.trigger('click')
    await flushPromises()
    expect(state.api.markAllNotificationsRead).toHaveBeenCalledOnce()
    expect(markAll.attributes('disabled')).toBeDefined()
    expect(state.push).not.toHaveBeenCalled()
  })
})

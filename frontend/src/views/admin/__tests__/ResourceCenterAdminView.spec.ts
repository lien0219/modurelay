import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ResourceCenterAdminView from '../ResourceCenterAdminView.vue'

const { api, showError, showSuccess } = vi.hoisted(() => ({
  api: {
    getConfig: vi.fn(), updateConfig: vi.fn(), listPosts: vi.fn(), listAllComments: vi.fn(),
    deletePost: vi.fn(), deleteComment: vi.fn(), batchDeletePosts: vi.fn(), batchDeleteComments: vi.fn(),
  },
  showError: vi.fn(), showSuccess: vi.fn(),
}))

vi.mock('@/api/admin/resourceCenter', () => ({ default: api }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ locale: { value: 'en' }, t: (key: string) => key }) }
})

const config = { enabled: true, forbid_urls: false, banned_words: ['existing'] }
const page = { page: 1, page_size: 10, total: 2, has_more: false }
const post = {
  id: 11, title: 'A long readable post title', status: 'published',
  category: { name: 'Development' }, author: { username: 'author', role: 'admin' },
  created_at: '2026-11-17T08:00:00Z',
}
const comment = {
  id: 21, post_id: 11, post_title: post.title, status: 'published', content: 'Full comment content',
  author: { username: 'member', role: 'user' }, created_at: '2026-11-17T08:00:00Z',
}

function mountView() {
  return mount(ResourceCenterAdminView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        RouterLink: RouterLinkStub,
        Icon: true,
        ResourceRichContent: { props: ['content'], template: '<div>{{ content }}</div>' },
        Pagination: true,
      },
    },
  })
}

describe('ResourceCenterAdminView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.getConfig.mockResolvedValue(config)
    api.updateConfig.mockImplementation(async value => value)
    api.listPosts.mockResolvedValue({ ...page, items: [post, { ...post, id: 12, title: 'Deleted post', status: 'deleted' }] })
    api.listAllComments.mockResolvedValue({ ...page, items: [comment, { ...comment, id: 22, status: 'deleted' }] })
    api.batchDeletePosts.mockResolvedValue({ deleted: 1 })
    api.batchDeleteComments.mockResolvedValue({ deleted: 1 })
  })

  it('retains setting values and saves the complete configuration from the reorganized form', async () => {
    const wrapper = mountView()
    await flushPromises()
    const settings = wrapper.get('form.resource-settings')
    const toggles = settings.findAll('input[type="checkbox"]')
    expect((toggles[0].element as HTMLInputElement).checked).toBe(true)
    expect((toggles[1].element as HTMLInputElement).checked).toBe(false)
    await toggles[0].setValue(false)
    await toggles[1].setValue(true)
    await settings.get('textarea').setValue('existing\n new rule \n\n')
    await settings.trigger('submit')
    await flushPromises()
    expect(api.updateConfig).toHaveBeenCalledWith({ enabled: false, forbid_urls: true, banned_words: ['existing', 'new rule'] })
    expect(showSuccess).toHaveBeenCalledWith('admin.resourceCenter.saved')
    expect(wrapper.findAll('.resource-moderation')).toHaveLength(2)
    expect(wrapper.text()).toContain('Full comment content')
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/resource-center/posts/11')).toBe(true)
  })

  it('keeps post and comment filter values independent with the original date boundaries', async () => {
    const wrapper = mountView()
    await flushPromises()
    const sections = wrapper.findAll('.resource-moderation')
    await sections[0].get('input[type="search"]').setValue(' post filter ')
    const dates = sections[0].findAll('input[type="date"]')
    await dates[0].setValue('2026-11-15')
    await dates[1].setValue('2026-11-17')
    await sections[0].get('.resource-moderation-search').trigger('click')
    await flushPromises()
    expect(api.listPosts).toHaveBeenLastCalledWith({
      q: 'post filter', sort: 'latest', page: 1, page_size: 10,
      start_at: new Date('2026-11-15T00:00:00').toISOString(),
      end_at: new Date('2026-11-18T00:00:00').toISOString(),
    })
    await sections[1].get('input[type="search"]').setValue('comment filter')
    await sections[1].get('input[type="search"]').trigger('keyup.enter')
    await flushPromises()
    expect(api.listAllComments).toHaveBeenLastCalledWith({ q: 'comment filter', page: 1, page_size: 10 })
    expect((sections[0].get('input[type="search"]').element as HTMLInputElement).value).toBe(' post filter ')
  })

  it('selects only actionable rows and keeps separate batch deletion actions for both sections', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const wrapper = mountView()
    await flushPromises()
    const sections = wrapper.findAll('.resource-moderation')
    for (const section of sections) {
      expect(section.findAll('article input[type="checkbox"]')).toHaveLength(1)
      await section.get('.resource-moderation-select-page input').setValue(true)
      expect(section.get('.resource-moderation-batch').text()).toContain('(1)')
      await section.get('.resource-moderation-batch').trigger('click')
      await flushPromises()
    }
    expect(api.batchDeletePosts).toHaveBeenCalledWith([11])
    expect(api.batchDeleteComments).toHaveBeenCalledWith([21])
    expect(showError).not.toHaveBeenCalled()
    vi.restoreAllMocks()
  })

  it('exposes loading state and renders both empty moderation sections without hiding filters', async () => {
    let resolvePosts!: (value: unknown) => void
    api.listPosts.mockReturnValue(new Promise(resolve => { resolvePosts = resolve }))
    api.listAllComments.mockResolvedValue({ ...page, total: 0, items: [] })
    const wrapper = mountView()
    await flushPromises()
    const sections = wrapper.findAll('.resource-moderation')
    expect(sections[0].attributes('aria-busy')).toBe('true')
    expect(sections[0].get('[role="status"]').text()).toContain('common.loading')
    expect(sections[1].get('[role="status"]').text()).toBe('admin.resourceCenter.noResults')
    resolvePosts({ ...page, total: 0, items: [] })
    await flushPromises()
    expect(sections[0].attributes('aria-busy')).toBe('false')
    expect(sections[0].get('[role="status"]').text()).toBe('admin.resourceCenter.noResults')
    expect(wrapper.findAll('input[type="search"]')).toHaveLength(2)
  })
})

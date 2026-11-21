import { beforeEach, describe, expect, it, vi } from 'vitest'

const request = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  patch: vi.fn(),
}))

vi.mock('../client', () => ({ apiClient: request }))

describe('admin tickets API', () => {
  beforeEach(() => vi.clearAllMocks())

  it('lists tickets with supported queue filters and pagination', async () => {
    request.get.mockResolvedValue({ data: { items: [], total: 0, page: 2, page_size: 20 } })
    const api = (await import('../admin/tickets')).default

    await api.list({ page: 2, page_size: 20, status: 'pending_admin', category: 'billing', priority: 'high', q: 'member' })

    expect(request.get).toHaveBeenCalledWith('/admin/tickets', {
      params: { page: 2, page_size: 20, status: 'pending_admin', category: 'billing', priority: 'high', q: 'member' },
    })
  })

  it('loads ticket detail and posts admin replies to the ticket conversation', async () => {
    const detail = { data: { id: 17, user_id: 9, subject: 'Question', status: 'open', priority: 'normal', category: 'technical', created_at: '', updated_at: '', messages: [] } }
    request.get.mockResolvedValue(detail)
    request.post.mockResolvedValue(detail)
    const api = (await import('../admin/tickets')).default

    expect(await api.detail(17)).toEqual(detail.data)
    expect(await api.reply(17, 'Please retry the request.')).toEqual(detail.data)

    expect(request.get).toHaveBeenCalledWith('/admin/tickets/17')
    expect(request.post).toHaveBeenCalledWith('/admin/tickets/17/messages', { content: 'Please retry the request.' })
  })

  it('updates status and priority without changing unrelated ticket fields', async () => {
    request.patch.mockResolvedValue({ data: { id: 17, user_id: 9, subject: 'Question', status: 'pending_user', priority: 'normal', category: 'technical', created_at: '', updated_at: '', messages: [] } })
    const api = (await import('../admin/tickets')).default

    await api.update(17, { status: 'pending_user', priority: 'normal' })

    expect(request.patch).toHaveBeenCalledWith('/admin/tickets/17/status', {
      status: 'pending_user',
      priority: 'normal',
    })
  })

  it('loads private admin ticket attachments as authenticated blobs', async () => {
    request.get.mockResolvedValue({ data: new Blob(['image']) })
    const api = (await import('../admin/tickets')).default

    await api.attachment(17, 8)

    expect(request.get).toHaveBeenCalledWith('/admin/tickets/17/attachments/8', { responseType: 'blob' })
  })
})

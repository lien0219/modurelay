import { beforeEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import { ticketsAPI } from '@/api/tickets'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn(), post: vi.fn() } }))

describe('ticketsAPI', () => {
  beforeEach(() => vi.clearAllMocks())

  it('uses the authenticated user ticket endpoints and preserves filters', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({ data: { items: [], total: 0, page: 2, page_size: 10 } } as never)
    await ticketsAPI.list({ page: 2, page_size: 10, status: 'pending_user', q: 'billing' })

    expect(apiClient.get).toHaveBeenCalledWith('/user/tickets', {
      params: { page: 2, page_size: 10, status: 'pending_user', q: 'billing' },
    })
  })

  it('sends ticket creation and conversation actions to their scoped endpoints', async () => {
    vi.mocked(apiClient.post).mockResolvedValue({ data: {} } as never)
    const request = { subject: 'Need help', category: 'technical' as const, priority: 'normal' as const, content: 'Details' }
    await ticketsAPI.create(request)
    await ticketsAPI.reply(9, 'More details')
    await ticketsAPI.close(9)

    expect(apiClient.post).toHaveBeenNthCalledWith(1, '/user/tickets', request)
    expect(apiClient.post).toHaveBeenNthCalledWith(2, '/user/tickets/9/messages', { content: 'More details' })
    expect(apiClient.post).toHaveBeenNthCalledWith(3, '/user/tickets/9/close')
  })

  it('uploads optional attachments as multipart while keeping JSON creation unchanged', async () => {
    vi.mocked(apiClient.post).mockResolvedValue({ data: {} } as never)
    const data = new FormData()
    data.append('subject', 'Need help')
    data.append('category', 'technical')
    data.append('priority', 'normal')
    data.append('content', 'Details')
    const file = new File(['image'], 'screen.png', { type: 'image/png' })
    data.append('attachments', file)

    await ticketsAPI.create(data)

    expect(apiClient.post).toHaveBeenCalledWith('/user/tickets', data, {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
  })

  it('loads a private attachment through the authenticated blob endpoint', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({ data: new Blob(['image']) } as never)

    await ticketsAPI.attachment(21, 4)

    expect(apiClient.get).toHaveBeenCalledWith('/user/tickets/21/attachments/4', { responseType: 'blob' })
  })
})

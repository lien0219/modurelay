import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { InternalAxiosRequestConfig } from 'axios'
import { apiClient } from '@/api/client'
import { ticketsAPI } from '@/api/tickets'

vi.mock('@/i18n', () => ({ getLocale: () => 'zh-CN' }))

const originalAdapter = apiClient.defaults.adapter
const adapter = vi.fn(async (config: InternalAxiosRequestConfig) => ({
  data: { code: 0, data: {} },
  status: 201,
  statusText: 'Created',
  headers: {},
  config,
}))

describe('ticket upload request serialization', () => {
  beforeEach(() => {
    adapter.mockClear()
    apiClient.defaults.adapter = adapter
  })

  afterEach(() => {
    apiClient.defaults.adapter = originalAdapter
  })

  it('preserves image files through the real client instead of serializing them as JSON', async () => {
    const data = new FormData()
    data.append('subject', 'Missing screenshot')
    data.append('category', 'technical')
    data.append('priority', 'normal')
    data.append('content', 'Please check both images')
    const firstImage = new File(['first-image'], 'first.png', { type: 'image/png' })
    const secondImage = new File(['second-image'], 'second.webp', { type: 'image/webp' })
    data.append('attachments', firstImage)
    data.append('attachments', secondImage)

    await ticketsAPI.create(data)

    const request = adapter.mock.calls[0][0]
    expect(request.url).toBe('/user/tickets')
    expect(request.headers.getContentType()).toBe('multipart/form-data')
    expect(request.data).toBeInstanceOf(FormData)
    expect((request.data as FormData).get('content')).toBe('Please check both images')
    expect((request.data as FormData).getAll('attachments')).toEqual([firstImage, secondImage])
  })

  it('keeps text-only ticket creation as JSON', async () => {
    await ticketsAPI.create({
      subject: 'Text only',
      category: 'technical',
      priority: 'normal',
      content: 'No attachments',
    })

    const request = adapter.mock.calls[0][0]
    expect(request.headers.getContentType()).toBe('application/json')
    expect(JSON.parse(request.data)).toEqual({
      subject: 'Text only',
      category: 'technical',
      priority: 'normal',
      content: 'No attachments',
    })
  })
})

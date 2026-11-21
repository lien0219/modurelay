import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import TicketAttachmentGallery from '../TicketAttachmentGallery.vue'

const { userAttachment, adminAttachment } = vi.hoisted(() => ({
  userAttachment: vi.fn(),
  adminAttachment: vi.fn(),
}))

vi.mock('@/api/tickets', () => ({ ticketsAPI: { attachment: userAttachment } }))
vi.mock('@/api/admin/tickets', () => ({ default: { attachment: adminAttachment } }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key }),
}))

const attachment = {
  id: 8,
  file_name: 'screen.png',
  content_type: 'image/png',
  size_bytes: 512,
  created_at: '2026-11-19T08:00:00Z',
}

function render(audience: 'user' | 'admin' = 'user') {
  return mount(TicketAttachmentGallery, {
    props: { ticketId: 21, attachments: [attachment], audience },
    global: { stubs: { BaseDialog: { props: ['show'], template: '<div v-if="show" role="dialog"><slot /></div>' } } },
  })
}

describe('TicketAttachmentGallery', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.stubGlobal('URL', {
      ...URL,
      createObjectURL: vi.fn(() => 'blob:ticket-image'),
      revokeObjectURL: vi.fn(),
    })
    userAttachment.mockResolvedValue({ data: new Blob(['image'], { type: 'image/png' }) })
    adminAttachment.mockResolvedValue({ data: new Blob(['image'], { type: 'image/png' }) })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('fetches user attachment bytes through the authenticated user API and previews them', async () => {
    const wrapper = render()
    await flushPromises()

    expect(userAttachment).toHaveBeenCalledWith(21, 8)
    expect(wrapper.get('[data-testid="ticket-attachment-thumbnail"] img').attributes('src')).toBe('blob:ticket-image')
    await wrapper.get('[data-testid="ticket-attachment-thumbnail"]').trigger('click')
    expect(wrapper.get('[data-testid="ticket-attachment-viewer"] img').attributes('src')).toBe('blob:ticket-image')
    wrapper.unmount()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:ticket-image')
  })

  it('uses the scoped admin attachment endpoint for administrator details', async () => {
    const wrapper = render('admin')
    await flushPromises()

    expect(adminAttachment).toHaveBeenCalledWith(21, 8)
    expect(userAttachment).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

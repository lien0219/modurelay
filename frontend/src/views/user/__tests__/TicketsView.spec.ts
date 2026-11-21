import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import TicketsView from '../TicketsView.vue'
import type { SupportTicket, SupportTicketDetail } from '@/api/tickets'

const { api, showSuccess } = vi.hoisted(() => ({
  api: { list: vi.fn(), create: vi.fn(), detail: vi.fn(), reply: vi.fn(), close: vi.fn() },
  showSuccess: vi.fn(),
}))

vi.mock('@/api/tickets', () => ({ ticketsAPI: api }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess }) }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key, locale: ref('zh-CN') }),
}))

const sampleTicket: SupportTicket = {
  id: 21,
  user_id: 7,
  subject: 'API request failed',
  category: 'technical',
  priority: 'normal',
  status: 'pending_admin',
  latest_message: 'Please share the request ID.',
  created_at: '2026-11-19T08:00:00Z',
  updated_at: '2026-11-19T08:10:00Z',
}
const sampleDetail: SupportTicketDetail = {
  ...sampleTicket,
  messages: [
    { id: 30, ticket_id: 21, sender_type: 'user' as const, content: 'See attached screenshot.', created_at: '2026-11-19T08:00:00Z' },
    { id: 31, ticket_id: 21, sender_type: 'admin' as const, content: 'Please share the request ID.', created_at: '2026-11-19T08:10:00Z' },
  ],
  attachments: [{ id: 41, file_name: 'screen.png', content_type: 'image/png', size_bytes: 512, created_at: '2026-11-19T08:10:00Z' }],
}

const SelectStub = defineComponent({
  props: ['modelValue', 'options', 'label', 'ariaLabel'],
  emits: ['update:modelValue'],
  setup(props, { emit }) {
    return () => h('label', [
      props.label || props.ariaLabel ? h('span', String(props.label || props.ariaLabel)) : null,
      h('select', {
        value: props.modelValue ?? '',
        onChange: (event: Event) => emit('update:modelValue', (event.target as HTMLSelectElement).value),
      }, (props.options as Array<{ value: string; label: string }>).map(option => h('option', { value: option.value, key: option.value }, option.label))),
    ])
  },
})

const BaseDialogStub = defineComponent({
  props: ['show', 'title'],
  setup(props, { slots }) {
    return () => props.show ? h('section', { role: 'dialog' }, [h('h2', String(props.title)), slots.default?.(), slots.footer?.()]) : null
  },
})

function render() {
  return mount(TicketsView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        BaseDialog: BaseDialogStub,
        Select: SelectStub,
        Pagination: defineComponent({
          props: ['page'],
          emits: ['update:page', 'update:pageSize'],
          setup(_, { emit }) {
            return () => h('nav', { 'data-testid': 'pagination' }, [
              h('button', { type: 'button', 'data-testid': 'pagination-page-2', onClick: () => emit('update:page', 2) }, '2'),
            ])
          },
        }),
        TicketAttachmentGallery: {
          props: ['ticketId', 'attachments', 'audience'],
          template: '<div data-testid="ticket-attachment-gallery" :data-audience="audience" :data-ticket-id="ticketId" :data-count="attachments.length" />',
        },
      },
    },
  })
}

describe('user tickets workflow', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.list.mockResolvedValue({ data: { items: [sampleTicket], total: 1, page: 1, page_size: 20 } })
    api.detail.mockResolvedValue({ data: sampleDetail })
    api.create.mockResolvedValue({ data: sampleDetail })
    api.reply.mockResolvedValue({ data: sampleDetail })
    api.close.mockResolvedValue({ data: { ...sampleDetail, status: 'closed' } })
  })
  afterEach(() => vi.restoreAllMocks())

  it('loads the owned ticket list and opens a conversation', async () => {
    const wrapper = render()
    await flushPromises()

    expect(api.list).toHaveBeenCalledWith(expect.objectContaining({ page: 1, page_size: 20 }))
    expect(wrapper.text()).toContain('API request failed')
    expect(wrapper.text()).toContain('Please share the request ID.')
    await wrapper.get('[data-testid="ticket-row"] button').trigger('click')
    await flushPromises()

    expect(api.detail).toHaveBeenCalledWith(21)
    expect(wrapper.text()).toContain('Please share the request ID.')
    expect(wrapper.findAll('.ticket-message')).toHaveLength(2)
    const firstMessage = wrapper.findAll('.ticket-message')[0]
    expect(firstMessage.find('[data-testid="ticket-attachment-gallery"]').attributes()).toMatchObject({
      'data-audience': 'user',
      'data-ticket-id': '21',
      'data-count': '1',
    })
    expect(wrapper.findAll('.ticket-message')[1].find('[data-testid="ticket-attachment-gallery"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps the ticket heading concise without an explanatory subtitle', async () => {
    const wrapper = render()
    await flushPromises()

    expect(wrapper.get('h1').text()).toBe('tickets.title')
    expect(wrapper.find('.console-data-description').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows refresh as an accessible icon button and resets active search and status filters to page one', async () => {
    api.list.mockResolvedValue({ data: { items: [sampleTicket], total: 45, page: 1, page_size: 20 } })
    const wrapper = render()
    await flushPromises()

    expect(wrapper.find('[data-testid="ticket-reset-filters"]').exists()).toBe(false)
    const refreshButton = wrapper.get('button[aria-label="common.refresh"]')
    expect(refreshButton.attributes('title')).toBe('common.refresh')
    expect(refreshButton.text()).toBe('')

    await wrapper.get('[data-testid="pagination-page-2"]').trigger('click')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 }))

    await wrapper.get('input[type="search"]').setValue(' timeout ')
    expect(wrapper.find('[data-testid="ticket-reset-filters"]').exists()).toBe(false)
    await wrapper.get('form[role="search"]').trigger('submit')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ q: 'timeout', page: 1 }))
    expect(wrapper.find('[data-testid="ticket-reset-filters"]').exists()).toBe(true)

    await wrapper.get('select').setValue('pending_user')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'pending_user', page: 1 }))

    api.list.mockClear()
    await wrapper.get('[data-testid="ticket-reset-filters"]').trigger('click')
    await flushPromises()

    expect((wrapper.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
    expect((wrapper.get('select').element as HTMLSelectElement).value).toBe('')
    expect(api.list).toHaveBeenCalledTimes(1)
    expect(api.list).toHaveBeenCalledWith(expect.objectContaining({ q: '', status: '', page: 1 }))
    expect(wrapper.find('[data-testid="ticket-reset-filters"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows reset when only a status filter is active', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.get('select').setValue('pending_user')
    await flushPromises()

    expect((wrapper.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
    expect(wrapper.find('[data-testid="ticket-reset-filters"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('requires subject and description before creating a ticket', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.get('[data-testid="ticket-create"]').trigger('click')
    await wrapper.get('[data-testid="ticket-create-form"]').trigger('submit')

    expect(api.create).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('tickets.validation.subject')
    expect(wrapper.text()).toContain('tickets.validation.content')
    wrapper.unmount()
  })

  it('submits the ticket and refreshes the list', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.get('[data-testid="ticket-create"]').trigger('click')
    await wrapper.get('#ticket-subject').setValue('  New issue  ')
    await wrapper.get('#ticket-content').setValue('  Detailed report  ')
    await wrapper.get('[data-testid="ticket-create-form"]').trigger('submit')
    await flushPromises()

    expect(api.create).toHaveBeenCalledWith(expect.objectContaining({
      subject: 'New issue',
      category: 'technical',
      priority: 'normal',
      content: 'Detailed report',
    }))
    expect(api.list).toHaveBeenCalledTimes(2)
    expect(showSuccess).toHaveBeenCalledWith('tickets.createSuccess')
    wrapper.unmount()
  })

  it('offers the partnership category and submits the selected value', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.get('[data-testid="ticket-create"]').trigger('click')

    const categorySelect = wrapper.findAll('select')[1]
    expect(categorySelect.find('option[value="partnership"]').exists()).toBe(true)
    await categorySelect.setValue('partnership')
    await wrapper.get('#ticket-subject').setValue('Partnership request')
    await wrapper.get('#ticket-content').setValue('Integration details')
    await wrapper.get('[data-testid="ticket-create-form"]').trigger('submit')
    await flushPromises()

    expect(api.create).toHaveBeenCalledWith(expect.objectContaining({ category: 'partnership' }))
    wrapper.unmount()
  })

  it('uploads optional image attachments as multipart and previews/removes them before submit', async () => {
    vi.stubGlobal('createImageBitmap', vi.fn().mockResolvedValue({ width: 1, height: 1, close: vi.fn() }))
    vi.stubGlobal('URL', {
      ...URL,
      createObjectURL: vi.fn(() => 'blob:ticket-upload'),
      revokeObjectURL: vi.fn(),
    })
    const wrapper = render()
    await flushPromises()
    await wrapper.get('[data-testid="ticket-create"]').trigger('click')
    await wrapper.get('#ticket-subject').setValue('Image issue')
    await wrapper.get('#ticket-content').setValue('See attached screenshot')

    const image = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])], 'screen.png', { type: 'image/png' })
    const input = wrapper.get('[data-testid="ticket-attachment-input"]')
    Object.defineProperty(input.element, 'files', { configurable: true, value: [image] })
    await input.trigger('change')
    await vi.waitFor(() => expect(wrapper.find('[data-testid="ticket-attachment-preview"] img').exists()).toBe(true))

    expect(wrapper.find('[data-testid="ticket-attachment-preview"] img').attributes('src')).toBe('blob:ticket-upload')
    await wrapper.get('[data-testid="ticket-attachment-remove"]').trigger('click')
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:ticket-upload')

    Object.defineProperty(input.element, 'files', { configurable: true, value: [image] })
    await input.trigger('change')
    await vi.waitFor(() => expect(wrapper.find('[data-testid="ticket-attachment-preview"] img').exists()).toBe(true))
    await wrapper.get('[data-testid="ticket-create-form"]').trigger('submit')
    await flushPromises()

    const payload = api.create.mock.calls[0][0] as FormData
    expect(payload).toBeInstanceOf(FormData)
    expect(payload.get('subject')).toBe('Image issue')
    expect(payload.get('content')).toBe('See attached screenshot')
    expect(payload.getAll('attachments')).toEqual([image])
    wrapper.unmount()
  })

  it('rejects unsupported ticket attachment types before submission', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.get('[data-testid="ticket-create"]').trigger('click')
    const input = wrapper.get('[data-testid="ticket-attachment-input"]')
    const file = new File(['not an image'], 'notes.txt', { type: 'text/plain' })
    Object.defineProperty(input.element, 'files', { configurable: true, value: [file] })
    await input.trigger('change')
    await vi.waitFor(() => expect(wrapper.text()).toContain('tickets.attachments.errors.type'))

    expect(wrapper.text()).toContain('tickets.attachments.errors.type')
    expect(wrapper.find('[data-testid="ticket-attachment-preview"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('sends a reply and closes the ticket only after the confirmation action', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.get('[data-testid="ticket-row"] button').trigger('click')
    await flushPromises()
    await wrapper.get('#ticket-reply').setValue('I found the request ID.')
    await wrapper.get('.ticket-reply-form').trigger('submit')
    await flushPromises()

    expect(api.reply).toHaveBeenCalledWith(21, 'I found the request ID.')
    const closeButtons = wrapper.findAll('button').filter(button => button.text() === 'tickets.closeTicket')
    await closeButtons[0].trigger('click')
    expect(wrapper.text()).toContain('tickets.closeConfirm')
    const confirmButtons = wrapper.findAll('button').filter(button => button.text() === 'tickets.closeTicket')
    await confirmButtons[confirmButtons.length - 1].trigger('click')
    await flushPromises()

    expect(api.close).toHaveBeenCalledWith(21)
    expect(showSuccess).toHaveBeenCalledWith('tickets.closeSuccess')
    wrapper.unmount()
  })
})

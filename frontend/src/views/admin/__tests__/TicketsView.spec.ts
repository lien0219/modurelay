import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { h } from 'vue'

import TicketsView from '../TicketsView.vue'

const { api, showError, showSuccess } = vi.hoisted(() => ({
  api: { list: vi.fn(), detail: vi.fn(), reply: vi.fn(), update: vi.fn() },
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/admin/tickets', () => ({ default: api }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', async importOriginal => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }) }
})

enableAutoUnmount(afterEach)

const ticket = {
  id: 17,
  user_id: 9,
  email: 'member@example.com',
  name: 'Member',
  subject: 'Unable to connect',
  category: 'technical',
  priority: 'high',
  status: 'open',
  latest_message: 'The request times out.',
  created_at: '2026-11-19T08:00:00Z',
  updated_at: '2026-11-19T08:10:00Z',
}

const detail = {
  ...ticket,
  attachments: [{ id: 22, file_name: 'screen.webp', content_type: 'image/webp', size_bytes: 2048, created_at: '2026-11-19T08:10:00Z' }],
  messages: [{
    id: 1,
    ticket_id: ticket.id,
    sender_type: 'user',
    sender_user_id: 9,
    sender_name: 'Member',
    content: 'The request times out.',
    created_at: ticket.created_at,
  }],
}

function mountView() {
  return mount(TicketsView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        TablePageLayout: { template: '<div><slot name="heading"/><slot name="filters"/><slot name="table"/><slot name="pagination"/></div>' },
        BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /></div>' },
        TicketAttachmentGallery: {
          props: ['ticketId', 'attachments', 'audience'],
          template: '<div data-testid="ticket-attachment-gallery" :data-audience="audience" :data-ticket-id="ticketId" :data-count="attachments.length" />',
        },
        Icon: true,
        Pagination: true,
        DataTable: {
          props: ['columns', 'data', 'loading'],
          setup(props: { columns: Array<{ key: string }>; data: typeof ticket[]; loading: boolean }, { slots }: { slots: Record<string, (scope: Record<string, unknown>) => unknown> }) {
            return () => h('div', props.loading ? 'loading' : props.data.map(row => h('article', { key: row.id }, props.columns.map(column => h('div', { key: column.key }, slots['cell-' + column.key]?.({ row, value: row[column.key] }) || String(row[column.key] || ''))))))
          },
        },
        Select: {
          props: ['modelValue', 'options'],
          emits: ['update:modelValue'],
          setup(props: { modelValue: string; options: Array<{ value: string; label: string }> }, { emit }: { emit: (event: string, value: string) => void }) {
            return () => h('select', {
              'data-testid': 'admin-ticket-status-filter',
              value: props.modelValue,
              onChange: (event: Event) => emit('update:modelValue', (event.target as HTMLSelectElement).value),
            }, props.options.map(option => h('option', { value: option.value }, option.label)))
          },
        },
      },
    },
  })
}

describe('Admin TicketsView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.list.mockResolvedValue({ items: [ticket], total: 1, page: 1, page_size: 20 })
    api.detail.mockResolvedValue(detail)
    api.reply.mockResolvedValue(detail)
    api.update.mockResolvedValue(detail)
  })

  it('loads the admin queue and displays the user, subject, status, and priority', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(api.list).toHaveBeenCalledWith(expect.objectContaining({ page: 1, page_size: expect.any(Number) }))
    expect(wrapper.text()).toContain('member@example.com')
    expect(wrapper.text()).toContain('Unable to connect')
    expect(wrapper.text()).toContain('admin.tickets.status.open')
    expect(wrapper.text()).toContain('admin.tickets.priority.high')
  })

  it('loads a ticket conversation and sends an admin reply', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('[data-testid="admin-ticket-open-17"]').trigger('click')
    await flushPromises()

    expect(api.detail).toHaveBeenCalledWith(17)
    expect(wrapper.get('[data-testid="admin-ticket-detail"]').text()).toContain('The request times out.')
    expect(wrapper.get('.admin-ticket-message [data-testid="ticket-attachment-gallery"]').attributes()).toMatchObject({
      'data-audience': 'admin',
      'data-ticket-id': '17',
      'data-count': '1',
    })
    await wrapper.get('[data-testid="admin-ticket-reply"]').setValue('Please retry the request.')
    await wrapper.get('.admin-ticket-reply').trigger('submit')
    await flushPromises()
    expect(api.reply).toHaveBeenCalledWith(17, 'Please retry the request.')
  })

  it('applies status filters to a fresh first page', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('[data-testid="admin-ticket-status-filter"]').setValue('pending_user')
    await flushPromises()

    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'pending_user', page: 1 }))
  })

  it('offers partnership as an admin category filter', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.findAll('select')[1].find('option[value="partnership"]').exists()).toBe(true)
  })

  it('sends only one list request when Enter submits the search form', async () => {
    const wrapper = mountView()
    await flushPromises()
    api.list.mockClear()

    await wrapper.get('input[type=search]').setValue('timeout')
    await wrapper.get('input[type=search]').trigger('keyup.enter')
    await wrapper.get('form[role=search]').trigger('submit')
    await flushPromises()

    expect(api.list).toHaveBeenCalledTimes(1)
  })
})

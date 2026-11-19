import { apiClient } from '../client'
import type { SupportTicket, TicketAttachment, TicketCategory, TicketMessage, TicketPriority, TicketStatus } from '../tickets'

export interface AdminTicket extends SupportTicket {
  email?: string | null
  name?: string | null
  latest_message?: string | null
}

export interface AdminTicketPage {
  items: AdminTicket[]
  total: number
  page: number
  page_size: number
  pages?: number
}

export interface AdminTicketDetail extends AdminTicket {
  messages: TicketMessage[]
  attachments: TicketAttachment[]
}

export interface AdminTicketListParams {
  page?: number
  page_size?: number
  status?: TicketStatus | ''
  category?: TicketCategory | ''
  priority?: TicketPriority | ''
  q?: string
}

export interface AdminTicketUpdate {
  status?: TicketStatus
  priority?: TicketPriority
}

const adminTicketsAPI = {
  async list(params: AdminTicketListParams = {}) {
    const { data } = await apiClient.get<AdminTicketPage>('/admin/tickets', { params })
    return data
  },
  async detail(id: number) {
    const { data } = await apiClient.get<AdminTicketDetail>('/admin/tickets/' + id)
    return data
  },
  attachment(ticketId: number, attachmentId: number) {
    return apiClient.get<Blob>(`/admin/tickets/${ticketId}/attachments/${attachmentId}`, { responseType: 'blob' })
  },
  async reply(id: number, content: string) {
    const { data } = await apiClient.post<AdminTicketDetail>('/admin/tickets/' + id + '/messages', { content })
    return data
  },
  async update(id: number, update: AdminTicketUpdate) {
    const { data } = await apiClient.patch<AdminTicketDetail>('/admin/tickets/' + id + '/status', update)
    return data
  },
}

export default adminTicketsAPI

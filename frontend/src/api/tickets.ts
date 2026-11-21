import { apiClient } from './client'

export type TicketStatus = 'open' | 'pending_user' | 'pending_admin' | 'closed'
export type TicketPriority = 'low' | 'normal' | 'high'
export type TicketCategory = 'technical' | 'billing' | 'account' | 'partnership' | 'other'

export interface TicketMessage {
  id: number
  ticket_id: number
  sender_type: 'user' | 'admin'
  sender_user_id?: number | null
  sender_name?: string | null
  content: string
  created_at: string
}

export interface TicketAttachment {
  id: number
  file_name: string
  content_type: 'image/jpeg' | 'image/png' | 'image/webp'
  size_bytes: number
  created_at: string
}

export interface SupportTicket {
  id: number
  user_id: number
  email?: string | null
  name?: string | null
  subject: string
  category: TicketCategory
  priority: TicketPriority
  status: TicketStatus
  latest_message?: string | null
  created_at: string
  updated_at: string
  closed_at?: string | null
}

export interface SupportTicketDetail extends SupportTicket {
  messages: TicketMessage[]
  attachments: TicketAttachment[]
}

export type TicketCreateInput = Pick<SupportTicket, 'subject' | 'category' | 'priority'> & { content: string }

export interface TicketPage {
  items: SupportTicket[]
  total: number
  page: number
  page_size: number
}

export interface TicketListParams {
  page?: number
  page_size?: number
  status?: TicketStatus | ''
  q?: string
}

export const ticketsAPI = {
  list: (params: TicketListParams = {}) =>
    apiClient.get<TicketPage>('/user/tickets', { params }),
  create: (data: TicketCreateInput | FormData) =>
    data instanceof FormData
      ? apiClient.post<SupportTicketDetail>('/user/tickets', data, { headers: { 'Content-Type': 'multipart/form-data' } })
      : apiClient.post<SupportTicketDetail>('/user/tickets', data),
  detail: (id: number) => apiClient.get<SupportTicketDetail>('/user/tickets/' + id),
  attachment: (ticketId: number, attachmentId: number) =>
    apiClient.get<Blob>(`/user/tickets/${ticketId}/attachments/${attachmentId}`, { responseType: 'blob' }),
  reply: (id: number, content: string) =>
    apiClient.post<SupportTicketDetail>('/user/tickets/' + id + '/messages', { content }),
  close: (id: number) => apiClient.post<SupportTicketDetail>('/user/tickets/' + id + '/close'),
}

export default ticketsAPI

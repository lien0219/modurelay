import { apiClient, bindAuthSession } from '@/api/client'
import { ADMIN_UI_REQUEST_HEADER } from '@/api/adminUIRequest'

export type SupportChatStatus = 'waiting' | 'active' | 'closed'
export type SupportChatAvailability = 'online' | 'offline' | 'unknown'
export type SupportChatPresenceAction = 'start' | 'renew' | 'stop'
export type SupportChatSender = 'visitor' | 'admin'
export type SupportChatFilter = 'open' | 'unassigned' | 'mine' | 'closed'
export type SupportChatAssignment = { action: 'claim' | 'release' } | { action: 'transfer'; admin_id: number }

export interface SupportChatAssignee {
  id: number
  username?: string
}

export interface SupportChatConversation {
  id: number
  status: SupportChatStatus
  updated_at: string
  latest_message?: string
  unread: boolean
  admin_read_through?: number
  participant_type?: 'guest' | 'account'
  account_user_id?: number
  assignee?: SupportChatAssignee
  visitor_expired?: boolean
  account_unavailable?: boolean
}

export interface SupportChatMessage {
  id: number
  sender: SupportChatSender
  admin_sender?: SupportChatAuthor
  content: string
  created_at: string
}

export interface SupportChatAuthor extends SupportChatAssignee {
  email?: string
}

export interface SupportChatDetail {
  latest_admin_reply?: SupportChatMessage
  conversation: SupportChatConversation
  messages: SupportChatMessage[]
  has_older: boolean
}

export interface SupportChatCursor { after?: number; before?: number }
export interface SupportChatSendResult { conversation: SupportChatConversation; message: SupportChatMessage }
export interface SupportChatInput { client_id: string; content: string }
type CustomerMessage = SupportChatInput & { conversation_id: number }
export interface SupportChatLease { accepting: boolean; lease_ttl_seconds?: number }
interface ChatList { items: SupportChatConversation[]; has_more: boolean }

// The origin serving the chat owns both identities and presence. Use an explicit
// token for account/staff requests so a retry cannot switch to another account.
async function supportChatRequest<T>(path: string, options: RequestInit = {}, token?: string): Promise<T> {
  const request = new AbortController()
  const abort = () => request.abort()
  const timeout = window.setTimeout(abort, 10_000)
  if (options.signal?.aborted) abort()
  else options.signal?.addEventListener('abort', abort, { once: true })
  try {
    const headers = new Headers(options.headers)
    headers.set('Accept', 'application/json')
    if (options.body) headers.set('Content-Type', 'application/json')
    if (token) headers.set('Authorization', `Bearer ${token}`)
    const result = await fetch(`/api/v1${path}`, {
      ...options, headers, signal: request.signal,
      mode: 'same-origin', credentials: token ? 'omit' : 'same-origin', cache: 'no-store', redirect: 'error'
    })
    if (!result.ok) {
      const detail = await result.json().catch(() => null) as { reason?: string } | null
      throw Object.assign(new Error('Chat request failed'), {
        status: result.status, reason: detail?.reason,
        retry_after_seconds: parseSupportChatRetryAfter(result.headers.get('Retry-After'))
      })
    }
    const payload = await result.json() as { code: number; data: T }
    if (payload.code !== 0) throw new Error('Invalid chat response')
    return payload.data
  } finally {
    window.clearTimeout(timeout)
    options.signal?.removeEventListener('abort', abort)
  }
}

export function parseSupportChatRetryAfter(value: string | null): number | undefined {
  if (!value?.trim()) return undefined
  const seconds = /^\d+$/.test(value.trim()) ? Number(value) : (Date.parse(value) - Date.now()) / 1000
  return Number.isFinite(seconds) && seconds > 0 ? Math.min(seconds, 2_147_483) : undefined
}

export function supportChatRetryDelay(error: unknown): number {
  if (!error || typeof error !== 'object' || !('retry_after_seconds' in error)) return 0
  const seconds = Number(error.retry_after_seconds)
  return Number.isFinite(seconds) && seconds > 0 ? Math.min(seconds * 1000, 2_147_483_000) : 0
}

function cursorQuery(cursor: SupportChatCursor) {
  return cursor.after ? `?after=${cursor.after}` : cursor.before ? `?before=${cursor.before}` : ''
}

const visitorPath = '/support-chat'
export const visitorSupportChatAPI = {
  availability: async (signal?: AbortSignal): Promise<SupportChatAvailability> => {
    const result = await supportChatRequest<{ availability: string } | null>(`${visitorPath}/availability`, { signal })
    return result?.availability === 'online' || result?.availability === 'offline' ? result.availability : 'unknown'
  },
  get: (cursor: SupportChatCursor, signal?: AbortSignal) => supportChatRequest<SupportChatDetail | null>(`${visitorPath}${cursorQuery(cursor)}`, { signal }),
  start: (signal?: AbortSignal) => supportChatRequest<void>(`${visitorPath}/session`, { method: 'POST', body: '{}', signal }),
  send: (input: CustomerMessage, signal?: AbortSignal) =>
    supportChatRequest<SupportChatSendResult>(`${visitorPath}/messages`, { method: 'POST', body: JSON.stringify(input), signal })
}

const accountPath = `${visitorPath}/account`
export const accountSupportChatAPI = {
  get: (token: string, cursor: SupportChatCursor, signal: AbortSignal) =>
    supportChatRequest<SupportChatDetail | null>(`${accountPath}${cursorQuery(cursor)}`, { signal }, token),
  start: (token: string, previousID: number, signal: AbortSignal) =>
    supportChatRequest<SupportChatConversation>(`${accountPath}/session`, {
      method: 'POST', body: JSON.stringify({ conversation_id: previousID }), signal
    }, token),
  send: (token: string, input: CustomerMessage, signal: AbortSignal) =>
    supportChatRequest<SupportChatSendResult>(`${accountPath}/messages`, { method: 'POST', body: JSON.stringify(input), signal }, token)
}

const adminPath = '/admin/support-chat'
export const adminSupportChatAPI = {
  setAvailability: (leaseID: string, action: SupportChatPresenceAction, token: string, signal?: AbortSignal) =>
    supportChatRequest<SupportChatLease>(`${adminPath}/availability`, {
      method: 'POST', body: JSON.stringify({ lease_id: leaseID, action }), signal,
      keepalive: action === 'stop', headers: { [ADMIN_UI_REQUEST_HEADER]: '1' }
    }, token),
  unreadCount: async (signal: AbortSignal) =>
    (await apiClient.get<{ count: number }>(`${adminPath}/unread-count`, { ...bindAuthSession(), signal, timeout: 10_000 })).data.count,
  list: async (filter: SupportChatFilter, page: number, signal?: AbortSignal, staffID?: number | null) =>
    (await apiClient.get<ChatList>(adminPath, { ...bindAuthSession(staffID), params: { filter, page }, signal, timeout: 10_000 })).data,
  get: async (id: number, cursor: SupportChatCursor, signal?: AbortSignal, staffID?: number | null) =>
    (await apiClient.get<SupportChatDetail>(`${adminPath}/${id}`, { ...bindAuthSession(staffID), params: cursor, signal, timeout: 10_000 })).data,
  assignees: async (signal: AbortSignal, staffID?: number | null) =>
    (await apiClient.get<SupportChatAssignee[]>(`${adminPath}/assignees`, { ...bindAuthSession(staffID), signal, timeout: 10_000 })).data,
  assign: async (id: number, input: SupportChatAssignment, staffID?: number | null) =>
    (await apiClient.post<{ assignee: SupportChatAssignee | null }>(`${adminPath}/${id}/assignment`, input, { ...bindAuthSession(staffID), timeout: 10_000 })).data,
  send: async (id: number, input: SupportChatInput, staffID?: number | null) => (await apiClient.post<SupportChatSendResult>(`${adminPath}/${id}/messages`, input, bindAuthSession(staffID))).data,
  read: (id: number, through: number, signal: AbortSignal, staffID?: number | null) => apiClient.post(`${adminPath}/${id}/read`, { through }, { ...bindAuthSession(staffID), signal, timeout: 10_000 }),
  close: (id: number, staffID?: number | null) => apiClient.post(`${adminPath}/${id}/close`, {}, bindAuthSession(staffID))
}

export function newSupportChatID(): string {
  // Also works on an HTTP development origin without randomUUID support.
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 15) | 64
  bytes[8] = (bytes[8] & 63) | 128
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

export function newSupportChatMessage(content: string): SupportChatInput {
  return { client_id: newSupportChatID(), content }
}

export function supportChatErrorStatus(error: unknown) {
  return error && typeof error === 'object' && 'status' in error ? error.status : undefined
}

export function supportChatErrorKey(error: unknown) {
  if (error && typeof error === 'object' && 'code' in error && error.code === 'AUTH_SESSION_CHANGED') return 'supportChat.staffSessionChanged'
  if (error && typeof error === 'object' && 'reason' in error) {
    switch (error.reason) {
      case 'SUPPORT_CHAT_ACCOUNT_UNAVAILABLE': return 'supportChat.accountUnavailable'
      case 'SUPPORT_CHAT_VISITOR_EXPIRED': return 'supportChat.visitorExpired'
      case 'SUPPORT_CHAT_ASSIGNMENT_CONFLICT': return 'supportChat.assignment.changed'
      case 'SUPPORT_CHAT_ASSIGNEE_UNAVAILABLE': return 'supportChat.assignment.targetUnavailable'
    }
  }
  const status = supportChatErrorStatus(error)
  if (status === 429) return 'supportChat.rateLimited'
  if (status === 409) return 'supportChat.closedDuringSend'
  if (status === 401) return 'supportChat.sessionExpired'
  return 'supportChat.requestFailed'
}

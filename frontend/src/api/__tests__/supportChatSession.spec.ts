import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import axios, { AxiosError } from 'axios'
import { apiClient } from '@/api/client'
import { adminSupportChatAPI } from '@/api/supportChat'

vi.mock('@/i18n', () => ({ getLocale: () => 'en' }))
const original = apiClient.defaults.adapter
function session(id: number, token: string) {
  localStorage.setItem('auth_user', JSON.stringify({ id, role: 'admin' }))
  localStorage.setItem('auth_token', token)
  localStorage.setItem('refresh_token', 'refresh-' + id)
  localStorage.setItem('token_expires_at', String(Date.now() + 600000))
}
beforeEach(() => session(9, 'staff-a'))
afterEach(() => { apiClient.defaults.adapter = original; localStorage.clear(); vi.restoreAllMocks() })

it.each(['claim', 'send', 'close'] as const)('never retries %s as the administrator who replaced its sender', async action => {
  const authorizations: string[] = []
  apiClient.defaults.adapter = async config => {
    authorizations.push(String(config.headers.get('Authorization')))
    if (authorizations.length === 1) {
      session(10, 'staff-b')
      throw new AxiosError('expired', 'ERR_BAD_REQUEST', config, undefined, {
        status: 401, statusText: 'Unauthorized', data: { code: 401, message: 'expired' }, headers: {}, config
      })
    }
    return { status: 200, statusText: 'OK', data: { code: 0, data: {} }, headers: {}, config }
  }
  const request = action === 'claim' ? adminSupportChatAPI.assign(17, { action: 'claim' }) :
    action === 'send' ? adminSupportChatAPI.send(17, { client_id: 'same-message', content: 'Reply' }) : adminSupportChatAPI.close(17)
  await expect(request).rejects.toMatchObject({ code: 'AUTH_SESSION_CHANGED' })
  expect(authorizations).toEqual(['Bearer staff-a'])
  expect(localStorage.getItem('auth_token')).toBe('staff-b')
})

it('rejects a switch between creating the request and dispatching it', async () => {
  const adapter = vi.fn()
  apiClient.defaults.adapter = adapter
  const request = adminSupportChatAPI.assign(17, { action: 'claim' })
  session(10, 'staff-b')
  await expect(request).rejects.toMatchObject({ code: 'AUTH_SESSION_CHANGED' })
  expect(adapter).not.toHaveBeenCalled()
})

it('rejects a stale workbench after another tab has already switched administrators', async () => {
  session(10, 'staff-b')
  const adapter = vi.fn()
  apiClient.defaults.adapter = adapter
  await expect(adminSupportChatAPI.assign(17, { action: 'claim' }, 9)).rejects.toMatchObject({ code: 'AUTH_SESSION_CHANGED' })
  expect(adapter).not.toHaveBeenCalled()
})

it('still refreshes and retries for the same administrator with the same message identity', async () => {
  const authorizations: string[] = []
  const payloads: unknown[] = []
  vi.spyOn(axios, 'post').mockResolvedValueOnce({ data: { code: 0, data: {
    access_token: 'staff-a-renewed', refresh_token: 'refresh-9-renewed', expires_in: 600, token_type: 'Bearer'
  } } })
  apiClient.defaults.adapter = async config => {
    authorizations.push(String(config.headers.get('Authorization')))
    payloads.push(config.data)
    if (authorizations.length === 1) throw new AxiosError('expired', 'ERR_BAD_REQUEST', config, undefined, {
      status: 401, statusText: 'Unauthorized', data: { code: 401 }, headers: {}, config
    })
    return { status: 200, statusText: 'OK', data: { code: 0, data: {} }, headers: {}, config }
  }
  await adminSupportChatAPI.send(17, { client_id: 'same-message', content: 'Reply' })
  expect(authorizations).toEqual(['Bearer staff-a', 'Bearer staff-a-renewed'])
  expect(payloads).toEqual([JSON.stringify({ client_id: 'same-message', content: 'Reply' }), JSON.stringify({ client_id: 'same-message', content: 'Reply' })])
})

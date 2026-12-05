import { afterEach, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, reactive, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import SupportLiveChat from '@/components/support/SupportLiveChat.vue'
import { provideSupportChatAcceptance, useSupportChatAcceptance } from '@/components/support/useSupportChatAvailability'
import { visitorSupportChatAPI, accountSupportChatAPI, adminSupportChatAPI } from '@/api/supportChat'
import { createSupportChatDraft } from '@/components/support/supportChatDraft'
import en from '@/i18n/locales/en'
import { useSupportChatThread } from '@/components/support/useSupportChatThread'
import type { SupportChatDetail } from '@/api/supportChat'

vi.mock('@/api/supportChat', async original => ({
  ...await original<typeof import('@/api/supportChat')>(),
  visitorSupportChatAPI: { get: vi.fn(), send: vi.fn(), start: vi.fn() },
  accountSupportChatAPI: { get: vi.fn(), send: vi.fn(), start: vi.fn() },
  adminSupportChatAPI: { setAvailability: vi.fn() }
}))
enableAutoUnmount(afterEach)
afterEach(() => { vi.useRealTimers(); vi.resetAllMocks() })
const detail: SupportChatDetail = { conversation: { id: 17, status: 'active', unread: false, updated_at: '2026-12-05T00:00:00Z' }, messages: [], has_older: false }
const plugins = () => [createI18n({ legacy: false, locale: 'en', messages: { en } })]

it.each(['guest', 'account'] as const)('honors session Retry-After across remounts and allows retry at expiry for %s', async identity => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
  const closed: SupportChatDetail = {
    ...detail,
    conversation: { ...detail.conversation, status: 'closed', participant_type: identity, account_user_id: identity === 'account' ? 42 : undefined }
  }
  vi.mocked(visitorSupportChatAPI.get).mockResolvedValue(closed)
  vi.mocked(accountSupportChatAPI.get).mockResolvedValue(closed)
  const start = identity === 'account' ? vi.mocked(accountSupportChatAPI.start) : vi.mocked(visitorSupportChatAPI.start)
  start.mockRejectedValueOnce({ status: 429, retry_after_seconds: 120 })
  vi.mocked(visitorSupportChatAPI.start).mockImplementation(async () => {
    vi.mocked(visitorSupportChatAPI.get).mockResolvedValue(null)
  })
  vi.mocked(accountSupportChatAPI.start).mockImplementation(async () => {
    const opened = { ...closed, conversation: { ...closed.conversation, id: 18, status: 'waiting' as const } }
    vi.mocked(accountSupportChatAPI.get).mockResolvedValue(opened)
    return opened.conversation
  })
  const state = reactive({ ...createSupportChatDraft(), draft: 'Keep my draft', conversationID: 17 })
  const props = { state, ...(identity === 'account' ? { accountId: 42, accessToken: 'account-token' } : {}) }
  let wrapper = mount(SupportLiveChat, { props, global: { plugins: plugins() } })
  await flushPromises()
  await wrapper.get('.support-live-chat__new').trigger('click')
  await flushPromises()
  expect(wrapper.get('.support-live-chat__new').attributes('disabled')).toBeDefined()
  expect(wrapper.get('.support-live-chat__new').text()).toBe('Retry in 120s')
  // A synthetic activation also exercises the handler's deadline guard.
  wrapper.get('.support-live-chat__new').element.dispatchEvent(new MouseEvent('click'))
  await flushPromises()
  expect(start).toHaveBeenCalledOnce()
  expect(state.draft).toBe('Keep my draft')
  wrapper.unmount()
  await vi.advanceTimersByTimeAsync(60_000)
  wrapper = mount(SupportLiveChat, { props, global: { plugins: plugins() } })
  await flushPromises()
  expect(wrapper.get('.support-live-chat__new').text()).toBe('Retry in 60s')
  await wrapper.get('.support-live-chat__new').trigger('click')
  expect(start).toHaveBeenCalledOnce()
  await vi.advanceTimersByTimeAsync(59_999)
  expect(wrapper.get('.support-live-chat__new').attributes('disabled')).toBeDefined()
  await vi.advanceTimersByTimeAsync(1)
  expect(wrapper.get('.support-live-chat__new').attributes('disabled')).toBeUndefined()
  expect(wrapper.get('.support-live-chat__new').text()).toBe('Start a new conversation')
  await wrapper.get('.support-live-chat__new').trigger('click')
  await flushPromises()
  expect(start).toHaveBeenCalledTimes(2)
  expect(wrapper.find('.support-live-chat__new').exists()).toBe(false)
  expect(wrapper.find('textarea').exists()).toBe(true)
})

it('cancels an old pause retry when the administrator changes', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
  const session = ref({ userID: 9, token: 'old-staff' })
  vi.mocked(adminSupportChatAPI.setAvailability).mockImplementation(async (_id, action) => {
    if (action === 'stop') throw new Error('offline')
    return { accepting: true, lease_ttl_seconds: 90 }
  })
  let acceptance!: ReturnType<typeof useSupportChatAcceptance>
  const Child = defineComponent({ setup() { acceptance = useSupportChatAcceptance(); return () => null } })
  mount(defineComponent({ setup() { provideSupportChatAcceptance(() => session.value); return () => h(Child) } }))
  acceptance.toggleAcceptance()
  await flushPromises()
  acceptance.toggleAcceptance()
  await flushPromises()
  session.value = { userID: 10, token: 'new-staff' }
  await flushPromises()
  expect(acceptance.acceptanceState.value).toBe('idle')
  await vi.advanceTimersByTimeAsync(120_000)
  expect(adminSupportChatAPI.setAvailability).toHaveBeenCalledTimes(2)
})

it('settles a failed pause after the server lease expires', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
  vi.mocked(adminSupportChatAPI.setAvailability).mockImplementation(async (_id, action) => {
    if (action === 'stop') throw new Error('offline')
    return { accepting: true, lease_ttl_seconds: 90 }
  })
  let acceptance!: ReturnType<typeof useSupportChatAcceptance>
  const Child = defineComponent({ setup() { acceptance = useSupportChatAcceptance(); return () => h('div') } })
  const wrapper = mount(defineComponent({ setup() { provideSupportChatAcceptance(() => ({ userID: 9, token: 'staff' })); return () => h(Child) } }))
  acceptance.toggleAcceptance()
  await flushPromises()
  expect(acceptance.acceptanceState.value).toBe('online')
  acceptance.toggleAcceptance()
  await flushPromises()
  expect(acceptance.acceptanceState.value).toBe('pauseFailed')
  await vi.advanceTimersByTimeAsync(5000)
  expect(adminSupportChatAPI.setAvailability).toHaveBeenCalledTimes(3)
  await vi.advanceTimersByTimeAsync(120_000)
  expect(acceptance.wantingToAccept.value).toBe(false)
  expect(acceptance.acceptanceState.value).toBe('idle')
  wrapper.unmount()
})

it('preserves send cooldown and retry identity across panel remounts', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
  vi.mocked(visitorSupportChatAPI.get).mockResolvedValue(detail)
  vi.mocked(visitorSupportChatAPI.send).mockRejectedValueOnce({ status: 429, retry_after_seconds: 120 }).mockResolvedValue({ conversation: detail.conversation, message: { id: 7, sender: 'visitor', content: 'Retry me', created_at: detail.conversation.updated_at } })
  const state = reactive(createSupportChatDraft())
  let wrapper = mount(SupportLiveChat, { props: { state }, global: { plugins: plugins() } })
  await flushPromises()
  await wrapper.get('textarea').setValue('Retry me')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  const clientID = state.retry!.client_id
  wrapper.unmount()
  await vi.advanceTimersByTimeAsync(60_000)
  wrapper = mount(SupportLiveChat, { props: { state }, global: { plugins: plugins() } })
  await flushPromises()
  expect(wrapper.get('[data-testid="support-chat-send"]').text()).toContain('60s')
  await wrapper.get('form').trigger('submit')
  expect(visitorSupportChatAPI.send).toHaveBeenCalledOnce()
  await vi.advanceTimersByTimeAsync(60_000)
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(vi.mocked(visitorSupportChatAPI.send).mock.calls[1][0].client_id).toBe(clientID)
  expect(wrapper.get('[role="log"]').text()).toContain('Retry me')
})

it('does not skip concurrent incoming messages or duplicate confirmed sends', async () => {
  const first = { id: 3, sender: 'visitor' as const, content: 'First', created_at: detail.conversation.updated_at }
  const incoming = { ...first, id: 5, sender: 'admin' as const, content: 'Concurrent reply' }
  const sent = { ...first, id: 7, content: 'My message' }
  const read = vi.fn().mockResolvedValueOnce({ ...detail, messages: [first] }).mockResolvedValueOnce({ ...detail, messages: [incoming, sent] })
  let thread!: ReturnType<typeof useSupportChatThread>
  mount(defineComponent({ setup() { thread = useSupportChatThread(() => true, read); return () => null } }))
  await flushPromises()
  thread.acceptSent({ conversation: detail.conversation, message: sent })
  thread.refresh()
  await flushPromises()
  expect(read.mock.calls[1][0]).toEqual({ after: 3 })
  expect(thread.messages.value.map(message => message.id)).toEqual([3, 5, 7])
})

it('blocks repeated sends during Retry-After and preserves the draft', async () => {
  vi.mocked(visitorSupportChatAPI.get).mockResolvedValue(detail as never)
  vi.mocked(visitorSupportChatAPI.send).mockRejectedValue({ status: 429, retry_after_seconds: 120 })
  const wrapper = mount(SupportLiveChat, { global: { plugins: plugins() } })
  await flushPromises()
  await wrapper.get('textarea').setValue('retry message')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(wrapper.get('[data-testid="support-chat-send"]').attributes('disabled')).toBeDefined()
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(visitorSupportChatAPI.send).toHaveBeenCalledTimes(1)
  expect((wrapper.get('textarea').element as HTMLTextAreaElement).value).toBe('retry message')
  wrapper.unmount()
})

it('shows a server-confirmed send immediately without bypassing read cooldown', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
  vi.mocked(visitorSupportChatAPI.get).mockResolvedValueOnce(detail as never).mockRejectedValue({ status: 429, retry_after_seconds: 120 })
  vi.mocked(visitorSupportChatAPI.send).mockResolvedValue({ conversation: detail.conversation, message: { id: 7, sender: 'visitor', content: 'success remains invisible', created_at: detail.conversation.updated_at } } as never)
  const state = reactive(createSupportChatDraft())
  const wrapper = mount(SupportLiveChat, { props: { state }, global: { plugins: plugins() } })
  await flushPromises()
  await vi.advanceTimersByTimeAsync(3_000)
  expect(state.retryNotBefore).toBe(Date.now() + 120_000)
  await wrapper.get('textarea').setValue('success remains invisible')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(visitorSupportChatAPI.send).toHaveBeenCalledOnce()
  expect((wrapper.get('textarea').element as HTMLTextAreaElement).value).toBe('')
  await vi.advanceTimersByTimeAsync(60_000)
  expect(visitorSupportChatAPI.get).toHaveBeenCalledTimes(2)
  expect(wrapper.get('[role="log"]').text()).toContain('success remains invisible')
  wrapper.unmount()
})

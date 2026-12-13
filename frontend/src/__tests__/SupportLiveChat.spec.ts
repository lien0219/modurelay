import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { defineComponent, h, reactive, ref } from 'vue'
import { createSupportChatDraft } from '@/components/support/supportChatDraft'
import { createPinia } from 'pinia'
import { provideSupportChatAcceptance } from '@/components/support/useSupportChatAvailability'
import SupportLiveChat from '@/components/support/SupportLiveChat.vue'
import SupportChatTranscript from '@/components/support/SupportChatTranscript.vue'
import SupportChatView from '@/views/admin/SupportChatView.vue'
import { accountSupportChatAPI, adminSupportChatAPI, visitorSupportChatAPI, type SupportChatDetail } from '@/api/supportChat'
import en from '@/i18n/locales/en'
import { getById as getAdminUserById } from '@/api/admin/users'
import { useAuthStore } from '@/stores/auth'
import type { AdminUser } from '@/types'

vi.mock('@/api/supportChat', async importOriginal => ({
  ...await importOriginal<typeof import('@/api/supportChat')>(),
  visitorSupportChatAPI: { get: vi.fn(), start: vi.fn(), send: vi.fn() },
  accountSupportChatAPI: { get: vi.fn(), start: vi.fn(), send: vi.fn() },
  adminSupportChatAPI: { list: vi.fn(), get: vi.fn(), send: vi.fn(), read: vi.fn(), close: vi.fn(), setAvailability: vi.fn(), assignees: vi.fn(), assign: vi.fn() }
}))

vi.mock('@/api/admin/users', async importOriginal => ({
  ...await importOriginal<typeof import('@/api/admin/users')>(),
  getById: vi.fn()
}))

enableAutoUnmount(afterEach)
afterEach(() => { vi.useRealTimers(); vi.resetAllMocks() })

const at = '2026-12-01T00:00:00Z'
const initial: SupportChatDetail = {
  conversation: { id: 17, status: 'waiting', updated_at: at, unread: true },
  messages: [{ id: 23, content: 'Please help with my request', sender: 'visitor', created_at: at }],
  has_older: false
}
const withReply: SupportChatDetail = {
  ...initial,
  conversation: { ...initial.conversation, status: 'active', unread: false, admin_read_through: 23 },
  messages: [{ id: 24, content: 'Thanks, I can help.', sender: 'admin', created_at: at }]
}
const plugins = () => [createI18n({ legacy: false, locale: 'en', messages: { en } })]
const field = '[data-testid="support-chat-input"]'
const accountEmail = '[data-testid="support-chat-account-email"]'
const conversationHeading = '.support-chat-desk__detail-head h2'
const accountFixture = (id: number, username: string, email: string): AdminUser => ({ id, username, email } as AdminUser)
const self = { id: 9, username: 'Ari' }
const colleague = { id: 10, username: 'Morgan' }
const claimed: SupportChatDetail = { ...initial, conversation: { ...initial.conversation, assignee: self } }
const signedIn: SupportChatDetail = {
  ...claimed,
  conversation: { ...claimed.conversation, participant_type: 'account', account_user_id: 42 }
}

function deskPlugins() {
  const pinia = createPinia()
  useAuthStore(pinia).user = { ...accountFixture(self.id, self.username, 'staff@example.test'), role: 'admin' }
  return [...plugins(), pinia]
}

function mountDesk(attachTo?: HTMLElement) {
  return mount(defineComponent({
    setup() {
      // The real application owns one acceptance controller above RouterView.
      provideSupportChatAcceptance(() => ({ userID: 9, token: 'staff-token' }))
      return () => h(SupportChatView)
    }
  }), { attachTo, global: { plugins: deskPlugins(), stubs: { AppLayout: { template: '<main><slot /></main>' } } } })
}

it('backs off an unchanged inbox and refreshes immediately when a filter changes', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
  vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [], has_more: false })
  const view = mountDesk()
  await flushPromises()
  await vi.advanceTimersByTimeAsync(60_000)
  expect(vi.mocked(adminSupportChatAPI.list).mock.calls.length).toBeLessThanOrEqual(9)
  const calls = vi.mocked(adminSupportChatAPI.list).mock.calls.length
  await view.get('.support-chat-desk__filters button').trigger('click')
  await flushPromises()
  expect(adminSupportChatAPI.list).toHaveBeenCalledTimes(calls + 1)
})

it('bounds rendered messages in a long transcript', async () => {
  const messages = Array.from({ length: 2000 }, (_, index) => ({ id: index + 1, sender: 'visitor' as const, content: `Message ${index + 1}`, created_at: at }))
  const view = mount(SupportChatTranscript, { props: { messages, self: 'admin', hasOlder: false, loadingOlder: false }, global: { plugins: plugins() } })
  await flushPromises()
  expect(view.findAll('article').length).toBeGreaterThan(0)
  expect(view.findAll('article').length).toBeLessThan(60)
})

describe('shared support transcript', () => {
  it.each(['', 'Ari'])('shows the actual login account even when the administrator name is %j', (username) => {
    const messages = [{ id: 1, sender: 'admin' as const, content: 'Reply', created_at: at, admin_sender: { id: 1, username, email: 'operator@example.test' } }]
    const view = mount(SupportChatTranscript, {
      props: { messages, self: 'admin', hasOlder: false, loadingOlder: false },
      global: { plugins: plugins() }
    })
    expect(view.get('article header span').text()).toBe(`Support · ${username ? username + ' · ' : ''}operator@example.test · #1`)
  })

  it('identifies the actual author on every staff reply, including same-minute handoffs', () => {
    const messages = [
      { id: 1, sender: 'admin' as const, content: 'First reply', created_at: at, admin_sender: { id: 9, username: 'Ari' } },
      { id: 2, sender: 'admin' as const, content: 'Follow-up', created_at: at, admin_sender: { id: 9, username: 'Ari' } },
      { id: 3, sender: 'admin' as const, content: 'After handoff', created_at: at, admin_sender: { id: 10, username: 'Morgan' } },
      { id: 4, sender: 'admin' as const, content: 'No name available', created_at: at, admin_sender: { id: 11 } },
      { id: 5, sender: 'admin' as const, content: 'Legacy reply', created_at: at }
    ]
    const view = mount(SupportChatTranscript, {
      props: { messages, self: 'admin', conversationLayout: true, hasOlder: false, loadingOlder: false },
      global: { plugins: plugins() }
    })
    const rows = view.get('[role="log"]').findAll('article')
    expect(rows.map(row => row.get('header span').text())).toEqual([
      'Support · Ari · #9', 'Support · Ari · #9', 'Support · Morgan · #10',
      'Support · Administrator #11', 'Support (author not recorded)'
    ])
    expect(rows.every(row => !row.get('header').classes('sr-only'))).toBe(true)
    expect(rows[1].classes('is-continuation')).toBe(true)
    expect(rows[2].classes('is-continuation')).toBe(false)
    expect(rows[4].classes('is-continuation')).toBe(false)
  })

  it('keeps administrator identity out of the customer transcript', () => {
    const messages = [{ id: 1, sender: 'admin' as const, content: 'Hello', created_at: at, admin_sender: { id: 9, username: 'Internal name', email: 'private-staff@example.test' } }]
    const view = mount(SupportChatTranscript, {
      props: { messages, self: 'visitor', hasOlder: false, loadingOlder: false },
      global: { plugins: plugins() }
    })
    expect(view.get('article header span').text()).toBe('Support')
    expect(view.text()).not.toContain('Internal name')
    expect(view.text()).not.toContain('private-staff@example.test')
    expect(view.text()).not.toContain('#9')
  })

  it('keeps messages in order and compacts adjacent messages from the same sender and minute', () => {
    const messages: SupportChatDetail['messages'] = [
      { id: 1, sender: 'visitor', content: 'First message', created_at: at },
      { id: 2, sender: 'visitor', content: 'Follow-up', created_at: '2026-12-01T00:00:24Z' },
      { id: 3, sender: 'admin', content: 'Reply', created_at: '2026-12-01T00:00:30Z' },
      { id: 4, sender: 'admin', content: 'Later reply', created_at: '2026-12-01T00:12:30Z' }
    ]
    const view = mount(SupportChatTranscript, {
      props: { messages, self: 'visitor', hasOlder: false, loadingOlder: false },
      global: { plugins: plugins() }
    })
    const rows = view.get('[role="log"]').findAll('article')
    expect(rows.map(row => row.get('p').text())).toEqual(messages.map(message => message.content))
    expect(rows.map(row => row.get('header').classes('sr-only'))).toEqual([false, true, false, false])
    expect(rows[1].get('time').attributes('datetime')).toBe(messages[1].created_at)
    expect(rows.map(row => row.classes('is-own'))).toEqual([true, true, false, false])
  })
})

describe('live visitor chat', () => {
  it('keeps the new-session action directly after the compact ended transcript', async () => {
    vi.mocked(visitorSupportChatAPI.get).mockResolvedValue({
      ...initial,
      conversation: { ...initial.conversation, status: 'closed' }
    })
    const view = mount(SupportLiveChat, { global: { plugins: plugins() } })
    await flushPromises()

    expect(view.get('[data-testid="support-live-chat"]').classes()).toContain('is-closed')
    expect(view.get('.support-live-chat__actions .support-live-chat__new').text()).toContain('Start a new conversation')
  })

  it('starts a guest session, sends a real request and appends a human reply from polling', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
    vi.mocked(visitorSupportChatAPI.get).mockResolvedValueOnce(null).mockResolvedValueOnce(initial).mockResolvedValue(withReply)
    vi.mocked(visitorSupportChatAPI.start).mockResolvedValue(undefined)
    vi.mocked(visitorSupportChatAPI.send).mockResolvedValue(undefined)
    const view = mount(SupportLiveChat, { global: { plugins: plugins() } })
    await flushPromises()
    await view.get(field).setValue('Please help with my request')
    await view.get(field).trigger('keydown', { key: 'Enter', isComposing: true })
    expect(visitorSupportChatAPI.send).not.toHaveBeenCalled()
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(visitorSupportChatAPI.start).toHaveBeenCalledOnce()
    expect(visitorSupportChatAPI.send).toHaveBeenCalledWith(expect.objectContaining({ conversation_id: 0, content: 'Please help with my request', client_id: expect.any(String) }), expect.any(AbortSignal))
    expect(view.text()).toContain('Waiting for a reply')
    expect(view.text()).not.toContain('Thanks, I can help.')
    await vi.advanceTimersByTimeAsync(3500)
    expect(view.text()).toContain('Thanks, I can help.')
    expect(view.text()).toContain('Please help with my request')
  })

  it('reloads the stored conversation and preserves draft text and retry identity on failure', async () => {
    vi.mocked(visitorSupportChatAPI.get).mockResolvedValue(initial)
    vi.mocked(visitorSupportChatAPI.send).mockRejectedValueOnce(new Error('network')).mockResolvedValueOnce(undefined)
    const view = mount(SupportLiveChat, { global: { plugins: plugins() } })
    await flushPromises()
    expect(view.text()).toContain('Please help with my request')
    await view.get(field).setValue('A second message')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(view.get<HTMLTextAreaElement>(field).element.value).toBe('A second message')
    await view.get('form').trigger('submit')
    await flushPromises()
    const sends = vi.mocked(visitorSupportChatAPI.send).mock.calls
    expect(sends).toHaveLength(2)
    expect(sends[0][0].client_id).toBe(sends[1][0].client_id)
  })
})

describe('signed-in support chat', () => {
  it('starts and sends only through account chat, and labels the sender as You', async () => {
    vi.mocked(accountSupportChatAPI.get).mockResolvedValueOnce(null).mockResolvedValue(signedIn)
    vi.mocked(accountSupportChatAPI.start).mockResolvedValue(signedIn.conversation)
    vi.mocked(accountSupportChatAPI.send).mockResolvedValue(undefined)
    const view = mount(SupportLiveChat, { props: { accountId: 42, accessToken: 'account-token' }, global: { plugins: plugins() } })
    await flushPromises()
    await view.get(field).setValue('Account question')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(accountSupportChatAPI.start).toHaveBeenCalledWith('account-token', 0, expect.any(AbortSignal))
    expect(accountSupportChatAPI.send).toHaveBeenCalledWith('account-token', expect.objectContaining({ conversation_id: 17, content: 'Account question' }), expect.any(AbortSignal))
    expect(visitorSupportChatAPI.get).not.toHaveBeenCalled()
    expect(visitorSupportChatAPI.start).not.toHaveBeenCalled()
    expect(visitorSupportChatAPI.send).not.toHaveBeenCalled()
    expect(view.get('[role="log"] article header').text()).toContain('You')
  })

  it('does not show a mismatched session or silently fall back to guest', async () => {
    vi.mocked(accountSupportChatAPI.get).mockResolvedValue(signedIn)
    const view = mount(SupportLiveChat, { props: { accountId: 43, accessToken: 'second-token' }, global: { plugins: plugins() } })
    await flushPromises()
    expect(view.text()).not.toContain('Please help with my request')
    expect(view.get<HTMLTextAreaElement>(field).element.disabled).toBe(true)
    expect(visitorSupportChatAPI.get).not.toHaveBeenCalled()
  })
})

describe('admin live chat', () => {
  const mountAdmin = mountDesk

  it('centers the initial loading state in the selected conversation viewport', async () => {
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [initial.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockImplementation(() => new Promise<SupportChatDetail>(() => undefined))
    const view = mountAdmin()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')

    const history = view.get('.support-chat-desk__history')
    expect(history.classes()).toContain('is-loading')
    expect(history.attributes('aria-busy')).toBe('true')
    expect(view.get('.support-chat-desk__loading').attributes('role')).toBe('status')
  })

  it('keeps verified acceptance across routes and hidden tabs, and releases on logout', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [], has_more: false })
    vi.mocked(adminSupportChatAPI.setAvailability).mockImplementation(async (_lease, action) => ({ accepting: action !== 'stop', lease_ttl_seconds: 90 }))
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    const session = ref<{ userID: number; token: string } | null>({ userID: 9, token: 'staff-token' })
    const showDesk = ref(true)
    try {
      const view = mount(defineComponent({
        setup() {
          provideSupportChatAcceptance(() => session.value)
          return () => showDesk.value ? h(SupportChatView) : h('p', 'Another admin page')
        }
      }), { global: { plugins: deskPlugins(), stubs: { AppLayout: { template: '<main><slot /></main>' } } } })
      const toggle = () => view.get('[data-testid="support-chat-acceptance-toggle"]')
      const status = () => view.get('[data-testid="support-chat-acceptance-status"]')
      await flushPromises()
      expect(adminSupportChatAPI.setAvailability).not.toHaveBeenCalled()
      await toggle().trigger('click')
      await flushPromises()
      const lease = vi.mocked(adminSupportChatAPI.setAvailability).mock.calls[0][0]
      expect(adminSupportChatAPI.setAvailability).toHaveBeenLastCalledWith(lease, 'start', 'staff-token', expect.any(AbortSignal))
      expect(status().attributes('data-state')).toBe('online')
      showDesk.value = false
      await flushPromises()
      hidden.mockReturnValue(true)
      document.dispatchEvent(new Event('visibilitychange'))
      await vi.advanceTimersByTimeAsync(40_000)
      expect(adminSupportChatAPI.setAvailability).toHaveBeenCalledTimes(3)
      expect(adminSupportChatAPI.setAvailability).toHaveBeenLastCalledWith(lease, 'renew', 'staff-token', expect.any(AbortSignal))

      hidden.mockReturnValue(false)
      vi.mocked(adminSupportChatAPI.setAvailability).mockRejectedValueOnce(new Error('network disconnected'))
      document.dispatchEvent(new Event('visibilitychange'))
      showDesk.value = true
      await flushPromises()
      expect(status().attributes('data-state')).toBe('retrying')
      await vi.advanceTimersByTimeAsync(40_000)
      expect(status().attributes('data-state')).toBe('online')

      session.value = null
      await flushPromises()
      expect(adminSupportChatAPI.setAvailability).toHaveBeenLastCalledWith(lease, 'stop', 'staff-token')
      expect(status().attributes('data-state')).toBe('idle')
      const calls = vi.mocked(adminSupportChatAPI.setAvailability).mock.calls.length
      await vi.advanceTimersByTimeAsync(40_000)
      expect(adminSupportChatAPI.setAvailability).toHaveBeenCalledTimes(calls)
    } finally {
      hidden.mockRestore()
    }
  })

  it('does not display, mark read, or send against a mismatched conversation response', async () => {
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [{ ...initial.conversation, id: 24 }], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(initial)
    const view = mountAdmin()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-24"]').trigger('click')
    await flushPromises()
    expect(view.text()).not.toContain('Please help with my request')
    expect(view.get('[data-testid="support-chat-reply-target"]').text()).toContain('#24')
    expect(view.get<HTMLTextAreaElement>(field).element.disabled).toBe(true)
    await view.get(field).setValue('Do not send this to another visitor')
    await view.get('form').trigger('submit')
    expect(adminSupportChatAPI.read).not.toHaveBeenCalled()
    expect(adminSupportChatAPI.send).not.toHaveBeenCalled()
  })

  it('lets staff preview an unclaimed conversation without consuming its unread message or replying', async () => {
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [initial.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(initial)
    const view = mountAdmin()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()

    expect(view.text()).toContain('Please help with my request')
    expect(view.find(field).exists()).toBe(false)
    expect(view.find('[data-testid="support-chat-end"]').exists()).toBe(false)
    const replyArea = view.get('.support-chat-desk__detail-head')
    expect(replyArea.get('[data-testid="support-chat-claim"]').isVisible()).toBe(true)
    expect(replyArea.get('[data-testid="support-chat-assignment-read-only"]').text()).toContain('Claim this chat to reply.')
    expect(adminSupportChatAPI.read).not.toHaveBeenCalled()
  })

  it('claims from the queue, then returns the same conversation without losing its transcript', async () => {
    let state = initial
    vi.mocked(adminSupportChatAPI.list).mockImplementation(async filter => ({
      items: (filter === 'unassigned' && state.conversation.assignee) || (filter === 'mine' && !state.conversation.assignee) ? [] : [state.conversation],
      has_more: false
    }))
    vi.mocked(adminSupportChatAPI.get).mockImplementation(async (_id, cursor) => cursor.after ? { ...state, messages: [] } : state)
    vi.mocked(adminSupportChatAPI.assign).mockImplementation(async (_id, input) => {
      state = input.action === 'claim' ? claimed : initial
      return { assignee: state.conversation.assignee ?? null }
    })
    const view = mountAdmin()
    await flushPromises()
    const filter = (label: string) => view.findAll('.support-chat-desk__filters button').find(button => button.text() === label)!
    await filter('Unclaimed').trigger('click')
    await flushPromises()
    expect(adminSupportChatAPI.list).toHaveBeenLastCalledWith('unassigned', 1, expect.any(AbortSignal), 9)
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    await view.get('[data-testid="support-chat-claim"]').trigger('click')
    await flushPromises()
    expect(adminSupportChatAPI.assign).toHaveBeenCalledWith(17, { action: 'claim' }, 9)
    expect(view.get('[data-testid="support-chat-assignee"]').text()).toBe('Assigned to you')
    expect(view.get<HTMLTextAreaElement>(field).element.disabled).toBe(false)
    expect(view.find('[data-testid="support-chat-conversation-17"]').exists()).toBe(false)
    await filter('My chats').trigger('click')
    await flushPromises()
    expect(view.get('[data-testid="support-chat-conversation-17"]').text()).toContain('Assigned to you')

    await view.get('[data-testid="support-chat-release"]').trigger('click')
    await view.get('[data-testid="support-chat-confirm-release"]').trigger('click')
    await flushPromises()
    expect(adminSupportChatAPI.assign).toHaveBeenLastCalledWith(17, { action: 'release' }, 9)
    expect(view.get('[data-testid="support-chat-claim"]').exists()).toBe(true)
    expect(view.find('[data-testid="support-chat-conversation-17"]').exists()).toBe(false)
    expect(view.find(field).exists()).toBe(false)
    expect(view.get('[role="log"]').text()).toContain('Please help with my request')
  })

  it('requires a chosen administrator to transfer and removes reply controls after handoff', async () => {
    let state = claimed
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [claimed.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockImplementation(async (_id, cursor) => cursor.after ? { ...state, messages: [] } : state)
    vi.mocked(adminSupportChatAPI.assignees).mockResolvedValue([colleague])
    vi.mocked(adminSupportChatAPI.assign).mockImplementation(async () => {
      state = { ...claimed, conversation: { ...claimed.conversation, assignee: colleague } }
      return { assignee: colleague }
    })
    const view = mountAdmin()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    await view.get('[data-testid="support-chat-transfer"]').trigger('click')
    await flushPromises()
    const submit = view.get<HTMLButtonElement>('[data-testid="support-chat-confirm-transfer"]')
    expect(submit.element.disabled).toBe(true)
    await view.get('[data-testid="support-chat-transfer-target"]').setValue('10')
    await submit.trigger('click')
    await flushPromises()

    expect(adminSupportChatAPI.assign).toHaveBeenCalledWith(17, { action: 'transfer', admin_id: 10 }, 9)
    expect(view.get('[data-testid="support-chat-assignee"]').text()).toContain('Morgan')
    expect(view.get('[data-testid="support-chat-assignment-read-only"]').isVisible()).toBe(true)
    expect(view.find(field).exists()).toBe(false)
    expect(view.find('[data-testid="support-chat-end"]').exists()).toBe(false)
  })

  it('refreshes the assignee after a claim conflict and keeps the other administrator read-only', async () => {
    let state = initial
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [initial.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockImplementation(async (_id, cursor) => cursor.after ? { ...state, messages: [] } : state)
    vi.mocked(adminSupportChatAPI.assign).mockImplementation(async () => {
      state = { ...initial, conversation: { ...initial.conversation, assignee: colleague } }
      throw { status: 409, reason: 'SUPPORT_CHAT_ASSIGNMENT_CONFLICT' }
    })
    const view = mountAdmin()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    await view.get('[data-testid="support-chat-claim"]').trigger('click')
    await flushPromises()

    expect(view.get('[role="alert"]').text()).toContain('The assignment changed')
    expect(view.get('[data-testid="support-chat-assignee"]').text()).toContain('Morgan')
    expect(view.find('[data-testid="support-chat-claim"]').exists()).toBe(false)
    expect(view.find(field).exists()).toBe(false)
    expect(adminSupportChatAPI.read).not.toHaveBeenCalled()
  })

  it('keeps the selected reply target when a previous conversation arrives late', async () => {
    const other: SupportChatDetail = {
      conversation: { ...claimed.conversation, id: 24, unread: false },
      messages: [{ id: 31, content: 'Second visitor thread', sender: 'visitor', created_at: at }],
      has_older: false
    }
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [initial.conversation, other.conversation], has_more: false })
    let finishFirst!: (detail: SupportChatDetail) => void
    const first = new Promise<SupportChatDetail>(resolve => { finishFirst = resolve })
    vi.mocked(adminSupportChatAPI.get).mockImplementation(id => id === 17 ? first : Promise.resolve(other))
    vi.mocked(adminSupportChatAPI.send).mockResolvedValue(undefined)
    const view = mountAdmin()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await view.get('[data-testid="support-chat-conversation-24"]').trigger('click')
    await flushPromises()
    finishFirst(initial)
    await flushPromises()
    expect(view.text()).toContain('Second visitor thread')
    expect(view.text()).not.toContain('Please help with my request')
    expect(view.get('[data-testid="support-chat-reply-target"]').text()).toContain('#24')
    await view.get(field).setValue('For the second visitor')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(adminSupportChatAPI.send).toHaveBeenCalledOnce()
    expect(adminSupportChatAPI.send).toHaveBeenCalledWith(24, expect.objectContaining({ content: 'For the second visitor' }), 9)
  })

  it('shows the signed-in account details without changing the reply recipient', async () => {
    vi.mocked(getAdminUserById).mockResolvedValue(accountFixture(42, 'Casey Chen', 'casey@example.test'))
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [signedIn.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(signedIn)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    vi.mocked(adminSupportChatAPI.send).mockResolvedValue(undefined)
    const view = mountAdmin()
    await flushPromises()
    const row = view.get('[data-testid="support-chat-conversation-17"]')
    expect(row.text()).toContain('User #42')
    expect(row.get('time').attributes('datetime')).toBe(at)
    expect(row.get('time').text()).not.toBe('')
    expect(getAdminUserById).not.toHaveBeenCalled()
    await row.trigger('click')
    await flushPromises()
    expect(getAdminUserById).toHaveBeenCalledOnce()
    expect(getAdminUserById).toHaveBeenCalledWith(42, false, expect.any(AbortSignal))
    expect(view.get(conversationHeading).text()).toContain('Casey Chen')
    expect(view.get(conversationHeading).text()).toContain('User #42')
    expect(view.get(accountEmail).text()).toBe('casey@example.test')
    expect(view.get('.support-chat-desk__detail-head').text()).toContain('casey@example.test')
    expect(view.get('.support-chat-desk__detail-head').text()).toContain('Conversation #17')
    expect(view.get('[data-testid="support-chat-reply-target"]').text()).toContain('User #42')
    expect(view.get('[data-testid="support-chat-reply-target"]').text()).toContain('#17')
    await view.get(field).setValue('Account reply')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(adminSupportChatAPI.send).toHaveBeenCalledWith(17, expect.objectContaining({ content: 'Account reply' }), 9)
  })

  it('opens conversation information on demand and preserves the reply draft when it closes', async () => {
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [signedIn.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(signedIn)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    const view = mountAdmin(document.body)
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    const details = () => document.querySelector('[data-testid="support-chat-session-details"]')
    expect(details()).toBeNull()

    await view.get(field).setValue('A reply in progress')
    const button = view.get<HTMLButtonElement>('[data-testid="support-chat-details-toggle"]')
    button.element.focus()
    await button.trigger('click')
    await flushPromises()
    expect(details()?.closest('[role="dialog"]')).not.toBeNull()
    expect(details()?.textContent).toContain('Signed-in account')
    expect(details()?.textContent).toContain('#17')

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()
    expect(button.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(button.element)
    expect(view.get<HTMLTextAreaElement>(field).element.value).toBe('A reply in progress')
  })

  it('shows the latest reply author account in archived conversation details independently of the assignee', async () => {
    const closed = {
      conversation: { ...claimed.conversation, status: 'closed' as const, assignee: colleague },
      messages: [{ id: 24, sender: 'admin' as const, content: 'Archived reply', created_at: at, admin_sender: { id: 1, username: '', email: 'operator@example.test' } }],
      has_older: false
    }
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [closed.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(closed)
    const view = mountAdmin(document.body)
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    await view.get('[data-testid="support-chat-details-toggle"]').trigger('click')
    await flushPromises()
    const author = document.querySelector('[data-testid="support-chat-latest-reply-author"]')
    expect(author?.textContent).toContain('operator@example.test')
    expect(author?.textContent).toContain('#1')
    expect(author?.textContent).not.toContain('Morgan')
  })

  it('never applies a late account profile to the next conversation', async () => {
    const other: SupportChatDetail = {
      ...signedIn,
      conversation: { ...signedIn.conversation, id: 18, account_user_id: 43, unread: false }
    }
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [signedIn.conversation, other.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockImplementation(async id => id === 17 ? signedIn : other)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    let resolveFirst!: (account: AdminUser) => void
    const first = new Promise<AdminUser>(resolve => { resolveFirst = resolve })
    vi.mocked(getAdminUserById).mockImplementation(id => id === 42 ? first : Promise.resolve(accountFixture(43, 'Second profile', 'second@example.test')))
    const view = mountAdmin()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    const previousSignal = vi.mocked(getAdminUserById).mock.calls[0]?.[2]
    expect(previousSignal).toBeInstanceOf(AbortSignal)
    await view.get('[data-testid="support-chat-conversation-18"]').trigger('click')
    await flushPromises()
    expect(previousSignal?.aborted).toBe(true)
    resolveFirst(accountFixture(42, 'First profile', 'first@example.test'))
    await flushPromises()
    expect(view.get(conversationHeading).text()).toContain('Second profile')
    expect(view.get(accountEmail).text()).toBe('second@example.test')
    expect(view.text()).not.toContain('first@example.test')
  })

  it('keeps archived guest history readable and replaces the reply form with a read-only notice', async () => {
    const closed: SupportChatDetail = {
      ...initial,
      conversation: { ...initial.conversation, status: 'closed', unread: false }
    }
    vi.mocked(adminSupportChatAPI.list).mockImplementation(async filter => ({ items: filter === 'closed' ? [closed.conversation] : [], has_more: false }))
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(closed)
    const view = mountAdmin()
    await flushPromises()
    await view.get('.support-chat-desk__filters button:last-child').trigger('click')
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    const notice = view.get('[data-testid="support-chat-read-only"]')
    expect(notice.text()).toContain('View history only')
    expect(notice.get('svg').attributes('aria-hidden')).toBe('true')
    const transcript = view.get('[role="log"]')
    expect(notice.element.compareDocumentPosition(transcript.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(transcript.text()).toContain('Please help with my request')
    expect(view.find('.support-chat-desk__composer').exists()).toBe(false)
    expect(view.find(field).exists()).toBe(false)
    expect(view.find(accountEmail).exists()).toBe(false)
    expect(getAdminUserById).not.toHaveBeenCalled()
  })

  it('leaves reply available when the selected user profile cannot be read', async () => {
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [signedIn.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(signedIn)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    vi.mocked(getAdminUserById).mockRejectedValue(new Error('User lookup failed'))
    const view = mountAdmin()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    expect(view.get(conversationHeading).text()).toBe('User #42')
    expect(view.get(accountEmail).text()).toContain('Unavailable')
    expect(view.get<HTMLTextAreaElement>(field).element.disabled).toBe(false)
  })

  it('opens an unread chat, marks the received message, replies and ends the chat', async () => {
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [claimed.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(claimed)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    vi.mocked(adminSupportChatAPI.send).mockResolvedValue(undefined)
    vi.mocked(adminSupportChatAPI.close).mockResolvedValue(undefined)
    const view = mountAdmin()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    expect(view.text()).toContain('Please help with my request')
    const scroller = view.get('.support-chat-transcript')
    Object.defineProperty(scroller.element, 'clientHeight', { configurable: true, get: () => 200 })
    Object.defineProperty(scroller.element, 'scrollHeight', { configurable: true, get: () => 200 })
    await scroller.trigger('scroll')
    await flushPromises()
    expect(adminSupportChatAPI.read).toHaveBeenCalledWith(17, 23, expect.any(AbortSignal), 9)
    await view.get(field).setValue('Thanks, I can help.')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(adminSupportChatAPI.send).toHaveBeenCalledWith(17, expect.objectContaining({ content: 'Thanks, I can help.' }), 9)
    await view.get('[data-testid="support-chat-end"]').trigger('click')
    await view.get('[data-testid="support-chat-confirm-end"]').trigger('click')
    await flushPromises()
    expect(adminSupportChatAPI.close).toHaveBeenCalledWith(17, 9)
  })
})


describe('support reliability', () => {
  it('keeps the server read cooldown when closing and reopening the same chat', async () => {
    vi.useFakeTimers()
    const state = reactive(createSupportChatDraft())
    vi.mocked(visitorSupportChatAPI.get).mockRejectedValueOnce({ status: 429, retry_after_seconds: 120 }).mockResolvedValue(initial)
    const options = { props: { state }, global: { plugins: plugins() } }
    const first = mount(SupportLiveChat, options)
    await flushPromises()
    first.unmount()
    const second = mount(SupportLiveChat, options)
    await flushPromises()
    expect(visitorSupportChatAPI.get).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(119999)
    expect(visitorSupportChatAPI.get).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(visitorSupportChatAPI.get).toHaveBeenCalledTimes(2)
    expect(second.text()).toContain('Please help with my request')
  })

  it('does not carry a guest cooldown into a different signed-in identity', async () => {
    vi.useFakeTimers()
    const state = reactive(createSupportChatDraft())
    vi.mocked(visitorSupportChatAPI.get).mockRejectedValue({ status: 429, retry_after_seconds: 120 })
    const first = mount(SupportLiveChat, { props: { state }, global: { plugins: plugins() } })
    await flushPromises()
    first.unmount()
    vi.mocked(accountSupportChatAPI.get).mockResolvedValue(signedIn)
    const account = mount(SupportLiveChat, { props: { accountId: 42, accessToken: 'new-token', state: createSupportChatDraft() }, global: { plugins: plugins() } })
    await flushPromises()
    expect(accountSupportChatAPI.get).toHaveBeenCalledTimes(1)
    expect(account.text()).toContain('Please help with my request')
  })

  it('blocks reply to a soft-deleted account while preserving its historical number and close action', async () => {
    const deleted = { ...signedIn, conversation: { ...signedIn.conversation, account_unavailable: true } }
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [deleted.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(deleted)
    const view = mountDesk()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    expect(view.get('.support-chat-desk__detail-head').text()).toContain('This account has been deleted')
    expect(view.get(conversationHeading).text()).toContain('#42')
    expect(view.find(field).exists()).toBe(false)
    expect(view.get('.support-chat-desk__detail-head').find('[data-testid="support-chat-end"]').exists()).toBe(true)
  })

  it('does not mark an incoming message read while the operator is reading history', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
    let incoming = false
    const old = { ...claimed, conversation: { ...claimed.conversation, unread: false, admin_read_through: 23 } }
    const next = { ...claimed, conversation: { ...claimed.conversation, admin_read_through: 23 },
      messages: [{ id: 24, sender: 'visitor' as const, content: 'New unseen question', created_at: at }] }
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [old.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockImplementation(async () => incoming ? next : old)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    const view = mountDesk()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    const scroll = view.get('.support-chat-transcript').element as HTMLElement
    Object.defineProperty(scroll, 'scrollHeight', { configurable: true, get: () => 2000 })
    Object.defineProperty(scroll, 'clientHeight', { configurable: true, get: () => 200 })
    scroll.scrollTop = 0
    incoming = true
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(scroll.scrollTop).toBe(0)
    expect(adminSupportChatAPI.read).not.toHaveBeenCalled()
    expect(view.find('[data-testid="support-chat-new-messages"]').exists()).toBe(true)
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    scroll.scrollTop = 1800
    await view.get('.support-chat-transcript').trigger('scroll')
    expect(adminSupportChatAPI.read).not.toHaveBeenCalled()
    hidden.mockRestore()
    await view.get('[data-testid="support-chat-new-messages"]').trigger('click')
    await flushPromises()
    expect(adminSupportChatAPI.read).toHaveBeenCalledWith(17, 24, expect.any(AbortSignal), 9)
    expect(view.find('[data-testid="support-chat-new-messages"]').exists()).toBe(false)
  })

  it('discards staff drafts when the signed-in administrator changes', async () => {
    const other = { ...claimed, conversation: { ...claimed.conversation, id: 18 } }
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({items:[claimed.conversation,other.conversation],has_more:false})
    vi.mocked(adminSupportChatAPI.get).mockImplementation(async id => id === 17 ? claimed : other)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    const view = mountDesk()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    await view.get(field).setValue('Private staff draft')
    await view.get('[data-testid="support-chat-conversation-18"]').trigger('click')
    await flushPromises()
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue({ ...claimed, conversation: { ...claimed.conversation, assignee: colleague } })
    useAuthStore().user = { ...accountFixture(10, 'Morgan', 'second@example.test'), role: 'admin' }
    await flushPromises()
    expect(view.find(field).exists()).toBe(false)
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    expect(view.get<HTMLTextAreaElement>(field).element.value).toBe('')
  })

  it('preserves the send identity through panel remounts after an uncertain response', async () => {
    const state = reactive(createSupportChatDraft())
    vi.mocked(visitorSupportChatAPI.get).mockResolvedValue(initial)
    vi.mocked(visitorSupportChatAPI.send).mockRejectedValueOnce(new Error('response lost')).mockResolvedValue(undefined)
    let view = mount(SupportLiveChat, { props: { state }, global: { plugins: plugins() } })
    await flushPromises()
    await view.get(field).setValue('Uncertain delivery')
    await view.get('form').trigger('submit')
    await flushPromises()
    const firstID = vi.mocked(visitorSupportChatAPI.send).mock.calls[0][0].client_id
    view.unmount()
    view = mount(SupportLiveChat, { props: { state }, global: { plugins: plugins() } })
    await flushPromises()
    expect(view.get<HTMLTextAreaElement>(field).element.value).toBe('Uncertain delivery')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(visitorSupportChatAPI.send).mock.calls[1][0].client_id).toBe(firstID)
    expect(view.get<HTMLTextAreaElement>(field).element.value).toBe('')
  })

  it('clears a saved draft and pending send when another device opens a new conversation', async () => {
    const state = reactive({ ...createSupportChatDraft(), draft: 'Old thread only', conversationID: 16,
      retry: { client_id: 'old-retry', content: 'Old thread only', conversation_id: 16 } })
    vi.mocked(visitorSupportChatAPI.get).mockResolvedValue(initial)
    const view = mount(SupportLiveChat, { props: { state }, global: { plugins: plugins() } })
    await flushPromises()
    expect(view.get<HTMLTextAreaElement>(field).element.value).toBe('')
    expect(state.retry).toBeUndefined()
  })

  it('keeps the expiry explanation and close action but removes the reply form', async () => {
    const expired = { ...claimed, conversation: { ...claimed.conversation, visitor_expired: true } }
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [expired.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(expired)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    const view = mountDesk()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    expect(view.text()).toContain('This visitor session expired')
    expect(view.find(field).exists()).toBe(false)
    expect(view.find('[data-testid="support-chat-end"]').exists()).toBe(true)
  })

  it('restores staff drafts and retry IDs only to their original conversation', async () => {
    const other = { ...claimed, conversation: { ...claimed.conversation, id: 18 } }
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({ items: [claimed.conversation, other.conversation], has_more: false })
    vi.mocked(adminSupportChatAPI.get).mockImplementation(async id => id === 17 ? claimed : other)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    vi.mocked(adminSupportChatAPI.send).mockRejectedValueOnce(new Error('response lost')).mockResolvedValue(undefined)
    const view = mountDesk()
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    await view.get(field).setValue('Reply to seventeen')
    await view.get('form').trigger('submit')
    await flushPromises()
    const id = vi.mocked(adminSupportChatAPI.send).mock.calls[0][1].client_id
    await view.get('[data-testid="support-chat-conversation-18"]').trigger('click')
    await flushPromises()
    expect(view.get<HTMLTextAreaElement>(field).element.value).toBe('')
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    expect(view.get<HTMLTextAreaElement>(field).element.value).toBe('Reply to seventeen')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(adminSupportChatAPI.send).mock.calls[1][1].client_id).toBe(id)
  })

  it('shows the latest staff author independently of the loaded message page', async () => {
    const recent = { ...claimed, has_older: true,
      latest_admin_reply: {id:50, sender:'admin' as const, content:'Earlier reply', created_at:at, admin_sender:{id:9,email:'staff@example.test'}},
      messages: Array.from({length:50}, (_,i) => ({id:i+51, sender:'visitor' as const, content:'follow up', created_at:at})) }
    vi.mocked(adminSupportChatAPI.list).mockResolvedValue({items:[claimed.conversation],has_more:false})
    vi.mocked(adminSupportChatAPI.get).mockResolvedValue(recent)
    vi.mocked(adminSupportChatAPI.read).mockResolvedValue(undefined)
    const view = mountDesk(document.body)
    await flushPromises()
    await view.get('[data-testid="support-chat-conversation-17"]').trigger('click')
    await flushPromises()
    await view.get('[data-testid="support-chat-details-toggle"]').trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="support-chat-latest-reply-author"]')?.textContent).toContain('staff@example.test')
  })
})

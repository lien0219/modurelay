import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, ref } from 'vue'
import type { ReplaceGroupUserWhitelistRequest } from '@/api/admin/groupUserWhitelist'

const { getConfig, resolveEmails, replaceConfig } = vi.hoisted(() => ({
  getConfig: vi.fn(),
  resolveEmails: vi.fn(),
  replaceConfig: vi.fn(),
}))

vi.mock('@/api/admin/groupUserWhitelist', () => ({
  getGroupUserWhitelist: getConfig,
  resolveGroupUserWhitelistEmails: resolveEmails,
  replaceGroupUserWhitelist: replaceConfig,
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) => {
        if (key === 'admin.groups.userWhitelist.memberCount') return `${params?.count} members`
        return key
      },
    }),
  }
})

import GroupUserWhitelistEditor from '../GroupUserWhitelistEditor.vue'

const config = (overrides: Record<string, unknown> = {}) => ({
  group_id: 1,
  whitelist_enabled: false,
  revision: 3,
  users: [
    { id: 10, email: 'existing@example.com', status: 'active' },
  ],
  ...overrides,
})

const deferred = <T,>() => {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

const editorAPI = (wrapper: ReturnType<typeof mount>) => wrapper.vm as unknown as {
  prepare: () => ReplaceGroupUserWhitelistRequest | null | undefined
  handleSubmitError: (error: unknown) => void
}

const mountEditor = async (groupId = 1) => {
  const wrapper = mount(GroupUserWhitelistEditor, { props: { groupId } })
  await flushPromises()
  return wrapper
}

describe('GroupUserWhitelistEditor', () => {
  beforeEach(() => {
    getConfig.mockReset().mockResolvedValue(config())
    resolveEmails.mockReset()
    replaceConfig.mockReset()
  })

  it('keeps edits local and prepares them for the parent update button', async () => {
    const wrapper = await mountEditor()
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')

    expect(wrapper.find('[data-testid="group-user-whitelist-save"]').exists()).toBe(false)
    expect(replaceConfig).not.toHaveBeenCalled()
    const editor = wrapper.vm as unknown as { prepare: () => unknown }
    expect(editor.prepare()).toEqual({ whitelist_enabled: true, revision: 3, user_ids: [10] })
  })

  it('can prepare a new group whitelist without creating or loading a group first', async () => {
    const wrapper = mount(GroupUserWhitelistEditor)
    await flushPromises()
    expect(getConfig).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    await wrapper.get('[data-testid="group-user-whitelist-emails"]').setValue(' Alice@Example.com ')

    const editor = wrapper.vm as unknown as { prepare: () => unknown }
    expect(editor.prepare()).toEqual({
      whitelist_enabled: true, revision: 0, user_ids: [], emails: ['alice@example.com'],
    })
    expect(replaceConfig).not.toHaveBeenCalled()
  })

  it('normalizes batch emails, resolves them, and deduplicates members by ID', async () => {
    resolveEmails.mockResolvedValue([
      { id: 10, email: 'existing@example.com', status: 'active' },
      { id: 11, email: 'alice@example.com', status: 'active' },
      { id: 12, email: 'bob@example.com', status: 'inactive' },
    ])
    const wrapper = await mountEditor()

    await wrapper.get('[data-testid="group-user-whitelist-emails"]').setValue(
      ' Alice@example.com, bob@example.com\nalice@example.com ',
    )
    await wrapper.get('[data-testid="group-user-whitelist-resolve"]').trigger('click')
    await flushPromises()

    expect(resolveEmails).toHaveBeenCalledWith(
      1,
      ['alice@example.com', 'bob@example.com'],
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    )
    expect(wrapper.findAll('[data-testid="group-user-whitelist-user"]')).toHaveLength(3)
    expect(wrapper.text()).toContain('bob@example.com')
  })

  it('keeps the current member list unchanged when email resolution fails', async () => {
    resolveEmails.mockRejectedValue({ message: 'Unknown user' })
    const wrapper = await mountEditor()

    await wrapper.get('[data-testid="group-user-whitelist-emails"]').setValue('missing@example.com')
    await wrapper.get('[data-testid="group-user-whitelist-resolve"]').trigger('click')
    await flushPromises()

    expect(wrapper.findAll('[data-testid="group-user-whitelist-user"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="group-user-whitelist-error"]').text()).toContain('Unknown user')
  })

  it('retains members when disabled and prepares the complete ID-based membership', async () => {
    getConfig.mockResolvedValue(config({ whitelist_enabled: true }))
    const wrapper = await mountEditor()
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    expect(wrapper.findAll('[data-testid="group-user-whitelist-user"]')).toHaveLength(1)
    expect(editorAPI(wrapper).prepare()).toEqual({ whitelist_enabled: false, revision: 3, user_ids: [10] })
    expect(replaceConfig).not.toHaveBeenCalled()
  })

  it('blocks parent submission when an enabled whitelist has no members', async () => {
    getConfig.mockResolvedValue(config({ users: [] }))
    const wrapper = await mountEditor()
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    expect(editorAPI(wrapper).prepare()).toBeNull()
    expect(wrapper.get('[data-testid="group-user-whitelist-empty-error"]').attributes('aria-live')).toBe('polite')
  })

  it('shows a reload path after an optimistic revision conflict', async () => {
    const wrapper = await mountEditor()
    editorAPI(wrapper).handleSubmitError({ reason: 'GROUP_USER_WHITELIST_CONFLICT' })
    await flushPromises()
    expect(wrapper.get('[data-testid="group-user-whitelist-conflict"]').exists()).toBe(true)
    expect(editorAPI(wrapper).prepare()).toBeNull()
    await wrapper.get('[data-testid="group-user-whitelist-reload"]').trigger('click')
    await flushPromises()
    expect(getConfig).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="group-user-whitelist-conflict"]').exists()).toBe(false)
  })

  it('keeps the conflict lock after editing the draft', async () => {
    resolveEmails.mockResolvedValue([{ id: 11, email: 'added@example.com', status: 'active' }])
    const wrapper = await mountEditor()
    editorAPI(wrapper).handleSubmitError({ reason: 'GROUP_USER_WHITELIST_CONFLICT' })
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    await wrapper.get('[data-testid="group-user-whitelist-emails"]').setValue('added@example.com')
    await wrapper.get('[data-testid="group-user-whitelist-resolve"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="group-user-whitelist-remove-10"]').trigger('click')
    expect(editorAPI(wrapper).prepare()).toBeNull()
    expect(wrapper.findAll('[data-testid="group-user-whitelist-user"]')).toHaveLength(1)
  })

  it('omits an unchanged policy and blocks an unavailable policy', async () => {
    const wrapper = await mountEditor()
    expect(editorAPI(wrapper).prepare()).toBeUndefined()
    getConfig.mockRejectedValue({ message: 'Load failed' })
    await wrapper.setProps({ groupId: 2 })
    await flushPromises()
    expect(editorAPI(wrapper).prepare()).toBeNull()
  })

  it('supports read-only email preview before group creation', async () => {
    resolveEmails.mockResolvedValue([{ id: 11, email: 'alice@example.com', status: 'active' }])
    const wrapper = mount(GroupUserWhitelistEditor)
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    await wrapper.get('[data-testid="group-user-whitelist-emails"]').setValue('alice@example.com')
    await wrapper.get('[data-testid="group-user-whitelist-resolve"]').trigger('click')
    await flushPromises()
    expect(resolveEmails).toHaveBeenCalledWith(undefined, ['alice@example.com'], expect.any(Object))
    expect(editorAPI(wrapper).prepare()).toEqual({ whitelist_enabled: true, revision: 0, user_ids: [11] })
    expect(replaceConfig).not.toHaveBeenCalled()
  })

  it('preserves an unchanged enabled policy after its last member was deleted', async () => {
    getConfig.mockResolvedValue(config({ whitelist_enabled: true, users: [] }))
    const wrapper = await mountEditor()
    expect(editorAPI(wrapper).prepare()).toBeUndefined()
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    expect(editorAPI(wrapper).prepare()).toEqual({ whitelist_enabled: false, revision: 3, user_ids: [] })
  })

  it('keeps member controls disabled while the parent submits', async () => {
    const wrapper = await mountEditor()
    await wrapper.setProps({ disabled: true })
    expect(wrapper.get('[data-testid="group-user-whitelist-toggle"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="group-user-whitelist-remove-10"]').attributes('disabled')).toBeDefined()
  })

  it('does not interpret a read failure as a disabled whitelist', async () => {
    getConfig.mockRejectedValue({ message: 'Load failed' })
    const wrapper = await mountEditor()

    expect(wrapper.get('[data-testid="group-user-whitelist-load-error"]').text()).toContain('Load failed')
    expect(wrapper.find('[data-testid="group-user-whitelist-toggle"]').exists()).toBe(false)
  })

  it('ignores stale loads and aborts pending work when the group changes', async () => {
    const first = deferred<ReturnType<typeof config>>()
    const second = deferred<ReturnType<typeof config>>()
    getConfig.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)
    const wrapper = mount(GroupUserWhitelistEditor, { props: { groupId: 1 } })
    const firstSignal = getConfig.mock.calls[0][1].signal as AbortSignal

    await wrapper.setProps({ groupId: 2 })
    expect(firstSignal.aborted).toBe(true)
    first.resolve(config({ group_id: 1, users: [{ id: 21, email: 'stale@example.com', status: 'active' }] }))
    second.resolve(config({ group_id: 2, users: [{ id: 22, email: 'fresh@example.com', status: 'active' }] }))
    await flushPromises()

    expect(wrapper.text()).toContain('fresh@example.com')
    expect(wrapper.text()).not.toContain('stale@example.com')
  })

  it('ignores a pending email resolution after the group changes', async () => {
    getConfig.mockImplementation((groupId: number) =>
      Promise.resolve(config({
        group_id: groupId,
        users: groupId === 2
          ? [{ id: 22, email: 'fresh@example.com', status: 'active' }]
          : [{ id: 10, email: 'existing@example.com', status: 'active' }],
      })),
    )
    const pendingResolve = deferred<Array<{ id: number; email: string; status: string }>>()
    resolveEmails.mockReturnValue(pendingResolve.promise)
    const wrapper = await mountEditor()

    await wrapper.get('[data-testid="group-user-whitelist-emails"]').setValue('stale@example.com')
    await wrapper.get('[data-testid="group-user-whitelist-resolve"]').trigger('click')
    const signal = resolveEmails.mock.calls[0][2].signal as AbortSignal
    await wrapper.setProps({ groupId: 2 })
    expect(signal.aborted).toBe(true)
    pendingResolve.resolve([{ id: 21, email: 'stale@example.com', status: 'active' }])
    await flushPromises()

    expect(wrapper.text()).toContain('fresh@example.com')
    expect(wrapper.text()).not.toContain('stale@example.com')
  })

  it('aborts its request on unmount', () => {
    const pending = deferred<ReturnType<typeof config>>()
    getConfig.mockReturnValue(pending.promise)
    const wrapper = mount(GroupUserWhitelistEditor, { props: { groupId: 1 } })
    const signal = getConfig.mock.calls[0][1].signal as AbortSignal

    wrapper.unmount()
    expect(signal.aborted).toBe(true)
  })

  it('uses button actions without submitting the parent group form', async () => {
    const submits = ref(0)
    const Host = defineComponent({
      components: { GroupUserWhitelistEditor },
      setup: () => ({ submits }),
      template: '<form @submit.prevent="submits++"><GroupUserWhitelistEditor :group-id="1" /></form>',
    })
    const wrapper = mount(Host)
    await flushPromises()

    expect(wrapper.findAll('button').every((button) => button.attributes('type') === 'button')).toBe(true)
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    expect(submits.value).toBe(0)
    expect(replaceConfig).not.toHaveBeenCalled()
  })
})

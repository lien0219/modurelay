import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import type { AdminGroup } from '@/types'
import GroupsView from '../GroupsView.vue'

const {
  getWhitelistConfig,
  resolveWhitelistEmails,
  saveCreatedGroup,
  saveUpdatedGroup,
  listGroups,
  getAllGroups,
  getModelAllowlistCandidates,
  getUsageSummary,
  getCapacitySummary,
  getWhitelistSummaries,
  getLiveCapability,
  listAccounts,
  showError,
  showSuccess,
  isCurrentStep,
  nextStep,
  authState,
} = vi.hoisted(() => ({
  getWhitelistConfig: vi.fn(),
  resolveWhitelistEmails: vi.fn(),
  saveCreatedGroup: vi.fn(),
  saveUpdatedGroup: vi.fn(),
  listGroups: vi.fn(),
  getAllGroups: vi.fn(),
  getModelAllowlistCandidates: vi.fn(),
  getUsageSummary: vi.fn(),
  getCapacitySummary: vi.fn(),
  getWhitelistSummaries: vi.fn(),
  getLiveCapability: vi.fn(),
  listAccounts: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  isCurrentStep: vi.fn(),
  nextStep: vi.fn(),
  authState: { isSimpleMode: false },
}))

const messages: Record<string, string> = {
  'admin.groups.columnSettings': 'Column Settings',
  'admin.groups.columns.name': 'Name',
  'admin.groups.columns.id': 'ID',
  'admin.groups.columns.platform': 'Platform',
  'admin.groups.columns.billingType': 'Billing Type',
  'admin.groups.columns.rateMultiplier': 'Rate Multiplier',
  'admin.groups.columns.type': 'Type',
  'admin.groups.columns.accounts': 'Accounts',
  'admin.groups.columns.capacity': 'Capacity',
  'admin.groups.columns.usage': 'Usage',
  'admin.groups.columns.status': 'Status',
  'admin.groups.columns.userWhitelist': 'User Whitelist',
  'admin.groups.columns.actions': 'Actions',
  'admin.groups.usageToday': 'Today',
  'admin.groups.usageYesterday': 'Yesterday',
  'admin.groups.usageTotal': 'Total',
}

vi.mock('@/api/admin', () => ({
  adminAPI: {
    groups: {
      list: listGroups,
      getAll: getAllGroups,
      getModelAllowlistCandidates,
      getUsageSummary,
      getCapacitySummary,
      getLiveCapability,
      create: saveCreatedGroup,
      update: saveUpdatedGroup,
      delete: vi.fn(),
      updateSortOrder: vi.fn(),
    },
    accounts: {
      list: listAccounts,
    },
  },
}))

vi.mock('@/api/admin/groupUserWhitelist', () => ({
  getGroupUserWhitelistSummaries: getWhitelistSummaries,
  getGroupUserWhitelist: getWhitelistConfig,
  resolveGroupUserWhitelistEmails: resolveWhitelistEmails,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState,
}))

vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({
    isCurrentStep,
    nextStep,
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) => {
        if (key === 'admin.groups.userWhitelist.summaryOn') return `On ${params?.count}`
        return messages[key] ?? key
      },
    }),
  }
})

const createGroup = (overrides: Partial<AdminGroup> = {}): AdminGroup => ({
  id: 1,
  name: 'Core Anthropic',
  description: null,
  platform: 'anthropic',
  rate_multiplier: 1,
  rpm_limit: 0,
  is_exclusive: false,
  status: 'active',
  subscription_type: 'standard',
  daily_limit_usd: null,
  weekly_limit_usd: null,
  monthly_limit_usd: null,
  allow_image_generation: false,
  image_rate_independent: false,
  image_rate_multiplier: 1,
  image_price_1k: null,
  image_price_2k: null,
  image_price_4k: null,
  image_price_8k: null,
  claude_code_only: false,
  fallback_group_id: null,
  fallback_group_id_on_invalid_request: null,
  allow_messages_dispatch: false,
  default_mapped_model: '',
  messages_dispatch_model_config: undefined,
  require_oauth_only: false,
  require_privacy_set: false,
  created_at: '2026-07-01T00:00:00Z',
  updated_at: '2026-07-01T00:00:00Z',
  model_routing: null,
  model_routing_enabled: false,
  mcp_xml_inject: true,
  supported_model_scopes: [],
  account_count: 3,
  active_account_count: 2,
  rate_limited_account_count: 1,
  model_allowlist: undefined,
  sort_order: 10,
  ...overrides,
})

const AppLayoutStub = {
  template: '<div><slot /></div>',
}

const TablePageLayoutStub = {
  template: `
    <div>
      <slot name="filters" />
      <slot name="table" />
      <slot name="pagination" />
    </div>
  `,
}

const DataTableStub = {
  props: ['columns', 'data'],
  emits: ['sort'],
  template: `
    <div>
      <div data-test="columns">{{ columns.map((col) => col.key).join(',') }}</div>
      <div data-test="rows">{{ data.map((row) => row.name).join(',') }}</div>
      <div v-if="data.length" data-test="usage-cell">
        <slot name="cell-usage" :row="data[0]" />
      </div>
      <div v-if="data.length" data-test="whitelist-cell">
        <slot name="cell-user_whitelist" :row="data[0]" />
      </div>
      <div v-for="row in data" :key="row.id" data-test="actions-cell">
        <slot name="cell-actions" :row="row" />
      </div>
    </div>
  `,
}

const SelectStub = {
  props: ['modelValue', 'options', 'placeholder'],
  emits: ['update:modelValue', 'change'],
  template: `
    <select
      :value="modelValue"
      @change="$emit('update:modelValue', $event.target.value); $emit('change')"
    >
      <option v-for="option in options" :key="String(option.value)" :value="option.value">
        {{ option.label }}
      </option>
    </select>
  `,
}

const BaseDialogStub = {
  props: ['show'],
  template: '<div v-if="show"><slot /><slot name="footer" /></div>',
}

const IconStub = {
  props: ['name'],
  template: '<span data-test="icon">{{ name }}</span>',
}

const mountView = async () => {
  const wrapper = mount(GroupsView, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub,
        TablePageLayout: TablePageLayoutStub,
        DataTable: DataTableStub,
        Pagination: true,
        BaseDialog: BaseDialogStub,
        ConfirmDialog: true,
        EmptyState: true,
        Select: SelectStub,
        PlatformIcon: true,
        Icon: IconStub,
        GroupCapacityBadge: true,
        GroupRateMultipliersModal: true,
        GroupRPMOverridesModal: true,
        VueDraggable: { template: '<div><slot /></div>' },
      },
    },
  })
  await flushPromises()
  return wrapper
}

const columnKeys = (wrapper: ReturnType<typeof mount>) =>
  wrapper.get('[data-test="columns"]').text().split(',').filter(Boolean)

const openColumnSettings = async (wrapper: ReturnType<typeof mount>) => {
  await wrapper.get('button[title="Column Settings"]').trigger('click')
}

const clickColumnToggle = async (wrapper: ReturnType<typeof mount>, label: string) => {
  const button = wrapper
    .findAll('button')
    .find((item) => item.text().includes(label))
  expect(button, `column toggle ${label}`).toBeTruthy()
  await button!.trigger('click')
  await flushPromises()
}

describe('admin GroupsView column settings', () => {
  beforeEach(() => {
    localStorage.clear()

    getWhitelistConfig.mockReset().mockResolvedValue({
      group_id: 1, whitelist_enabled: false, revision: 3,
      users: [{ id: 10, email: 'member@example.com', status: 'active' }],
    })
    resolveWhitelistEmails.mockReset()
    saveCreatedGroup.mockReset().mockResolvedValue(createGroup())
    saveUpdatedGroup.mockReset().mockResolvedValue(createGroup())
    listGroups.mockReset()
    getAllGroups.mockReset()
    getModelAllowlistCandidates.mockReset()
    getUsageSummary.mockReset()
    getCapacitySummary.mockReset()
    getWhitelistSummaries.mockReset()
    getLiveCapability.mockReset()
    listAccounts.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
    isCurrentStep.mockReset()
    nextStep.mockReset()
    authState.isSimpleMode = false

    listGroups.mockResolvedValue({
      items: [createGroup()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getAllGroups.mockResolvedValue([])
    getModelAllowlistCandidates.mockResolvedValue([])
    getUsageSummary.mockResolvedValue([])
    getCapacitySummary.mockResolvedValue([])
    getWhitelistSummaries.mockResolvedValue([])
    getLiveCapability.mockResolvedValue({ supported: false })
    listAccounts.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 0 })
    isCurrentStep.mockReturnValue(false)
  })

  it('does not call advanced group APIs or expose the exclusive filter in simple mode', async () => {
    authState.isSimpleMode = true
    const wrapper = await mountView()

    expect(getLiveCapability).not.toHaveBeenCalled()
    expect(getModelAllowlistCandidates).not.toHaveBeenCalled()
    expect(getUsageSummary).not.toHaveBeenCalled()
    expect(getCapacitySummary).not.toHaveBeenCalled()
    expect(listGroups).toHaveBeenCalledWith(
      expect.any(Number),
      expect.any(Number),
      expect.objectContaining({ is_exclusive: undefined }),
      expect.anything(),
    )
    expect(wrapper.find('select').text()).not.toContain('admin.groups.allGroups')
  })

  afterEach(() => {
    localStorage.clear()
  })

  it('hides the id column by default while keeping other group columns visible', async () => {
    const wrapper = await mountView()

    expect(columnKeys(wrapper)).toEqual([
      'name',
      'platform',
      'billing_type',
      'rate_multiplier',
      'is_exclusive',
      'account_count',
      'capacity',
      'usage',
      'status',
      'actions',
    ])
    expect(localStorage.getItem('group-hidden-columns')).toBe(JSON.stringify(['id', 'user_whitelist']))
    expect(localStorage.getItem('group-column-settings-version')).toBe('3')
    expect(getWhitelistSummaries).not.toHaveBeenCalled()
  })

  it('applies saved hidden columns on mount and ignores unknown keys', async () => {
    localStorage.setItem(
      'group-hidden-columns',
      JSON.stringify(['usage', 'capacity', 'removed_column', 'name', 'actions']),
    )
    localStorage.setItem('group-column-settings-version', '3')

    const wrapper = await mountView()

    expect(columnKeys(wrapper)).toEqual([
      'name',
      'id',
      'platform',
      'billing_type',
      'rate_multiplier',
      'is_exclusive',
      'account_count',
      'user_whitelist',
      'status',
      'actions',
    ])
  })

  it('auto-hides new default-hidden columns for existing saved column prefs after version bump', async () => {
    localStorage.setItem('group-hidden-columns', JSON.stringify(['usage']))
    // No version key → treated as version 1, migrate to 2 and hide id.

    const wrapper = await mountView()

    expect(columnKeys(wrapper)).toEqual([
      'name',
      'platform',
      'billing_type',
      'rate_multiplier',
      'is_exclusive',
      'account_count',
      'capacity',
      'status',
      'actions',
    ])
    expect(JSON.parse(localStorage.getItem('group-hidden-columns')!)).toEqual(
      expect.arrayContaining(['usage', 'id']),
    )
    expect(JSON.parse(localStorage.getItem('group-hidden-columns')!)).toEqual(
      expect.arrayContaining(['usage', 'id', 'user_whitelist']),
    )
    expect(localStorage.getItem('group-column-settings-version')).toBe('3')
  })

  it('toggles a column and persists hidden column keys', async () => {
    const wrapper = await mountView()

    await openColumnSettings(wrapper)
    await clickColumnToggle(wrapper, 'Usage')

    expect(columnKeys(wrapper)).toEqual([
      'name',
      'platform',
      'billing_type',
      'rate_multiplier',
      'is_exclusive',
      'account_count',
      'capacity',
      'status',
      'actions',
    ])
    expect(JSON.parse(localStorage.getItem('group-hidden-columns')!)).toEqual(
      expect.arrayContaining(['id', 'usage']),
    )
  })

  it('can show the id column from column settings', async () => {
    const wrapper = await mountView()

    await openColumnSettings(wrapper)
    await clickColumnToggle(wrapper, 'ID')

    expect(columnKeys(wrapper)).toEqual([
      'name',
      'id',
      'platform',
      'billing_type',
      'rate_multiplier',
      'is_exclusive',
      'account_count',
      'capacity',
      'usage',
      'status',
      'actions',
    ])
    expect(localStorage.getItem('group-hidden-columns')).toBe(JSON.stringify(['user_whitelist']))
  })

  it('skips usage and capacity fetches until consuming columns are shown', async () => {
    localStorage.setItem(
      'group-hidden-columns',
      JSON.stringify(['billing_type', 'usage', 'capacity']),
    )

    const wrapper = await mountView()

    expect(getUsageSummary).not.toHaveBeenCalled()
    expect(getCapacitySummary).not.toHaveBeenCalled()

    await openColumnSettings(wrapper)
    await clickColumnToggle(wrapper, 'Usage')
    expect(getUsageSummary).toHaveBeenCalledTimes(1)
    expect(getUsageSummary).toHaveBeenCalledWith()
    expect(getCapacitySummary).not.toHaveBeenCalled()

    await clickColumnToggle(wrapper, 'Capacity')
    expect(getUsageSummary).toHaveBeenCalledTimes(1)
    expect(getCapacitySummary).toHaveBeenCalledTimes(1)
  })

  it('fetches and renders whitelist summaries only after the column is shown', async () => {
    getWhitelistSummaries.mockResolvedValue([
      { group_id: 1, whitelist_enabled: true, member_count: 2 },
    ])
    const wrapper = await mountView()

    expect(getWhitelistSummaries).not.toHaveBeenCalled()
    await openColumnSettings(wrapper)
    await clickColumnToggle(wrapper, 'User Whitelist')

    expect(getWhitelistSummaries).toHaveBeenCalledWith(
      [1],
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    )
    expect(wrapper.get('[data-test="whitelist-cell"]').text()).toContain('2')
  })

  it('shows the draft whitelist editor for creating and editing a group', async () => {
    const wrapper = await mountView()

    await wrapper.get('[data-tour="groups-create-btn"]').trigger('click')
    expect(wrapper.find('#create-group-form [data-testid="group-user-whitelist-editor"]').exists()).toBe(true)
    await wrapper.findAll('button').find((button) => button.text().includes('common.cancel'))!.trigger('click')

    const editButton = wrapper
      .findAll('button')
      .find((button) => button.text().includes('common.edit'))
    expect(editButton).toBeTruthy()
    await editButton!.trigger('click')
    await flushPromises()

    expect(wrapper.get('#edit-group-form [data-testid="group-user-whitelist-editor"]').text()).toContain('member@example.com')
  })

  it('renders yesterday usage between today and total', async () => {
    getUsageSummary.mockResolvedValue([
      { group_id: 1, today_cost: 1.25, yesterday_cost: 2.5, total_cost: 9.75 },
    ])

    const wrapper = await mountView()
    const text = wrapper.get('[data-test="usage-cell"]').text()

    expect(text).toContain('Today$1.25')
    expect(text).toContain('Yesterday$2.50')
    expect(text).toContain('Total$9.75')
    expect(text.indexOf('Today')).toBeLessThan(text.indexOf('Yesterday'))
    expect(text.indexOf('Yesterday')).toBeLessThan(text.indexOf('Total'))
  })

  it('creates a group with pending whitelist emails in one request', async () => {
    const wrapper = await mountView()
    await wrapper.get('[data-tour="groups-create-btn"]').trigger('click')
    await wrapper.get('#create-group-form input[type="text"]').setValue('New enterprise')
    await wrapper.get('#create-group-form [data-testid="group-user-whitelist-toggle"]').trigger('click')
    await wrapper.get('#create-group-form [data-testid="group-user-whitelist-emails"]').setValue(' Alice@Example.com ')
    await wrapper.get('#create-group-form').trigger('submit')
    await flushPromises()

    expect(saveCreatedGroup).toHaveBeenCalledTimes(1)
    expect(saveCreatedGroup).toHaveBeenCalledWith(expect.objectContaining({
      name: 'New enterprise',
      user_whitelist: { whitelist_enabled: true, revision: 0, user_ids: [], emails: ['alice@example.com'] },
    }))
    expect(resolveWhitelistEmails).not.toHaveBeenCalled()
    expect(wrapper.find('#create-group-form').exists()).toBe(false)
  })

  it('updates the group and draft membership using the same update button', async () => {
    const wrapper = await mountView()
    await wrapper.findAll('button').find((button) => button.text().includes('common.edit'))!.trigger('click')
    await flushPromises()
    await wrapper.get('#edit-group-form [data-testid="group-user-whitelist-toggle"]').trigger('click')
    expect(saveUpdatedGroup).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="group-user-whitelist-save"]').exists()).toBe(false)
    await wrapper.get('#edit-group-form').trigger('submit')
    await flushPromises()
    expect(saveUpdatedGroup).toHaveBeenCalledWith(1, expect.objectContaining({
      user_whitelist: { whitelist_enabled: true, revision: 3, user_ids: [10] },
    }))
    expect(wrapper.find('#edit-group-form').exists()).toBe(false)
  })

  it('discards unsaved whitelist changes when cancelling and reopening', async () => {
    const wrapper = await mountView()
    const edit = () => wrapper.findAll('button').find((button) => button.text().includes('common.edit'))!
    await edit().trigger('click')
    await flushPromises()
    await wrapper.get('#edit-group-form [data-testid="group-user-whitelist-toggle"]').trigger('click')
    await wrapper.get('#edit-group-form [data-testid="group-user-whitelist-remove-10"]').trigger('click')
    await wrapper.findAll('button').find((button) => button.text().includes('common.cancel'))!.trigger('click')
    await edit().trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="group-user-whitelist-toggle"]').attributes('aria-checked')).toBe('false')
    expect(wrapper.findAll('[data-testid="group-user-whitelist-user"]')).toHaveLength(1)
    expect(saveUpdatedGroup).not.toHaveBeenCalled()
  })

  it('retains the form on conflicts and reloads only the whitelist before retrying', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    saveUpdatedGroup.mockRejectedValueOnce({ reason: 'GROUP_USER_WHITELIST_CONFLICT', message: 'Conflict' })
    const wrapper = await mountView()
    await wrapper.findAll('button').find((button) => button.text().includes('common.edit'))!.trigger('click')
    await flushPromises()
    await wrapper.get('#edit-group-form input[type="text"]').setValue('Keep my group name')
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    await wrapper.get('#edit-group-form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[data-testid="group-user-whitelist-conflict"]').exists()).toBe(true)
    await wrapper.get('#edit-group-form').trigger('submit')
    await flushPromises()
    expect(saveUpdatedGroup).toHaveBeenCalledTimes(1)
    getWhitelistConfig.mockResolvedValueOnce({ group_id: 1, whitelist_enabled: true, revision: 4, users: [{ id: 12, email: 'fresh@example.com', status: 'active' }] })
    await wrapper.get('[data-testid="group-user-whitelist-reload"]').trigger('click')
    await flushPromises()
    expect((wrapper.get('#edit-group-form input[type="text"]').element as HTMLInputElement).value).toBe('Keep my group name')
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    await wrapper.get('#edit-group-form').trigger('submit')
    await flushPromises()
    expect(saveUpdatedGroup).toHaveBeenLastCalledWith(1, expect.objectContaining({
      name: 'Keep my group name', user_whitelist: { whitelist_enabled: false, revision: 4, user_ids: [12] },
    }))
  })

  it('blocks an empty enabled whitelist and preserves an unchanged policy', async () => {
    const wrapper = await mountView()
    await wrapper.get('[data-tour="groups-create-btn"]').trigger('click')
    await wrapper.get('#create-group-form input[type="text"]').setValue('Group')
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    await wrapper.get('#create-group-form').trigger('submit')
    expect(saveCreatedGroup).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="group-user-whitelist-toggle"]').trigger('click')
    await wrapper.get('#create-group-form').trigger('submit')
    await flushPromises()
    expect(saveCreatedGroup).toHaveBeenCalledTimes(1)
    expect(saveCreatedGroup.mock.calls[0][0]).not.toHaveProperty('user_whitelist')
  })
})

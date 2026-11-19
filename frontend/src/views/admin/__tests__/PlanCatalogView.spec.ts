import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import Select from '@/components/common/Select.vue'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import type { PlanCatalogItem } from '@/types/planCatalog'
import PlanCatalogView from '../PlanCatalogView.vue'

const { catalog, getAllGroups } = vi.hoisted(() => ({
  catalog: { list: vi.fn(), create: vi.fn(), update: vi.fn(), delete: vi.fn() },
  getAllGroups: vi.fn(),
}))

vi.mock('@/api/admin/planCatalog', () => ({ adminPlanCatalogAPI: catalog }))
vi.mock('@/api/admin/groups', () => ({
  groupsAPI: { getAll: getAllGroups },
  default: { getAll: getAllGroups },
}))
vi.mock('vue-i18n', async importOriginal => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string, values?: { value?: string }) => values?.value ? `${key}: ${values.value}` : key }),
  }
})

const plan: PlanCatalogItem = {
  id: 11, name: 'Team plan', subtitle: 'For growing teams', description: 'Full plan description',
  price: '29.5000', original_price: '49.0000', currency: 'USD', billing_period: 'quarterly',
  badge: 'Popular', accent: 'rose', group_name: 'OpenAI Pool', provider: 'openai',
  rate_multiplier: '0.7500', daily_limit_usd: '12.5000', weekly_limit_usd: '70.0000', monthly_limit_usd: null,
  benefits: ['API access', 'Team tools'], payment_url: 'https://payments.example.com/team',
  is_published: false, is_featured: true, sort_order: 2,
  created_at: '2026-11-18T00:00:00Z', updated_at: '2026-11-18T00:00:00Z',
}

const groups = [
  { id: 1, name: 'OpenAI Pool', platform: 'openai', status: 'active', subscription_type: 'standard' },
  { id: 2, name: 'Gemini Pool', platform: 'gemini', status: 'active', subscription_type: 'subscription' },
  { id: 3, name: 'Composite Pool', platform: 'composite', status: 'active', subscription_type: 'standard' },
  { id: 4, name: 'Disabled Pool', platform: 'openai', status: 'inactive', subscription_type: 'subscription' },
]

const mounted: VueWrapper[] = []
function mountView() {
  const wrapper = mount(PlanCatalogView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        TablePageLayout: { template: '<div><slot name="heading" /><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>' },
        DataTable: {
          name: 'DataTable',
          props: ['data', 'columns'],
          template: '<div><div v-for="row in data" :key="row.id"><slot name="cell-actions" :row="row" /></div></div>',
        },
        BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' },
        Pagination: true,
        Icon: true,
        Teleport: true,
      },
    },
  })
  mounted.push(wrapper)
  return wrapper
}

async function clickButton(wrapper: VueWrapper, text: string) {
  const button = wrapper.findAll('button').find(button => button.text() === text)
  expect(button, `button ${text}`).toBeDefined()
  await button!.trigger('click')
  await flushPromises()
}

function resourceSelect(wrapper: VueWrapper, id: string) {
  const select = wrapper.findAllComponents(Select).find(component => component.props('id') === id)
  expect(select, `shared Select ${id}`).toBeDefined()
  return select!
}

async function selectValue(wrapper: VueWrapper, id: string, value: string) {
  resourceSelect(wrapper, id).vm.$emit('update:modelValue', value)
  await flushPromises()
}

describe('admin plan catalog resource configuration', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    catalog.list.mockResolvedValue({ data: [plan] })
    catalog.create.mockResolvedValue({ data: plan })
    catalog.update.mockResolvedValue({ data: plan })
    getAllGroups.mockResolvedValue(groups)
  })

  afterEach(() => {
    for (const wrapper of mounted.splice(0)) wrapper.unmount()
  })

  it('offers registered providers and reveals only active matching groups after a provider is selected', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(getAllGroups).not.toHaveBeenCalled()
    await clickButton(wrapper, 'planCatalog.newPlan')
    expect(resourceSelect(wrapper, 'plan-catalog-provider').props('options')).toEqual([
      { value: '', label: 'planCatalog.editor.providerPlaceholder' },
      ...CONCRETE_PLATFORM_OPTIONS,
    ])
    expect(wrapper.findAllComponents(Select).some(component => component.props('id') === 'plan-catalog-group')).toBe(false)
    await selectValue(wrapper, 'plan-catalog-provider', 'openai')
    const options = resourceSelect(wrapper, 'plan-catalog-group').props('options') as Array<{ value: string }>
    expect(options.map(option => option.value)).toEqual(['', 'OpenAI Pool', 'Composite Pool'])
    expect(getAllGroups).toHaveBeenCalledTimes(1)
  })

  it('clears an incompatible group when switching providers while retaining a compatible composite group', async () => {
    const wrapper = mountView()
    await flushPromises()
    await clickButton(wrapper, 'common.edit')
    await selectValue(wrapper, 'plan-catalog-provider', 'gemini')
    expect(resourceSelect(wrapper, 'plan-catalog-group').props('modelValue')).toBe('')
    await selectValue(wrapper, 'plan-catalog-group', 'Composite Pool')
    await selectValue(wrapper, 'plan-catalog-provider', 'openai')
    expect(resourceSelect(wrapper, 'plan-catalog-group').props('modelValue')).toBe('Composite Pool')
    expect(getAllGroups).toHaveBeenCalledTimes(1)
  })

  it('preserves legacy resource strings and every existing numerical, visual, and payment field when saved', async () => {
    const savedPlan = { ...plan, provider: 'Legacy vendor', group_name: 'Retired group' }
    catalog.list.mockResolvedValue({ data: [savedPlan] })
    const wrapper = mountView()
    await flushPromises()
    await clickButton(wrapper, 'common.edit')
    expect(resourceSelect(wrapper, 'plan-catalog-provider').props('modelValue')).toBe('Legacy vendor')
    expect(resourceSelect(wrapper, 'plan-catalog-group').props('options')).toContainEqual({
      value: 'Retired group', label: 'planCatalog.editor.savedValue: Retired group',
    })
    await wrapper.get('#plan-catalog-form').trigger('submit')
    await flushPromises()
    const { id, created_at: _createdAt, updated_at: _updatedAt, ...payload } = savedPlan
    expect(catalog.update).toHaveBeenCalledWith(id, payload)
  })

  it('shows group load errors, retains the original values, and allows retry without overwriting them', async () => {
    getAllGroups.mockRejectedValueOnce(new Error('Offline'))
    const wrapper = mountView()
    await flushPromises()
    await clickButton(wrapper, 'common.edit')
    expect(wrapper.get('[data-plan-group-error]').attributes('role')).toBe('alert')
    expect(resourceSelect(wrapper, 'plan-catalog-provider').props('disabled')).toBe(true)
    expect(resourceSelect(wrapper, 'plan-catalog-group').props('disabled')).toBe(true)
    expect(resourceSelect(wrapper, 'plan-catalog-group').props('modelValue')).toBe('OpenAI Pool')
    await clickButton(wrapper, 'common.retry')
    expect(wrapper.find('[data-plan-group-error]').exists()).toBe(false)
    expect(resourceSelect(wrapper, 'plan-catalog-group').props('modelValue')).toBe('OpenAI Pool')
    expect(resourceSelect(wrapper, 'plan-catalog-group').props('disabled')).toBe(false)
    expect(resourceSelect(wrapper, 'plan-catalog-provider').props('disabled')).toBe(false)
    expect(getAllGroups).toHaveBeenCalledTimes(2)
  })

  it('sorts the status column by its published flag', async () => {
    catalog.list.mockResolvedValue({ data: [plan, { ...plan, id: 12, name: 'Published plan', is_published: true }] })
    const wrapper = mountView()
    await flushPromises()
    const table = wrapper.getComponent({ name: 'DataTable' })
    table.vm.$emit('sort', 'status', 'desc')
    await flushPromises()
    expect(table.props('data').map((item: PlanCatalogItem) => item.id)).toEqual([12, 11])
  })

  it('uses stored provider display names to match available groups without changing the saved string', async () => {
    catalog.list.mockResolvedValue({ data: [{ ...plan, provider: 'OpenAI' }] })
    const wrapper = mountView()
    await flushPromises()
    await clickButton(wrapper, 'common.edit')
    expect(resourceSelect(wrapper, 'plan-catalog-group').props('options')).toContainEqual({
      value: 'OpenAI Pool', label: 'OpenAI Pool',
    })
    await wrapper.get('#plan-catalog-form').trigger('submit')
    await flushPromises()
    expect(catalog.update.mock.calls[0][1]).toMatchObject({ provider: 'OpenAI', group_name: 'OpenAI Pool' })
  })

  it('keeps the group value stable during loading and identifies providers without available groups', async () => {
    let resolveGroups!: (value: typeof groups) => void
    getAllGroups.mockReturnValue(new Promise(resolve => { resolveGroups = resolve }))
    const wrapper = mountView()
    await flushPromises()
    await clickButton(wrapper, 'common.edit')
    const groupSelect = resourceSelect(wrapper, 'plan-catalog-group')
    expect(groupSelect.props('loading')).toBe(true)
    expect(groupSelect.props('disabled')).toBe(true)
    expect(groupSelect.props('modelValue')).toBe('OpenAI Pool')
    resolveGroups([])
    await flushPromises()
    await selectValue(wrapper, 'plan-catalog-provider', 'gemini')
    expect(groupSelect.props('options')).toEqual([
      { value: '', label: 'planCatalog.editor.noAvailableGroups' },
    ])
  })

  it('prevents changing providers before groups load or after failure while preserving saved resource strings', async () => {
    let rejectGroups!: (error: Error) => void
    getAllGroups.mockReturnValueOnce(new Promise((_resolve, reject) => { rejectGroups = reject }))
    catalog.list.mockResolvedValue({ data: [{ ...plan, provider: 'OpenAI' }] })
    const wrapper = mountView()
    await flushPromises()
    await clickButton(wrapper, 'common.edit')
    const providerSelect = resourceSelect(wrapper, 'plan-catalog-provider')
    expect(providerSelect.props('loading')).toBe(true)
    expect(providerSelect.props('disabled')).toBe(true)
    expect(providerSelect.attributes('aria-busy')).toBe('true')
    await providerSelect.get('button').trigger('click')
    expect(providerSelect.get('button').attributes('aria-expanded')).toBe('false')

    rejectGroups(new Error('Offline'))
    await flushPromises()
    expect(providerSelect.props('loading')).toBe(false)
    expect(providerSelect.props('disabled')).toBe(true)
    await providerSelect.get('button').trigger('click')
    expect(providerSelect.get('button').attributes('aria-expanded')).toBe('false')
    await wrapper.get('#plan-catalog-form').trigger('submit')
    await flushPromises()
    expect(catalog.update.mock.calls[0][1]).toMatchObject({ provider: 'OpenAI', group_name: 'OpenAI Pool' })
  })
})

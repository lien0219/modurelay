import { describe, expect, it, vi } from 'vitest'
import { shallowMount } from '@vue/test-utils'
import OpsErrorDetailsModal from '../OpsErrorDetailsModal.vue'

vi.mock('@/api/admin/ops', () => ({
  opsAPI: {
    listRequestErrors: vi.fn(),
    listUpstreamErrors: vi.fn()
  }
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

describe('OpsErrorDetailsModal filters', () => {
  it('groups the search, filters, and reset action in one aligned toolbar', () => {
    const wrapper = shallowMount(OpsErrorDetailsModal, {
      props: { show: false, timeRange: '1h', errorType: 'request' },
      global: {
        stubs: {
          BaseDialog: { template: '<div><slot /></div>' },
          Select: true,
          OpsErrorLogTable: true
        }
      }
    })

    const filters = wrapper.get('.ops-error-details__filters')
    expect(Array.from(filters.element.children).filter(child => child.classList.contains('compact-select'))).toHaveLength(5)
    expect(filters.get('.ops-error-details__search-input').exists()).toBe(true)
    expect(filters.get('.ops-error-details__reset').attributes('type')).toBe('button')
  })
})

import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import Pagination from '../Pagination.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)

describe('shared pagination page-size options', () => {
  it('honors a restricted page-size list for bounded history endpoints', () => {
    const wrapper = mount(Pagination, {
      props: { page: 1, pageSize: 20, total: 1000, pageSizeOptions: [10, 20, 50, 100] },
      global: { stubs: { Select: { props: ['options'], template: '<div data-testid="page-sizes">{{ options.map(o => o.value).join(",") }}</div>' }, Icon: true } },
    })
    expect(wrapper.get('[data-testid="page-sizes"]').text()).toBe('10,20,50,100')
  })
})

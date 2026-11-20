import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import EndpointDistributionChart from '../EndpointDistributionChart.vue'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('vue-chartjs', () => ({
  Doughnut: {
    name: 'Doughnut',
    props: ['data', 'options'],
    template: '<div />',
  },
}))

describe('EndpointDistributionChart arc rendering', () => {
  it.each(['tokens', 'actual_cost'] as const)('uses only spacing between visible endpoint sectors with hover room: %s', async (metric) => {
    const endpoints = [
      { endpoint: '/v1/responses', requests: 3, total_tokens: 1000, cost: 1, actual_cost: 0.2 },
      { endpoint: '/v1/messages', requests: 1, total_tokens: 500, cost: 0.5, actual_cost: 0.1 },
    ]
    const wrapper = mount(EndpointDistributionChart, { props: { endpointStats: endpoints, metric } })
    const chart = wrapper.getComponent({ name: 'Doughnut' })
    expect(chart.props('data').datasets[0]).toMatchObject({ borderWidth: 0, spacing: 1, hoverOffset: 5 })
    expect(chart.props('options').layout).toEqual({ padding: 6 })

    await wrapper.setProps({ endpointStats: [endpoints[0], { ...endpoints[1], total_tokens: 0, actual_cost: 0 }] })
    expect(chart.props('data').datasets[0]).toMatchObject({ borderWidth: 0, spacing: 0, hoverOffset: 5 })
    expect(chart.props('data').datasets[0].data).toEqual(metric === 'tokens' ? [1000, 0] : [0.2, 0])
    wrapper.unmount()
  })
})

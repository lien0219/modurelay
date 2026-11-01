import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import OpsDatabaseCapacity from '../OpsDatabaseCapacity.vue'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
describe('instance capacity versus application pool budgets', () => {
  it('keeps unknown capacity distinct from pool budgets and legal zero usage', () => {
    const wrapper = mount(OpsDatabaseCapacity, { props: { capacity: {
      postgresql: { state: 'Available', source: 'PostgreSQL pg_stat_activity', used: 0, limit: 300 },
      redis: { state: 'Unknown', source: 'Redis INFO unavailable', used: null, limit: null },
      postgresql_pool_limit: 20, redis_pool_limit: 10
    } } })
    const rows = [wrapper.get('[data-testid="capacity-postgresql"]'), wrapper.get('[data-testid="capacity-redis"]')]
    expect(rows[0].text()).toContain('0 / 300')
    expect(rows[0].text()).toContain('20')
    expect(rows[1].text()).toContain('admin.ops.monitoring.states.Unknown')
    expect(rows[1].text()).not.toContain('0 /')
    expect(rows[1].text()).toContain('Redis INFO unavailable')
    wrapper.unmount()
  })
  it('plots instance utilization against the server limit, never the application pool budget', () => {
    const wrapper = mount(OpsDatabaseCapacity, { props: { capacity: {
      postgresql: { state: 'Available', source: 'client slots', used: 12, limit: 100 },
      redis: { state: 'Available', source: 'INFO clients', used: 136, limit: 10000 },
      postgresql_pool_limit: 256, redis_pool_limit: 1024
    } } })
    const postgres = wrapper.get('[data-testid="capacity-postgresql"]')
    const redis = wrapper.get('[data-testid="capacity-redis"]')
    expect(postgres.get('[role="meter"]').attributes()).toMatchObject({ 'aria-valuenow': '12', 'aria-valuemax': '100' })
    expect(postgres.text()).toContain('12%')
    expect(redis.get('[role="meter"]').attributes()).toMatchObject({ 'aria-valuenow': '136', 'aria-valuemax': '10000' })
    expect(redis.text()).toContain('1.36%')
    wrapper.unmount()
  })
  it('does not invent a percentage for unavailable capacity or an unset server limit', () => {
    const wrapper = mount(OpsDatabaseCapacity, { props: { capacity: {
      postgresql: { state: 'Available', source: 'client slots', used: 0, limit: 0 },
      redis: { state: 'Unknown', source: 'INFO failed', used: 20, limit: 100 },
      postgresql_pool_limit: 0, redis_pool_limit: null
    } } })
    expect(wrapper.find('[role="meter"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('%')
    expect(wrapper.get('[data-testid="capacity-postgresql"]').text()).toContain('admin.ops.monitoring.capacity.unlimited')
    wrapper.unmount()
  })
  it('preserves over-limit values while bounding the visual bar and accessible range', () => {
    const wrapper = mount(OpsDatabaseCapacity, { props: { capacity: {
      postgresql: { state: 'Available', source: 'client slots', used: 125, limit: 100 },
      redis: { state: 'Unknown', source: '', used: null, limit: null },
      postgresql_pool_limit: 256, redis_pool_limit: 1024
    } } })
    const postgres = wrapper.get('[data-testid="capacity-postgresql"]')
    expect(postgres.text()).toContain('125 / 100')
    expect(postgres.text()).toContain('125%')
    expect(postgres.get('[role="meter"]').attributes('aria-valuenow')).toBe('100')
    expect(postgres.get('[role="meter"]').attributes('aria-valuetext')).toContain('125 / 100')
    wrapper.unmount()
  })
  it('does not round a small nonzero utilization down to a displayed zero', () => {
    const wrapper = mount(OpsDatabaseCapacity, { props: { capacity: {
      postgresql: { state: 'Available', source: 'client slots', used: 0, limit: 100 },
      redis: { state: 'Available', source: 'INFO clients', used: 1, limit: 100000 },
      postgresql_pool_limit: 256, redis_pool_limit: 1024
    } } })
    expect(wrapper.get('[data-testid="capacity-postgresql"] .ops-capacity-meter__value').text()).toBe('0%')
    expect(wrapper.get('[data-testid="capacity-redis"] .ops-capacity-meter__value').text()).toBe('<0.01%')
    wrapper.unmount()
  })
  it('shows each Redis node and SQL pool without adding independent server limits together', () => {
    const wrapper = mount(OpsDatabaseCapacity, { props: { capacity: {
      postgresql: { state: 'Available', source: 'client slots', used: 8, limit: 300 },
      redis: { state: 'Available', source: 'busiest node', used: 80, limit: 100, nodes: [
        { node: 'node-a', state: 'Available', source: 'INFO', used: 80, limit: 100 },
        { node: 'node-b', state: 'Unknown', source: 'INFO failed', used: null, limit: null }
      ] },
      postgresql_pool_limit: 20, redis_pool_limit: 10,
      database_pools: [{ instance: 'pod-a', role: 'advisory_lock', active: 2, idle: 1, limit: 3, wait_count: 7, wait_seconds: 0.125 }]
    } } })
    expect(wrapper.text()).toContain('node-a')
    expect(wrapper.text()).toContain('node-b')
    expect(wrapper.text()).toContain('admin.ops.monitoring.states.Unknown')
    expect(wrapper.text()).toContain('admin.ops.monitoring.capacity.roles.advisory_lock')
    expect(wrapper.text()).toContain('2 / 1 / 3')
    expect(wrapper.text()).toContain('7 / 0.125 s')
    const pool = wrapper.findAll('tbody tr').at(-1)!
    expect(pool.get('[role="meter"]').attributes()).toMatchObject({ 'aria-valuenow': '3', 'aria-valuemax': '3' })
    wrapper.unmount()
  })
})

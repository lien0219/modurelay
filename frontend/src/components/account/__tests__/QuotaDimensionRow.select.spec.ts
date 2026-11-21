import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import QuotaDimensionRow from '../QuotaDimensionRow.vue'
import Select from '@/components/common/Select.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const defaultProps = {
  dim: 'weekly' as const,
  label: 'Weekly quota',
  limit: 100,
  quotaNotifyGlobalEnabled: false,
  notifyEnabled: null,
  notifyThreshold: null,
  notifyThresholdType: null,
  resetMode: null,
  resetHour: null,
  resetDay: null,
  resetTimezone: null,
  hintRolling: 'Rolling window',
  hintFixed: 'Fixed reset',
  hourOptions: [0, 12, 23],
  dayOptions: [{ value: 1, key: 'monday' }, { value: 7, key: 'sunday' }],
  timezoneOptions: ['UTC', 'Asia/Shanghai']
}

describe('QuotaDimensionRow shared selects', () => {
  it('initializes missing reset settings when switching to a fixed weekly window', async () => {
    const wrapper = mount(QuotaDimensionRow, { props: defaultProps })
    wrapper.getComponent(Select).vm.$emit('update:modelValue', 'fixed')
    await wrapper.vm.$nextTick()

    expect(wrapper.emitted('update:resetMode')).toEqual([['fixed']])
    expect(wrapper.emitted('update:resetDay')).toEqual([[1]])
    expect(wrapper.emitted('update:resetHour')).toEqual([[0]])
    expect(wrapper.emitted('update:resetTimezone')).toEqual([['UTC']])
  })

  it('keeps existing reset settings when changing modes', async () => {
    const wrapper = mount(QuotaDimensionRow, {
      props: { ...defaultProps, resetDay: 7, resetHour: 23, resetTimezone: 'Asia/Shanghai' }
    })
    wrapper.getComponent(Select).vm.$emit('update:modelValue', 'fixed')
    await wrapper.vm.$nextTick()

    expect(wrapper.emitted('update:resetMode')).toEqual([['fixed']])
    expect(wrapper.emitted('update:resetDay')).toBeUndefined()
    expect(wrapper.emitted('update:resetHour')).toBeUndefined()
    expect(wrapper.emitted('update:resetTimezone')).toBeUndefined()
  })

  it('preserves numeric weekday and hour values and string timezone values', async () => {
    const wrapper = mount(QuotaDimensionRow, {
      props: { ...defaultProps, resetMode: 'fixed' }
    })
    const selects = wrapper.findAllComponents(Select)
    expect(selects[1].props('options').map(option => option.value)).toEqual([1, 7])
    expect(selects[2].props('options').map(option => option.value)).toEqual([0, 12, 23])

    selects[1].vm.$emit('update:modelValue', 7)
    selects[2].vm.$emit('update:modelValue', 23)
    selects[3].vm.$emit('update:modelValue', 'Asia/Shanghai')
    await wrapper.vm.$nextTick()

    expect(wrapper.emitted('update:resetDay')).toEqual([[7]])
    expect(wrapper.emitted('update:resetHour')).toEqual([[23]])
    expect(wrapper.emitted('update:resetTimezone')).toEqual([['Asia/Shanghai']])
  })
})

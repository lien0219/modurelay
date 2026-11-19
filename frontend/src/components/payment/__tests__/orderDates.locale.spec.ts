import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import { afterEach, describe, expect, it } from 'vitest'
import AdminOrderDetail from '@/components/admin/payment/AdminOrderDetail.vue'
import OrderTable from '../OrderTable.vue'
import type { PaymentOrder } from '@/types/payment'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'

enableAutoUnmount(afterEach)

const order: PaymentOrder = {
  id: 1, user_id: 2, amount: 100, pay_amount: 108, currency: 'USD', fee_rate: 8,
  payment_type: 'stripe', out_trade_no: 'locale-preview', status: 'COMPLETED',
  order_type: 'balance', created_at: '2026-09-02T00:00:00Z', expires_at: '2026-09-03T00:00:00Z',
}

describe('order date language', () => {
  it.each(['user table', 'admin detail'])('updates %s dates in place when the UI language changes', async surface => {
    const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, zh } })
    const global = {
      plugins: [i18n],
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        DataTable: {
          props: ['data'],
          template: '<div><slot v-for="row in data" name="cell-created_at" :value="row.created_at" :row="row" /></div>',
        },
        CopyButton: true,
      },
    }
    const wrapper = surface === 'user table'
      ? mount(OrderTable, { props: { orders: [order], loading: false }, global })
      : mount(AdminOrderDetail, { props: { show: true, order }, global })
    const date = new Date(order.created_at)
    expect(wrapper.text()).toContain(date.toLocaleString('en'))

    i18n.global.locale.value = 'zh'
    await nextTick()

    expect(wrapper.text()).toContain(date.toLocaleString('zh'))
    expect(order.pay_amount).toBe(108)
    expect(wrapper.emitted()).toEqual({})
  })
})

<template>
  <div class="chain-order-details space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0 [overflow-wrap:anywhere]">
        <p class="text-xs text-[var(--color-text-muted)]">{{ t('cryptoRecharge.orderNumber') }}</p>
        <code class="text-sm">{{ order.id }}</code>
      </div>
      <span class="badge whitespace-nowrap" :class="chainStatusBadge[status]" :data-status="status">
        {{ t(`cryptoRecharge.statuses.${status}`) }}
      </span>
    </div>
    <dl class="chain-order-terms">
      <div><dt>{{ t('cryptoRecharge.chooseNetwork') }}</dt><dd>{{ networkLabel }}</dd></div>
      <div><dt>{{ t('cryptoRecharge.payAmount') }}</dt><dd>{{ order.pay_usdt ? `${order.pay_usdt} USDT` : '—' }}</dd></div>
      <div>
        <dt>{{ t('cryptoRecharge.orderCredit') }}</dt>
        <dd>
          {{ formatChainMoney(order.credit, locale, 'USD') }}
          <span v-if="status !== 'completed'" class="ml-1 text-xs font-normal text-[var(--color-text-secondary)]">{{ t('cryptoRecharge.expectedCredit') }}</span>
        </dd>
      </div>
      <div>
        <dt>{{ t(order.provider === 'coinpayments' ? 'cryptoRecharge.referenceOrderRate' : 'cryptoRecharge.lockedRate') }}</dt>
        <dd>1 USDT ≈ {{ formatChainMoney(order.rate, locale, 'CNY', 4) }}</dd>
      </div>
      <div><dt>{{ t('cryptoRecharge.expiresAt') }}</dt><dd>{{ formatDateTime(order.expires_at) }}</dd></div>
    </dl>
    <template v-if="canTransfer">
      <div class="chain-transfer">
        <img v-if="qrCode" :src="qrCode" :alt="t('cryptoRecharge.qrAlt', { network: networkLabel })" class="crypto-qr" width="136" height="136" />
        <div class="min-w-0 space-y-2">
          <p class="text-sm font-semibold">{{ t('cryptoRecharge.address', { network: networkLabel }) }}</p>
          <code class="crypto-address">{{ order.address }}</code>
          <div class="flex flex-wrap gap-2">
            <button type="button" class="btn btn-secondary" @click="copyOrderField('address')">
              <Icon name="copy" size="sm" aria-hidden="true" />{{ t('cryptoRecharge.copyAddress') }}
            </button>
            <button type="button" class="btn btn-secondary" @click="copyOrderField('pay_usdt')">
              {{ t('cryptoRecharge.copyAmount') }}
            </button>
          </div>
        </div>
      </div>
      <p class="chain-order-notice" role="status">{{ t('cryptoRecharge.sendExactly', { amount: order.pay_usdt, network: networkLabel }) }}</p>
    </template>
    <p v-else class="chain-order-notice" role="status">{{ notice }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import QRCode from 'qrcode'
import type { CryptoRechargeOrder } from '@/api/cryptoRecharge'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { formatDateTime } from '@/utils/format'
import { canShowChainTransfer, chainNetworkLabel, chainOrderStatus, chainStatusBadge, formatChainMoney } from './chainRechargeDisplay'

const props = defineProps<{ order: CryptoRechargeOrder; now: number; lookupFailed?: boolean }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const qrCode = ref('')
const status = computed(() => chainOrderStatus(props.order, props.now))
const networkLabel = computed(() => chainNetworkLabel(props.order.network))
const canTransfer = computed(() => !props.lookupFailed && canShowChainTransfer(props.order, props.now))
const notice = computed(() => {
  if (props.lookupFailed) return t('cryptoRecharge.progressError')
  if (status.value === 'needs_review' || props.order.review_reason) return t('cryptoRecharge.reviewHint')
  if (status.value === 'completed') return t('cryptoRecharge.completedHint')
  if (status.value === 'confirming') return t('cryptoRecharge.confirmingHint')
  if (status.value === 'expired') return t('cryptoRecharge.lateWarning')
  return t('cryptoRecharge.preparingHint')
})

watch(() => canTransfer.value ? props.order.address : undefined, async (address, _old, onCleanup) => {
  let stale = false
  onCleanup(() => { stale = true })
  qrCode.value = ''
  if (!address) return
  try {
    const data = await QRCode.toDataURL(address, { margin: 2, width: 272, errorCorrectionLevel: 'M' })
    if (!stale) qrCode.value = data
  } catch { /* The copyable address remains the primary payment instruction. */ }
}, { immediate: true })

function copyOrderField(field: 'address' | 'pay_usdt') {
  if (!props.lookupFailed && canShowChainTransfer(props.order, Date.now())) void copyToClipboard(props.order[field])
}
</script>

<style scoped>
.chain-order-details { min-width: 0; }
.chain-order-terms { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px 16px; }
.chain-order-terms dt { color: var(--color-text-secondary); font-size: 12px; }
.chain-order-terms dd { margin-top: 4px; font-size: 14px; font-weight: 600; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.chain-transfer { display: flex; flex-wrap: wrap; align-items: center; gap: 16px; border-top: 1px solid var(--color-border-subtle); padding-top: 16px; }
.crypto-qr { flex: none; border: 1px solid var(--color-border); border-radius: 10px; padding: 4px; background: #fff; }
.crypto-address { display: block; border: 1px solid var(--color-border); border-radius: 10px; padding: 8px 10px; background: var(--color-surface-soft); font-size: 13px; line-height: 1.5; overflow-wrap: anywhere; user-select: all; }
.chain-order-notice { border-radius: 10px; background: var(--color-surface-soft); padding: 10px 12px; color: var(--color-text-secondary); font-size: 14px; line-height: 1.55; }
</style>

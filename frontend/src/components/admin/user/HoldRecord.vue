<template>
  <li class="space-y-1.5 py-3 text-sm tabular-nums [overflow-wrap:anywhere]">
    <div class="record-heading">
      <slot name="amount"><strong class="min-w-0 font-semibold">{{ usd(row.amount_usd) }}</strong></slot>
      <span class="record-status" :class="tone">{{ label(row.diagnosis?.reason || row.disposition) }}</span>
      <time v-if="timestamp" class="text-right text-xs text-[var(--color-text-secondary)]" :datetime="timestamp">
        <span :class="row.expires_at ? 'mr-1' : 'sr-only'">{{ label(row.expires_at ? 'expires' : 'created') }} </span>{{ formatDateTime(timestamp) }}
      </time>
    </div>
    <p v-if="row.diagnosis?.barrier" class="text-xs text-[var(--color-text-secondary)]">{{ label(row.diagnosis.barrier) }}</p>
    <p v-if="row.conflict_reason" class="text-xs text-[var(--color-danger)]">{{ label('conflictCause') }} · {{ label(row.conflict_reason) }}</p>
    <p v-if="row.provider_check && row.provider_check !== row.disposition && row.provider_check !== row.conflict_reason" class="text-xs">{{ label(row.provider_check) }}</p>
    <div class="flex flex-wrap items-center justify-end gap-x-4 gap-y-2">
      <details class="record-info group min-w-0 flex-1 basis-64 text-xs open:basis-full">
        <summary class="flex min-h-7 cursor-pointer list-none flex-wrap items-center gap-x-2 gap-y-1 rounded-md text-[var(--color-text-secondary)]">
          <span class="inline-flex items-center gap-1 font-medium text-[var(--color-primary)]">
            <Icon name="chevronRight" size="sm" class="group-open:rotate-90" aria-hidden="true" />{{ label('requestDetails') }}
          </span>
          <template v-if="row.error_id">
            <span>{{ row.path }}</span><span>HTTP {{ row.status }}</span>
          </template>
          <span v-if="row.attempts?.length" class="flex flex-wrap items-center gap-x-2">
            <span>{{ label('upstream') }} × {{ row.attempts.length }}</span>
            <span v-if="accounts.length">{{ accounts.join(' / ') }}</span>
          </span>
        </summary>
        <div class="mt-2 space-y-3 rounded-lg bg-[var(--color-surface-soft)] p-3">
          <dl class="record-ids">
            <template v-if="row.diagnosis?.model">
              <dt>{{ label('holdModel') }}</dt><dd><code>{{ row.diagnosis.model }}</code></dd>
            </template>
            <template v-if="row.diagnosis?.route && !row.path">
              <dt>{{ label('holdRoute') }}</dt><dd><code>{{ row.diagnosis.route }}</code></dd>
            </template>
            <template v-if="row.diagnosis?.source">
              <dt>{{ label('identitySource') }}</dt><dd>{{ label(row.diagnosis.source) }}</dd>
            </template>
            <template v-if="row.diagnosis?.wire_status && row.diagnosis.wire_status !== row.status">
              <dt>{{ label('wireStatus') }}</dt><dd>HTTP {{ row.diagnosis.wire_status }}</dd>
            </template>
            <template v-if="row.diagnosis?.upstream_status">
              <dt>{{ label('upstream') }}</dt><dd>HTTP {{ row.diagnosis.upstream_status }}</dd>
            </template>
            <template v-if="row.diagnosis?.intent_state">
              <dt>{{ label('intentState') }}</dt><dd>{{ label(`intent_${row.diagnosis.intent_state}`) }}</dd>
            </template>
            <template v-for="field in costFields" :key="field">
              <template v-if="row.diagnosis?.[field]">
                <dt>{{ label(field) }}</dt><dd>${{ row.diagnosis[field] }}</dd>
              </template>
            </template>
            <dt>{{ label('id') }}</dt><dd><code>{{ row.reservation_id }}</code></dd>
            <template v-if="row.gateway_request_id">
              <dt>{{ label('request') }}</dt><dd><code>{{ row.gateway_request_id }}</code></dd>
            </template>
            <template v-if="row.error_id">
              <dt>{{ label('errorLog') }}</dt><dd>#{{ row.error_id }}</dd>
            </template>
            <template v-if="apiKeyId || row.api_key_id">
              <dt>API Key</dt><dd>#{{ apiKeyId || row.api_key_id }}</dd>
            </template>
          </dl>
          <div v-if="row.attempts?.length" class="border-t border-[var(--color-border)] pt-2">
            <div class="attempt font-medium text-[var(--color-text-secondary)]">
              <span>{{ label('account') }}</span><span>HTTP</span><span class="hidden sm:inline">{{ label('upstream') }}</span>
            </div>
            <div v-for="(a, i) in row.attempts" :key="i" class="attempt">
              <span>#{{ a.account_id || '—' }}</span><span>{{ a.status || '—' }}</span><code>{{ a.request_id || '—' }}</code>
              <span v-if="a.provider_status" class="col-span-full">{{ label(`statement_${a.provider_status}`) }} · <code>{{ a.provider_ref }}</code></span>
            </div>
          </div>
        </div>
      </details>
      <slot name="actions" />
    </div>
    <slot />
  </li>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { BalanceHold } from '@/api/admin/users'
import Icon from '@/components/icons/Icon.vue'
import { formatDateTime } from '@/utils/format'
import { usd } from './holdAmount'

const props = defineProps<{ row: BalanceHold; apiKeyId?: number }>()
const { t } = useI18n()
const label = (key: string) => t(`admin.users.holds.${key}`)
const costFields = ['usage_cost', 'balance_cost', 'subscription_cost'] as const
const timestamp = computed(() => props.row.expires_at || props.row.created_at)
const accounts = computed(() => [...new Set(props.row.attempts?.map(a => a.account_id).filter(Boolean))].map(id => `#${id}`))
const tone = computed(() => {
  const { conflict_reason, disposition, reviewable } = props.row
  if (['billing_conflict', 'billing_failed', 'pricing_missing', 'correlation_conflict', 'attempt_conflict'].includes(props.row.diagnosis?.reason ?? '')) return 'is-danger'
  if (conflict_reason || ['provider_billed', 'provider_conflict', 'inconsistent_total', 'ledger_review', 'recovery_conflict'].includes(disposition)) return 'is-danger'
  return reviewable || props.row.exception_kind ? 'is-pending' : ''
})
</script>

<style scoped>
.record-heading {
  display: grid;
  grid-template-columns: minmax(9rem, 23%) 1fr minmax(0, 30%);
  align-items: center;
  gap: 6px 12px;
}
.record-status {
  justify-self: start;
  padding: 3px 9px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 500;
  line-height: 1.5;
  color: var(--color-text-secondary);
  background: var(--color-surface-soft);
}
.is-pending { color: var(--color-warning); background: var(--color-warning-soft); }
.is-danger { color: var(--color-danger); background: var(--color-danger-soft); }
.record-info summary::-webkit-details-marker { display: none; }
.record-info summary:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
.record-ids, .attempt {
  display: grid;
  grid-template-columns: minmax(5rem, 18%) minmax(0, 1fr);
  gap: 6px 12px;
}
.record-ids dt { color: var(--color-text-secondary); }
.attempt { grid-template-columns: minmax(5rem, 18%) 3rem minmax(0, 1fr); padding-block: 4px; }
@media (max-width: 639px) {
  .record-heading { grid-template-columns: 1fr 1fr; }
  .record-heading time { grid-area: 1 / 2; }
  .record-status { grid-column: 1 / -1; }
  .record-info summary { min-height: 36px; }
  .attempt { grid-template-columns: 1fr auto; }
  .attempt > code { grid-column: 1 / -1; }
  .attempt + .attempt { border-top: 1px solid var(--color-border-subtle); padding-block: 8px; }
}
</style>

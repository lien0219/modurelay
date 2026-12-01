<template>
  <section class="card min-w-0" aria-labelledby="chain-recharge-settings-title" data-testid="chain-recharge-settings">
    <header class="border-b border-[var(--color-border-subtle)] px-4 py-3 sm:px-6 sm:py-4">
      <h2 id="chain-recharge-settings-title" class="text-base font-semibold">{{ t('admin.settings.payment.cryptoRechargeEnabled') }}</h2>
    </header>
    <div class="flex items-center justify-between gap-4 px-4 py-4 sm:px-6">
      <div class="min-w-0">
        <p id="crypto-recharge-enabled-label" class="text-sm font-medium">{{ t('cryptoRecharge.admin.entryLabel') }}</p>
        <p id="crypto-recharge-enabled-hint" class="mt-1 text-sm text-[var(--color-text-secondary)]">{{ t('admin.settings.payment.cryptoRechargeEnabledHint') }}</p>
      </div>
      <Toggle
        :model-value="enabled"
        :disabled="saving"
        data-testid="crypto-recharge-enabled"
        aria-labelledby="crypto-recharge-enabled-label"
        aria-describedby="crypto-recharge-enabled-hint"
        @update:model-value="emit('update:enabled', $event)"
      />
    </div>

    <details class="group border-t border-[var(--color-border-subtle)]" @toggle="onToggle">
      <summary class="chain-collection-summary flex min-h-12 cursor-pointer flex-wrap items-center gap-x-2 gap-y-1 px-4 py-3 text-sm focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[var(--color-primary)] sm:px-6">
        <Icon name="chevronRight" size="sm" class="shrink-0 text-[var(--color-text-secondary)] group-open:rotate-90" aria-hidden="true" />
        <span class="font-medium">{{ t('cryptoRecharge.admin.title') }}</span>
        <span v-if="state" class="badge ml-auto" :class="modeBadge[state.mode]">{{ modeLabel(state.mode) }}</span>
      </summary>
      <div class="space-y-4 px-4 pb-4 sm:px-6 sm:pb-5">
        <div class="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--color-border-subtle)] pt-3">
          <p v-if="state" class="text-sm tabular-nums text-[var(--color-text-secondary)]">
            {{ t('cryptoRecharge.admin.counters', { pending: state.pending_orders, review: state.review_orders }) }}
          </p>
          <p v-else-if="busy" role="status" class="text-sm text-[var(--color-text-secondary)]">{{ t('common.loading') }}</p>
          <div class="flex min-w-0 flex-wrap gap-2">
            <RouterLink to="/admin/orders?type=chain" class="btn btn-secondary btn-sm">{{ t('cryptoRecharge.admin.orderRecords') }}</RouterLink>
            <RouterLink to="/admin/orders?type=chain&status=needs_review" class="btn btn-secondary btn-sm">{{ t('cryptoRecharge.admin.reviewFilter') }}</RouterLink>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="load">
              <Icon name="refresh" size="sm" class="shrink-0" :class="{ 'animate-spin': busy }" aria-hidden="true" />
              {{ t('cryptoRecharge.refresh') }}
            </button>
            <button v-if="state?.mode && state.mode !== 'off'" type="button" class="btn btn-danger btn-sm" data-testid="chain-recharge-stop" :disabled="busy" @click="stop">
              {{ t('cryptoRecharge.admin.stop') }}
            </button>
          </div>
        </div>
        <p v-if="error" role="alert" class="break-words text-sm text-[var(--color-danger)]">{{ error }}</p>
        <p v-if="notice" role="status" class="text-sm text-[var(--color-text-secondary)]">{{ notice }}</p>
        <div v-if="state && (!state.credentials_ready || state.legacy_orders)" class="space-y-2 rounded-lg border border-[var(--color-warning-border)] bg-[var(--color-warning-soft)] px-3 py-2.5 text-sm text-[var(--color-warning)]">
          <p v-if="!state.credentials_ready">{{ t('cryptoRecharge.admin.vaultRequired') }}</p>
          <p v-if="state.legacy_orders">{{ t('cryptoRecharge.admin.legacyOrders', { count: state.legacy_orders }) }}</p>
        </div>

        <section v-if="state" aria-labelledby="chain-recharge-channels-title" class="space-y-3 border-t border-[var(--color-border-subtle)] pt-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 id="chain-recharge-channels-title" class="text-sm font-semibold">{{ t('cryptoRecharge.admin.channel') }}</h3>
            <button
              v-show="!draftOpen"
              type="button"
              class="btn btn-primary btn-sm"
              data-testid="chain-recharge-add"
              :disabled="busy"
              @click="openDraft"
            >
              <Icon name="plus" size="sm" class="shrink-0" aria-hidden="true" />
              {{ t('cryptoRecharge.admin.newDraft') }}
            </button>
          </div>

          <section
            v-if="draftOpen"
            aria-labelledby="chain-recharge-draft-title"
            data-testid="chain-recharge-draft"
            class="space-y-4 rounded-xl border border-[var(--color-border-subtle)] bg-[var(--color-surface-soft)] p-3 sm:p-4"
          >
            <div class="space-y-1">
              <h4 id="chain-recharge-draft-title" ref="draftHeading" tabindex="-1" class="text-sm font-semibold [overflow-wrap:anywhere]">
                {{ baseProfile ? t('cryptoRecharge.admin.revisionDraft', { name: baseProfile.name }) : t('cryptoRecharge.admin.newDraft') }}
              </h4>
              <p class="text-sm text-[var(--color-text-secondary)]">{{ t('cryptoRecharge.admin.draftHint') }}</p>
            </div>
            <!-- Keep a fieldset rather than nesting a form in the settings form. -->
            <fieldset :disabled="busy" class="min-w-0 space-y-4" @keydown.enter="avoidParentSubmit">
              <div class="grid gap-3 md:grid-cols-3">
                <label class="min-w-0"><span class="input-label">{{ t('cryptoRecharge.admin.channel') }}</span>
                  <select v-model="draft.provider" :disabled="!!baseProfile" class="input" @change="changeProvider">
                    <option value="coinpayments">CoinPayments</option><option value="okx">{{ t('cryptoRecharge.admin.okxPilot') }}</option>
                  </select>
                </label>
                <label class="min-w-0"><span class="input-label">{{ t('cryptoRecharge.admin.region') }}</span>
                  <select v-model="draft.region" :disabled="!!baseProfile" class="input">
                    <template v-if="draft.provider === 'coinpayments'"><option value="a">Instance A</option><option value="b">Instance B</option><option value="c">Instance C</option></template>
                    <template v-else><option value="global">Global</option><option value="us">US</option><option value="eea">EEA</option></template>
                  </select>
                </label>
                <label class="min-w-0"><span class="input-label">{{ t('cryptoRecharge.admin.profileName') }}</span><input v-model.trim="draft.name" class="input" maxlength="100" /></label>
              </div>
              <fieldset v-if="draft.provider === 'coinpayments'" class="min-w-0 space-y-1">
                <legend class="input-label">{{ t('cryptoRecharge.admin.networks') }}</legend>
                <p id="chain-recharge-networks-hint" class="text-xs text-[var(--color-text-secondary)]">{{ t('cryptoRecharge.admin.networksHint') }}</p>
                <div class="grid gap-x-3 sm:grid-cols-2 lg:grid-cols-3">
                  <label v-for="option in chainNetworkOptions" :key="option.value" class="flex min-h-10 min-w-0 items-center gap-2 text-sm">
                    <input v-model="draft.networks" type="checkbox" class="shrink-0" :value="option.value" aria-describedby="chain-recharge-networks-hint" />
                    <span class="min-w-0">{{ option.label }}</span>
                  </label>
                </div>
              </fieldset>
              <div class="space-y-3 border-t border-[var(--color-border-subtle)] pt-3">
                <h5 class="text-sm font-medium">{{ t('cryptoRecharge.admin.credentialsHeading') }}</h5>
                <div class="grid gap-3 sm:grid-cols-2">
                  <label class="min-w-0"><span class="input-label">{{ draft.provider === 'coinpayments' ? 'Client ID' : 'OKX API Key' }}</span><input v-model.trim="draft.client_id" class="input" type="password" autocomplete="new-password" maxlength="256" /></label>
                  <label class="min-w-0"><span class="input-label">{{ draft.provider === 'coinpayments' ? 'Client Secret' : 'OKX Secret Key' }}</span><input v-model.trim="draft.client_secret" class="input" type="password" autocomplete="new-password" maxlength="512" /></label>
                  <label v-if="draft.provider === 'okx'" class="min-w-0"><span class="input-label">Passphrase</span><input v-model.trim="draft.passphrase" class="input" type="password" autocomplete="new-password" maxlength="256" /></label>
                  <label class="min-w-0"><span class="input-label">{{ t('cryptoRecharge.admin.marketKey') }}</span><input v-model.trim="draft.market_key" class="input" type="password" autocomplete="new-password" maxlength="256" /></label>
                  <label v-if="draft.provider === 'okx'" class="min-w-0 sm:col-span-2"><span class="input-label">{{ t('cryptoRecharge.admin.addresses') }}</span><textarea v-model.trim="addresses" class="input" rows="2" maxlength="720" /></label>
                  <label v-else class="min-w-0"><span class="input-label">{{ t('cryptoRecharge.admin.callbackOrigin') }}</span><input v-model.trim="draft.webhook_origin" class="input" type="url" maxlength="240" placeholder="https://example.com" /></label>
                </div>
                <p v-if="baseProfile" class="text-xs text-[var(--color-text-secondary)]">{{ t('cryptoRecharge.admin.keepSecrets') }}</p>
              </div>
              <div class="space-y-3 border-t border-[var(--color-border-subtle)] pt-3">
                <h5 class="text-sm font-medium">{{ t('cryptoRecharge.admin.limitsHeading') }}</h5>
                <label class="block min-w-0"><span class="input-label">{{ t('cryptoRecharge.admin.pilotUsers') }}</span><input v-model.trim="pilotUsers" class="input" maxlength="1700" placeholder="1, 2" /></label>
                <div class="grid gap-3 md:grid-cols-3">
                  <label class="min-w-0"><span class="input-label">{{ t('cryptoRecharge.admin.minCny') }}</span><input v-model.trim="draft.min_cny" class="input" inputmode="decimal" maxlength="12" /></label>
                  <label class="min-w-0"><span class="input-label">{{ t('cryptoRecharge.admin.maxCny') }}</span><input v-model.trim="draft.max_cny" class="input" inputmode="decimal" maxlength="12" /></label>
                  <label class="min-w-0"><span class="input-label">{{ t('cryptoRecharge.admin.dailyCny') }}</span><input v-model.trim="draft.daily_cny" class="input" inputmode="decimal" maxlength="12" /></label>
                </div>
              </div>
              <p v-if="draftError" role="alert" class="break-words text-sm text-[var(--color-danger)]">{{ draftError }}</p>
              <div class="flex flex-wrap justify-end gap-2 border-t border-[var(--color-border-subtle)] pt-3">
                <button type="button" class="btn btn-secondary" data-testid="chain-recharge-cancel" @click="closeDraft">{{ t('common.cancel') }}</button>
                <button type="button" class="btn btn-primary" data-testid="chain-recharge-save" :disabled="!state.credentials_ready" @click="save">{{ t('cryptoRecharge.admin.saveDraft') }}</button>
              </div>
            </fieldset>
          </section>

          <ul v-if="state.profiles?.length" class="divide-y divide-[var(--color-border-subtle)]" role="list">
            <li v-for="profile in state.profiles" :key="profile.id" class="space-y-2 py-3">
              <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-sm">
                <strong class="min-w-0 [overflow-wrap:anywhere]">{{ profile.name }}</strong>
                <span class="badge badge-gray">{{ providerLabel(profile.provider) }} · {{ profile.region.toUpperCase() }}</span>
                <span v-if="state.active_profile_id === profile.id && state.mode !== 'off'" class="badge" :class="modeBadge[state.mode]">{{ modeLabel(state.mode) }}</span>
              </div>
              <div class="flex min-w-0 flex-wrap gap-x-3 gap-y-1 text-xs text-[var(--color-text-secondary)]">
                <span>{{ (profile.networks ?? ['trc20']).map(chainNetworkLabel).join(' / ') }}</span>
                <span>
                  {{ profile.healthy ? t('cryptoRecharge.admin.verified') : t('cryptoRecharge.admin.unverified') }}
                  <template v-if="profile.checked_at">· {{ displayTime(profile.checked_at) }}</template>
                </span>
              </div>
              <p v-if="profile.webhook_url" class="text-xs text-[var(--color-text-secondary)] [overflow-wrap:anywhere]">
                {{ t('cryptoRecharge.admin.webhookUrl') }}: <code>{{ profile.webhook_url }}</code>
              </p>
              <div class="flex flex-wrap gap-2">
                <button type="button" class="btn btn-secondary btn-sm" :disabled="busy || !state.credentials_ready" @click="verify(profile)">{{ t('cryptoRecharge.admin.verify') }}</button>
                <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="edit(profile, $event)">{{ t('cryptoRecharge.admin.revise') }}</button>
                <button type="button" class="btn btn-secondary btn-sm" :disabled="busy || !profile.healthy" @click="confirm = { profile, mode: 'pilot' }">{{ t('cryptoRecharge.admin.startPilot') }}</button>
                <button v-if="profile.provider === 'coinpayments'" type="button" class="btn btn-secondary btn-sm" :disabled="busy || !profile.healthy" @click="confirm = { profile, mode: 'public' }">{{ t('cryptoRecharge.admin.startPublic') }}</button>
                <button v-if="profile.provider === 'okx' && state.legacy_orders" type="button" class="btn btn-secondary btn-sm" :disabled="busy || !profile.healthy || state.mode !== 'off'" @click="confirm = { profile, mode: 'adopt' }">{{ t('cryptoRecharge.admin.adopt') }}</button>
              </div>
              <div v-if="confirm?.profile.id === profile.id" role="group" :aria-label="t('cryptoRecharge.admin.confirm')" class="space-y-2 rounded-lg bg-[var(--color-surface-soft)] p-3">
                <p class="text-sm [overflow-wrap:anywhere]">{{ t(`cryptoRecharge.admin.confirm_${confirm.mode}`, { name: profile.name }) }}</p>
                <div class="flex flex-wrap gap-2">
                  <button type="button" class="btn btn-primary btn-sm" :disabled="busy" @click="applyChange">{{ t('cryptoRecharge.admin.confirm') }}</button>
                  <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="confirm = null">{{ t('common.cancel') }}</button>
                </div>
              </div>
            </li>
          </ul>
          <p v-else-if="!draftOpen" class="rounded-lg bg-[var(--color-surface-soft)] px-3 py-2.5 text-sm text-[var(--color-text-secondary)]">{{ t('cryptoRecharge.admin.noProfiles') }}</p>
        </section>
      </div>
    </details>
    <Teleport to="body"><TotpStepUpDialog :controller="stepUp" /></Teleport>
  </section>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  chainRechargeAdminAPI, type ChainAdmission,
  type ChainProfile, type ChainProfileInput, type ChainProvider, type ChainRechargeState,
} from '@/api/admin/chainRecharge'
import { chainNetworkLabel, chainNetworkOptions } from './chainRechargeDisplay'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import { isStepUpCancelled, useStepUp } from '@/composables/useStepUp'

defineProps<{ enabled: boolean; saving?: boolean }>()
const emit = defineEmits<{ 'update:enabled': [value: boolean] }>()

const { t, te, locale } = useI18n()
const stepUp = useStepUp()
const state = ref<ChainRechargeState | null>(null)
const busy = ref(false)
const error = ref('')
const draftError = ref('')
const notice = ref('')
const baseProfile = ref<ChainProfile | null>(null)
const confirm = ref<{ profile: ChainProfile; mode: 'pilot' | 'public' | 'adopt' } | null>(null)
const addresses = ref(''), pilotUsers = ref('')
const draftOpen = ref(false)
const draftHeading = ref<HTMLElement | null>(null)
let draftTrigger: HTMLElement | null = null
const reading = new AbortController()

function defaultNetworks(provider: ChainProvider): ChainProfileInput['networks'] {
  return provider === 'coinpayments' ? chainNetworkOptions.map(option => option.value) : ['trc20']
}

function starter(): Omit<ChainProfileInput, 'pilot_user_ids' | 'addresses'> {
  return { name: '', provider: 'coinpayments', region: 'a', client_id: '', client_secret: '', passphrase: '',
    market_key: '', webhook_origin: '', networks: defaultNetworks('coinpayments'), min_cny: '10.00', max_cny: '100.00', daily_cny: '200.00' }
}
const draft = reactive(starter())

function displayTime(value: string) { return new Date(value).toLocaleString(locale.value) }
function modeLabel(mode: ChainAdmission) { return t(`cryptoRecharge.admin.modes.${mode}`) }
const modeBadge: Record<ChainAdmission, string> = { off: 'badge-gray', pilot: 'badge-warning', public: 'badge-success' }
function providerLabel(provider: ChainProvider) { return provider === 'okx' ? t('cryptoRecharge.okx') : 'CoinPayments' }
function changeProvider() {
  draft.networks = defaultNetworks(draft.provider)
  draft.region = draft.provider === 'okx' ? 'global' : 'a'
  draft.client_id = draft.client_secret = draft.passphrase = draft.webhook_origin = addresses.value = ''
}
function resetDraft() {
  baseProfile.value = null
  Object.assign(draft, starter())
  addresses.value = pilotUsers.value = ''
  draftError.value = ''
}
function openDraft(event: MouseEvent) {
  draftTrigger = event.currentTarget instanceof HTMLElement ? event.currentTarget : null
  resetDraft()
  draftOpen.value = true
  void nextTick(() => draftHeading.value?.focus())
}
function closeDraft() {
  const trigger = draftTrigger
  draftTrigger = null
  draftOpen.value = false
  resetDraft()
  void nextTick(() => trigger?.focus())
}
function edit(profile: ChainProfile, event: MouseEvent) {
  openDraft(event)
  baseProfile.value = profile
  Object.assign(draft, { name: profile.name, provider: profile.provider, region: profile.region, min_cny: profile.min_cny,
    max_cny: profile.max_cny, daily_cny: profile.daily_cny, networks: [...(profile.networks ?? ['trc20'])],
    webhook_origin: profile.webhook_url ? new URL(profile.webhook_url).origin : '' })
  pilotUsers.value = profile.pilot_user_ids.join(', ')
}
function avoidParentSubmit(event: KeyboardEvent) {
  if (event.target instanceof HTMLInputElement && !event.isComposing) event.preventDefault()
}
function errorMessage(err: unknown) {
  const details = err as { reason?: string; code?: string }
  const key = `cryptoRecharge.admin.errors.${details?.reason || details?.code || 'request_failed'}`
  return te(key) ? t(key) : t('cryptoRecharge.errors.request_failed')
}
async function action(task: () => Promise<void>, errorTarget = error) {
  if (busy.value) return
  busy.value = true
  notice.value = errorTarget.value = ''
  try {
    await task()
  } catch (err) {
    if (!reading.signal.aborted && !isStepUpCancelled(err)) {
      const target = draftOpen.value ? errorTarget : error
      target.value = errorMessage(err)
    }
  } finally {
    busy.value = false
  }
}
async function reload() { state.value = await chainRechargeAdminAPI.read(reading.signal) }
async function load() { await action(reload) }
function onToggle(event: Event) {
  if ((event.currentTarget as HTMLDetailsElement).open && !state.value) void load()
}
async function save() {
  const ids = pilotUsers.value.split(/[,\s]+/).filter(Boolean).map(Number)
  if (!draft.networks.length || !ids.length || ids.some(id => !Number.isSafeInteger(id) || id <= 0)) {
    draftError.value = t('cryptoRecharge.admin.errors.invalid_profile'); return
  }
  const input: ChainProfileInput = { ...draft, addresses: addresses.value.split(/[,\s]+/).filter(Boolean), pilot_user_ids: ids,
    base_profile_id: baseProfile.value?.id }
  await action(async () => {
    await stepUp.run(() => chainRechargeAdminAPI.save(input))
    closeDraft()
    await reload()
    notice.value = t('cryptoRecharge.admin.saved')
  }, draftError)
}
async function verify(profile: ChainProfile) {
  await action(async () => {
    try { await chainRechargeAdminAPI.verify(profile.id) } finally { await reload() }
    notice.value = t('cryptoRecharge.admin.verifyDone')
  })
}
async function stop() {
  await action(async () => { await chainRechargeAdminAPI.setAdmission('off'); await reload(); notice.value = t('cryptoRecharge.admin.stopped') })
}
async function applyChange() {
  const selected = confirm.value
  if (!selected) return
  await action(async () => {
    if (selected.mode === 'adopt') await stepUp.run(() => chainRechargeAdminAPI.adopt(selected.profile.id))
    else await stepUp.run(() => chainRechargeAdminAPI.setAdmission(selected.mode as 'pilot' | 'public', selected.profile.id))
    confirm.value = null
    await reload()
    notice.value = t('cryptoRecharge.admin.updated')
  })
}
onBeforeUnmount(() => { reading.abort(); stepUp.onCancel(); resetDraft() })
</script>

<style scoped>
.chain-collection-summary { list-style: none; }
.chain-collection-summary::-webkit-details-marker { display: none; }
.chain-collection-summary:hover { background: var(--color-surface-soft); }
</style>

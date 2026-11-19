<template>
  <AppLayout>
    <div class="console-data-page console-admin-page console-admin-sms w-full min-w-0 space-y-5">
      <header class="console-data-heading console-admin-heading flex flex-wrap items-end justify-between gap-3">
        <div class="min-w-0">
          <p class="text-xs font-semibold uppercase tracking-[0.14em] text-cyan-600 dark:text-cyan-400">{{ t('sms.admin.eyebrow') }}</p>
          <h1 class="console-data-title mt-1 text-2xl font-semibold text-gray-900 dark:text-white">{{ t('nav.smsManagement') }}</h1>
          <p class="console-data-description mt-1 max-w-3xl text-sm text-gray-500 dark:text-gray-400">{{ t('sms.admin.description') }}</p>
        </div>
        <button
          type="button"
          class="btn btn-secondary"
          :disabled="loading"
          :title="t('common.refresh')"
          :aria-label="t('common.refresh')"
          @click="load"
        >
          <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" aria-hidden="true" />
        </button>
      </header>

      <section class="card flex flex-col gap-4 p-5 sm:flex-row sm:items-center sm:justify-between">
        <div class="min-w-0">
          <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('sms.admin.enableTitle') }}</h2>
          <p class="mt-1 max-w-3xl text-sm text-gray-500 dark:text-gray-400">{{ t('sms.admin.enableDescription') }}</p>
        </div>
        <label class="inline-flex min-h-11 shrink-0 cursor-pointer items-center gap-3 self-start sm:self-center" :class="savingEnabled ? 'cursor-wait opacity-70' : ''">
          <input
            v-model="enabled"
            type="checkbox"
            class="peer sr-only"
            :disabled="savingEnabled"
            :aria-label="t('sms.admin.switchLabel')"
            @change="toggle"
          />
          <span class="relative h-6 w-11 rounded-full bg-gray-300 transition-[background-color] duration-200 after:absolute after:left-0.5 after:top-0.5 after:h-5 after:w-5 after:rounded-full after:bg-white after:shadow-sm after:transition-transform after:duration-200 peer-checked:bg-primary-600 peer-checked:after:translate-x-5 peer-focus-visible:ring-2 peer-focus-visible:ring-primary-500 peer-focus-visible:ring-offset-2 dark:bg-dark-600 dark:peer-focus-visible:ring-offset-dark-800" />
          <span class="min-w-12 text-sm font-medium text-gray-700 dark:text-gray-200">{{ enabled ? t('common.enabled') : t('common.disabled') }}</span>
        </label>
      </section>

      <section class="card sms-pricing p-5">
        <div>
          <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('sms.admin.pricingTitle') }}</h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('sms.admin.pricingDescription') }}</p>
        </div>
        <div class="sms-pricing-layout">
          <div class="sms-pricing-fields">
            <div class="sms-pricing-field-group">
              <label class="block"><span class="input-label">{{ t('sms.admin.costMultiplier') }}</span><input v-model.number="pricing.cost_multiplier" class="input" type="number" min="0.01" step="0.01" /></label>
              <label class="block"><span class="input-label">{{ t('sms.admin.fixedMarkup') }}</span><input v-model.number="pricing.fixed_markup" class="input" type="number" min="0" step="0.0001" /></label>
              <label class="block"><span class="input-label">{{ t('sms.admin.unknownGradeMultiplier') }}</span><input v-model.number="pricing.unknown_grade_multiplier" class="input" type="number" min="0.01" step="0.01" /></label>
              <label class="block"><span class="input-label">{{ t('sms.admin.unknownGradeFixedMarkup') }}</span><input v-model.number="pricing.unknown_grade_fixed_markup" class="input" type="number" min="0" step="0.0001" /></label>
            </div>
            <div class="sms-pricing-field-group sms-pricing-field-group--rules">
              <label class="block"><span class="input-label">{{ t('sms.admin.temporaryExpiryMinutes') }}</span><input v-model.number="pricing.temporary_expiry_minutes" class="input" type="number" min="1" max="1440" step="1" /></label>
              <label class="block"><span class="input-label">{{ t('sms.admin.cancelAfterMinutes') }}</span><input v-model.number="pricing.self_service_cancel_after_minutes" class="input" type="number" min="0" max="1440" step="1" /></label>
              <label class="sms-pricing-batch block"><span class="input-label">{{ t('sms.admin.batchPurchaseLimit') }}</span><input v-model.number="pricing.batch_purchase_limit" class="input" :class="batchPurchaseLimitError ? 'border-red-500 focus-visible:border-red-500 focus-visible:ring-red-500/30' : ''" type="number" min="1" max="50" step="1" :aria-invalid="batchPurchaseLimitError ? 'true' : undefined" aria-describedby="sms-admin-batch-limit-hint" /><span id="sms-admin-batch-limit-hint" class="mt-1 block text-xs text-gray-500 dark:text-gray-400">{{ batchPurchaseLimitError || t('sms.admin.batchPurchaseLimitHint') }}</span></label>
            </div>
          </div>
          <div class="sms-pricing-grades overflow-x-auto overscroll-x-contain focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-500" tabindex="0" :aria-label="t('sms.admin.successGrade')">
            <table class="w-full min-w-[400px] text-left text-sm">
              <thead class="text-xs text-gray-500"><tr><th class="px-3 py-3">{{ t('sms.admin.successGrade') }}</th><th class="px-3 py-3">{{ t('sms.admin.gradeMultiplier') }}</th><th class="px-3 py-3">{{ t('sms.admin.gradeFixedMarkup') }}</th></tr></thead>
              <tbody><tr v-for="grade in successGrades" :key="grade"><td class="px-3 py-3 font-semibold"><span class="sms-pricing-grade">{{ grade }}</span></td><td class="px-3 py-3"><input v-model.number="pricing.grade_multipliers[grade]" class="input" type="number" min="0.01" step="0.01" :aria-label="`${t('sms.admin.gradeMultiplier')} - ${grade}`" /></td><td class="px-3 py-3"><input v-model.number="pricing.grade_fixed_markups[grade]" class="input" type="number" min="0" step="0.0001" :aria-label="`${t('sms.admin.gradeFixedMarkup')} - ${grade}`" /></td></tr></tbody>
            </table>
          </div>
        </div>
        <div class="sms-pricing-actions flex justify-end"><button type="button" class="btn btn-primary" :disabled="pricingSaving || !!batchPurchaseLimitError" @click="savePricing">{{ pricingSaving ? t('sms.admin.saving') : t('sms.admin.savePricing') }}</button></div>
      </section>

      <section class="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
        <div v-for="item in statItems" :key="item.key" class="card p-4">
          <div class="text-xs uppercase tracking-wide text-gray-500">{{ item.label }}</div>
          <div class="mt-1 text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">{{ item.value }}</div>
        </div>
      </section>

      <section class="card overflow-hidden">
        <div class="border-b border-gray-200 px-5 py-4 dark:border-dark-700">
          <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('sms.admin.providers') }}</h2>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full min-w-[1280px] text-left text-sm">
            <thead class="whitespace-nowrap bg-gray-50 text-xs uppercase text-gray-500 dark:bg-dark-800">
              <tr>
                <th class="px-5 py-3">{{ t('sms.admin.name') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.code') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.baseUrl') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.credential') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.health') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.syncCatalog') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.enabled') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.action') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="provider in providers" :key="provider.id" class="border-t border-gray-100 dark:border-dark-700" :class="isBetaProvider(provider) ? 'bg-gray-50/70 opacity-55 grayscale dark:bg-dark-800/50' : ''">
                <td class="px-5 py-3 font-medium text-gray-900 dark:text-white">
                  <div class="flex min-w-max items-center gap-2 whitespace-nowrap">
                    <span>{{ provider.name }}</span><span v-if="isBetaProvider(provider)" class="rounded bg-gray-200 px-2 py-0.5 text-[10px] font-bold tracking-wider text-gray-600 dark:bg-dark-600 dark:text-gray-300">BETA</span>
                    <a
                      v-if="providerPortalUrl(provider)"
                      :href="providerPortalUrl(provider)"
                      target="_blank"
                      rel="noopener noreferrer"
                      class="inline-flex min-h-8 items-center gap-1 rounded-md px-2 text-xs font-medium text-primary-600 transition-colors hover:bg-primary-50 hover:text-primary-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:text-primary-300 dark:hover:bg-primary-950/30 dark:hover:text-primary-200"
                      :title="t('sms.admin.openProvider')"
                    >
                      <Icon name="externalLink" size="xs" aria-hidden="true" />
                      <span>{{ t('sms.admin.portal') }}</span>
                    </a>
                  </div>
                </td>
                <td class="whitespace-nowrap px-5 py-3 font-mono text-xs text-gray-600 dark:text-gray-300">{{ provider.code }}</td>
                <td class="px-5 py-3"><input v-model="provider.base_url" class="input min-w-52" :disabled="isBetaProvider(provider)" :aria-label="`${t('sms.admin.baseUrl')} - ${provider.name}`" /></td>
                <td class="px-5 py-3">
                  <input v-model="credentialDrafts[provider.id]" type="password" :disabled="isBetaProvider(provider)" autocomplete="new-password" class="input min-w-52" :placeholder="t('sms.admin.credentialPlaceholder')" :aria-label="`${t('sms.admin.credential')} - ${provider.name}`" />
                </td>
                <td class="whitespace-nowrap px-5 py-3"><span class="badge" :class="provider.health_status === 'healthy' ? 'badge-success' : 'badge-warning'">{{ healthLabel(provider.health_status) }}</span></td>
                <td class="min-w-[280px] px-5 py-3">
                  <div v-if="!isBetaProvider(provider)" class="min-w-64 space-y-1 text-xs text-gray-500 dark:text-gray-400">
                    <div class="flex items-center gap-2">
                      <span class="badge" :class="catalogStatus[provider.code]?.status === 'succeeded' && !catalogStatus[provider.code]?.stale ? 'badge-success' : 'badge-warning'">{{ catalogStatusLabel(catalogStatus[provider.code]?.status) }}</span>
                      <button type="button" class="btn btn-secondary btn-sm" :disabled="syncingProviderCode === provider.code || !provider.enabled" @click="syncCatalog(provider)">{{ syncingProviderCode === provider.code ? t('sms.admin.syncingCatalog') : t('sms.admin.syncCatalog') }}</button>
                    </div>
                    <div>{{ t('sms.admin.catalogStats', { services: catalogStatus[provider.code]?.service_count ?? 0, countries: catalogStatus[provider.code]?.country_count ?? 0 }) }}</div>
                    <div v-if="catalogStatus[provider.code]?.last_success_at">{{ t('sms.admin.catalogLastSuccess', { time: formatDate(catalogStatus[provider.code]?.last_success_at) }) }}</div>
                    <div v-if="catalogStatus[provider.code]?.failure_reason" class="max-w-64 truncate text-red-500" :title="catalogStatus[provider.code]?.failure_reason">{{ catalogStatus[provider.code]?.failure_reason }}</div>
                  </div>
                  <span v-else class="text-xs text-gray-400">{{ t('sms.admin.catalogBetaPaused') }}</span>
                </td>
                <td class="w-20 whitespace-nowrap px-5 py-3 text-center"><input v-model="provider.enabled" type="checkbox" :disabled="isBetaProvider(provider)" class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500" :aria-label="t('sms.admin.providerEnabled', { name: provider.name })" @change="saveProvider(provider)" /></td>
                <td class="px-5 py-3"><div class="flex min-w-max flex-wrap gap-2"><button type="button" class="btn btn-secondary btn-sm" :disabled="isBetaProvider(provider)" @click="saveProvider(provider)">{{ t('sms.admin.save') }}</button><button v-if="supportsTestConnection(provider)" type="button" class="btn btn-secondary btn-sm" :disabled="testingProviderId === provider.id || isBetaProvider(provider)" :aria-busy="testingProviderId === provider.id" :title="t('sms.admin.testRequestNotice')" @click="testProvider(provider)">{{ testingProviderId === provider.id ? t('sms.admin.testing') : t('sms.admin.testConnection') }}</button></div></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section class="card overflow-hidden">
        <div class="border-b border-gray-200 px-5 py-4 dark:border-dark-700">
          <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('sms.admin.channels') }}</h2>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full min-w-[820px] text-left text-sm">
            <thead class="whitespace-nowrap bg-gray-50 text-xs uppercase text-gray-500 dark:bg-dark-800">
              <tr>
                <th class="px-5 py-3">{{ t('sms.admin.channels') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.providers') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.role') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.visible') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.health') }}</th>
                <th class="px-5 py-3">{{ t('sms.admin.enabled') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="channel in channels" :key="channel.id" class="border-t border-gray-100 dark:border-dark-700" :class="isBetaChannel(channel) ? 'bg-gray-50/70 opacity-55 grayscale dark:bg-dark-800/50' : ''">
                <td class="min-w-[220px] whitespace-nowrap px-5 py-3 font-medium text-gray-900 dark:text-white"><span>{{ channel.public_name }}</span> <span class="font-mono text-xs text-gray-500">{{ channel.code }}</span> <span v-if="isBetaChannel(channel)" class="ml-1 rounded bg-gray-200 px-2 py-0.5 text-[10px] font-bold tracking-wider text-gray-600 dark:bg-dark-600 dark:text-gray-300">BETA</span></td>
                <td class="min-w-[140px] whitespace-nowrap px-5 py-3"><span class="font-medium text-gray-700 dark:text-gray-200">{{ providerName(channel.provider_id) }}</span></td>
                <td class="whitespace-nowrap px-5 py-3">{{ roleLabel(channel.role) }}</td>
                <td class="w-24 whitespace-nowrap px-5 py-3 text-center"><input v-model="channel.visible" type="checkbox" :disabled="isBetaChannel(channel)" class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500" :aria-label="t('sms.admin.channelVisible', { name: channel.public_name })" @change="saveChannel(channel)" /></td>
                <td class="w-24 whitespace-nowrap px-5 py-3 text-center"><input v-model="channel.healthy" type="checkbox" :disabled="isBetaChannel(channel)" class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500" :aria-label="t('sms.admin.channelHealthy', { name: channel.public_name })" @change="saveChannel(channel)" /></td>
                <td class="w-24 whitespace-nowrap px-5 py-3 text-center"><input v-model="channel.enabled" type="checkbox" :disabled="isBetaChannel(channel)" class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500" :aria-label="t('sms.admin.channelEnabled', { name: channel.public_name })" @change="saveChannel(channel)" /></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import adminSMS from '@/api/admin/sms'
import type { SMSCatalogSyncStatus, SMSChannelAdmin, SMSPricingSettings, SMSProviderAdmin } from '@/api/admin/sms'
import { useAppStore } from '@/stores'

const { t, locale } = useI18n()
const appStore = useAppStore()
const providers = ref<SMSProviderAdmin[]>([])
const channels = ref<SMSChannelAdmin[]>([])
const stats = ref<Record<string, number | boolean>>({})
const enabled = ref(false)
const loading = ref(false)
const savingEnabled = ref(false)
const testingProviderId = ref<number | null>(null)
const syncingProviderCode = ref('')
const catalogStatus = ref<Record<string, SMSCatalogSyncStatus | undefined>>({})
const credentialDrafts = ref<Record<number, string>>({})
const pricing = ref<SMSPricingSettings>({ cost_multiplier: 1.3, fixed_markup: 0, unknown_grade_multiplier: 1, unknown_grade_fixed_markup: 0, temporary_expiry_minutes: 10, self_service_cancel_after_minutes: 1, batch_purchase_limit: 5, grade_multipliers: { S: 1, A: 1, B: 1, C: 1, D: 1 }, grade_fixed_markups: { S: 0, A: 0, B: 0, C: 0, D: 0 } })
const pricingSaving = ref(false)
const batchPurchaseLimitError = computed(() => {
  const value = pricing.value.batch_purchase_limit
  return Number.isInteger(value) && value >= 1 && value <= 50
    ? ''
    : t('sms.admin.batchPurchaseLimitInvalid', { min: 1, max: 50 })
})
const successGrades = ['S', 'A', 'B', 'C', 'D']

const providerPortals: Record<string, string> = {
  '5sim': 'https://5sim.net/',
  smspva: 'https://smspva.com/',
  smspool: 'https://smspool.net/',
  sms_activate: 'https://sms-activate.org/',
  onlinesim: 'https://onlinesim.io/',
  pingme: 'https://pingme.tel/',
}
const statOrder = ['completed', 'feature_enabled', 'orders', 'refunded', 'revenue'] as const
const statItems = computed(() => statOrder.filter((key) => key in stats.value).map((key) => ({
  key,
  label: t(`sms.admin.stats.${key}`),
  value: key === 'feature_enabled' ? (stats.value[key] ? t('common.enabled') : t('common.disabled')) : stats.value[key],
})))

function providerPortalUrl(provider: SMSProviderAdmin) {
  return providerPortals[provider.code] || ''
}

function isBetaProvider(provider: SMSProviderAdmin) {
  return !['5sim', 'smspva'].includes(provider.code.toLowerCase())
}

function isBetaChannel(channel: SMSChannelAdmin) {
  const provider = providers.value.find(item => item.id === channel.provider_id)
  return !provider || isBetaProvider(provider)
}

function providerName(providerId?: number) {
  if (providerId == null) return '-'
  return providers.value.find(item => item.id === providerId)?.name || '-'
}

function catalogStatusLabel(status?: string) {
  const normalized = status || 'never'
  return t(`sms.admin.catalogStatus.${normalized}`)
}

function supportsTestConnection(provider: SMSProviderAdmin) {
  return ['5sim', 'smspva'].includes(provider.code.toLowerCase())
}

function errorMessage(error: unknown, fallback: string) {
  return (error as { message?: string })?.message || fallback
}

function healthLabel(status: string) {
  const labels: Record<string, string> = {
    healthy: t('sms.admin.status.healthy'),
    degraded: t('sms.admin.status.degraded'),
    unavailable: t('sms.admin.status.unavailable'),
    disabled: t('sms.admin.status.disabled'),
    unknown: t('sms.admin.status.unknown'),
  }
  return labels[status] || status
}

function roleLabel(role: string) {
  return role === 'primary' ? t('sms.admin.primary') : role === 'backup' ? t('sms.admin.backup') : role
}

function normalizeBatchPurchaseLimit(value: unknown) {
  const parsed = Number(value)
  return Number.isInteger(parsed) ? Math.min(50, Math.max(1, parsed)) : 5
}

async function load() {
  loading.value = true
  try {
    const pricingRequest = typeof adminSMS.pricing === 'function'
      ? Promise.resolve(adminSMS.pricing()).then((value) => value || pricing.value).catch(() => pricing.value)
      : Promise.resolve(pricing.value)
    const [nextProviders, nextChannels, nextStats, nextPricing] = await Promise.all([adminSMS.providers(), adminSMS.channels(), adminSMS.stats(), pricingRequest])
    providers.value = nextProviders
    const statuses = await Promise.all(nextProviders.filter(provider => !isBetaProvider(provider)).map(async provider => {
      try { return [provider.code, await adminSMS.catalogSyncStatus(provider.code)] as const }
      catch { return [provider.code, undefined] as const }
    }))
    catalogStatus.value = Object.fromEntries(statuses)
    credentialDrafts.value = Object.fromEntries(nextProviders.map((provider) => [provider.id, '']))
    channels.value = nextChannels
    stats.value = nextStats
    enabled.value = Boolean(stats.value.feature_enabled)
    pricing.value = { ...pricing.value, ...nextPricing, batch_purchase_limit: normalizeBatchPurchaseLimit(nextPricing.batch_purchase_limit), grade_multipliers: { ...pricing.value.grade_multipliers, ...nextPricing.grade_multipliers }, grade_fixed_markups: { ...pricing.value.grade_fixed_markups, ...nextPricing.grade_fixed_markups } }
  } catch (error) {
    appStore.showError(errorMessage(error, t('sms.user.errors.unavailable')))
  } finally {
    loading.value = false
  }
}

async function savePricing() {
  if (batchPurchaseLimitError.value) {
    appStore.showError(batchPurchaseLimitError.value)
    return
  }
  pricingSaving.value = true
  try {
    pricing.value = await adminSMS.updatePricing(pricing.value)
    appStore.showSuccess(t('sms.admin.pricingSaved'))
  } catch (error) {
    appStore.showError(errorMessage(error, t('sms.admin.pricingSaveFailed')))
  } finally {
    pricingSaving.value = false
  }
}

async function toggle() {
  const nextValue = enabled.value
  savingEnabled.value = true
  try {
    await adminSMS.setEnabled(nextValue)
    await load()
  } catch (error) {
    enabled.value = !nextValue
    appStore.showError(errorMessage(error, t('sms.admin.enableTitle')))
  } finally {
    savingEnabled.value = false
  }
}

async function saveProvider(provider: SMSProviderAdmin) {
  if (isBetaProvider(provider)) return
  const credential = (credentialDrafts.value[provider.id] || '').trim()
  if (!credential && !provider.credential_configured) {
    appStore.showError(t('sms.admin.credentialRequired'))
    return
  }
  try {
    await adminSMS.updateProvider(provider.id, { enabled: provider.enabled, base_url: provider.base_url, credential_ref: credential || undefined })
    if (credential) provider.credential_configured = true
    credentialDrafts.value[provider.id] = ''
  } catch (error) {
    appStore.showError(errorMessage(error, t('sms.admin.providers')))
  }
}

async function testProvider(provider: SMSProviderAdmin) {
  testingProviderId.value = provider.id
  try {
    const result = await adminSMS.testProvider(provider.id)
    provider.health_status = result.health_status
    appStore.showSuccess(`${t('sms.admin.testSuccess')} (${result.latency_ms}ms)`)
  } catch (error) {
    appStore.showError(errorMessage(error, t('sms.admin.testFailed')))
  } finally {
    testingProviderId.value = null
  }
}

function formatDate(value?: string) {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString(locale.value)
}

async function syncCatalog(provider: SMSProviderAdmin) {
  if (isBetaProvider(provider) || !provider.enabled) return
  syncingProviderCode.value = provider.code
  try {
    await adminSMS.syncCatalog(provider.code)
    catalogStatus.value[provider.code] = await adminSMS.catalogSyncStatus(provider.code)
    appStore.showSuccess('供应商目录同步完成')
  } catch (error) {
    appStore.showError(errorMessage(error, '供应商目录同步失败'))
  } finally {
    syncingProviderCode.value = ''
  }
}

async function saveChannel(channel: SMSChannelAdmin) {
  if (isBetaChannel(channel)) return
  try {
    await adminSMS.updateChannel(channel.id, { enabled: channel.enabled, visible: channel.visible, healthy: channel.healthy, provider_id: channel.provider_id })
    await load()
  } catch (error) {
    appStore.showError(errorMessage(error, t('sms.admin.channels')))
  }
}


onMounted(load)
</script>

<style scoped>
.sms-pricing {
  display: grid;
  gap: 20px;
}

.sms-pricing-layout,
.sms-pricing-fields,
.sms-pricing-field-group {
  display: grid;
  min-width: 0;
  gap: 16px;
}

.sms-pricing-fields {
  align-content: start;
  gap: 20px;
}

.sms-pricing-field-group > label {
  display: flex;
  min-width: 0;
  flex-direction: column;
}

.sms-pricing-field-group > label > .input {
  margin-top: auto;
}

.sms-pricing-field-group--rules {
  padding-top: 20px;
  border-top: 1px solid var(--color-border-subtle);
}

.sms-pricing-grades {
  min-width: 0;
  align-self: start;
  border: 1px solid var(--color-border);
  border-radius: 12px;
  background: var(--color-surface);
}

.sms-pricing-grades table {
  table-layout: fixed;
}

.sms-pricing-grades th {
  background: var(--color-surface-soft);
  color: var(--color-text-secondary);
  font-weight: 550;
}

.sms-pricing-grades th:first-child {
  width: 22%;
}

.sms-pricing-grades tbody tr {
  border-top: 1px solid var(--color-border-subtle);
}

.sms-pricing-grade {
  display: inline-flex;
  width: 32px;
  height: 32px;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--color-primary-border);
  border-radius: 9px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.sms-pricing-actions {
  padding-top: 16px;
  border-top: 1px solid var(--color-border-subtle);
}

@media (min-width: 560px) {
  .sms-pricing-field-group {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .sms-pricing-batch {
    grid-column: 1 / -1;
  }
}

@media (min-width: 1200px) {
  .sms-pricing-layout {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 28px;
    align-items: start;
  }
}

@media (max-width: 559px) {
  .sms-pricing-actions .btn {
    width: 100%;
  }
}
</style>

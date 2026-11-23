<template>
  <div class="plaza-pricing-block">
    <PlazaDiscountBadge v-if="headlineOffer" :offer="headlineOffer" :hint="headlineOfferHint" />
  <div
    ref="pricingRegion"
    class="plaza-pricing-table"
    role="region"
    :aria-label="`${t('modelPlaza.table.paidPrice')} / ${t('modelPlaza.table.officialPrice')}`"
    tabindex="0"
  >
    <table class="w-full table-fixed border-collapse text-sm tabular-nums">
      <colgroup>
        <col class="pz-col-model" />
        <col class="pz-col-input" />
        <col class="pz-col-output" />
        <col class="pz-col-cache" />
        <col class="pz-col-input" />
        <col class="pz-col-output" />
        <col class="pz-col-cache" />
        <col class="pz-col-rate" />
      </colgroup>
      <thead>
        <tr
          class="text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-dark-400"
        >
          <th
            rowspan="2"
            scope="col"
            class="pz-model-cell border-r border-gray-100 py-2.5 pl-5 pr-4 text-left align-middle dark:border-dark-700/60"
          >
            {{ t('modelPlaza.table.model') }}
          </th>
          <th scope="colgroup" colspan="3" class="pz-bg pt-2 text-center">
            <div class="pz-title border-b pb-2 font-semibold">
              {{ t('modelPlaza.table.paidPrice') }}
              <span class="pz-unit ml-1 normal-case font-normal">{{ t('modelPlaza.table.unitPerMillion') }}</span>
            </div>
          </th>
          <th
            colspan="3"
            scope="colgroup"
            class="pz-official-heading border-l border-gray-100 pt-2 text-center dark:border-dark-700/60"
          >
            <div class="border-b border-gray-200 pb-2 text-gray-400 dark:border-dark-600 dark:text-dark-500">
              {{ t('modelPlaza.table.officialPrice') }}
              <span class="ml-1 normal-case font-normal text-gray-400 dark:text-dark-500">{{ t('modelPlaza.table.unitPerMillion') }}</span>
            </div>
          </th>
          <th
            rowspan="2"
            scope="col"
            class="pz-rate-cell border-l border-gray-100 py-2.5 pl-3 pr-5 text-right align-middle dark:border-dark-700/60"
          >
            {{ t('modelPlaza.table.rate') }}
          </th>
        </tr>
        <tr
          class="border-b border-gray-200 text-left text-[11px] font-medium uppercase leading-4 tracking-wide text-gray-400 dark:border-dark-700 dark:text-dark-500"
        >
          <th scope="col" class="pz-bg px-3 py-2 font-medium">{{ t('modelPlaza.table.input') }}</th>
          <th scope="col" class="pz-bg px-3 py-2 font-medium">{{ t('modelPlaza.table.output') }}</th>
          <th scope="col" class="pz-bg px-3 py-2 font-medium">{{ t('modelPlaza.table.cache') }}</th>
          <th scope="col" class="border-l border-gray-100 px-3 py-2 font-medium dark:border-dark-700/60">
            {{ t('modelPlaza.table.input') }}
          </th>
          <th scope="col" class="px-3 py-2 font-medium">{{ t('modelPlaza.table.output') }}</th>
          <th scope="col" class="px-3 py-2 font-medium">{{ t('modelPlaza.table.cache') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="{ model: m, period, key, offer } in rows"
          :key="key"
          :class="{
            'pz-offer-row': offer?.status === 'discount',
            'pz-extended-cache-row': tokenIntervals(m).some(iv => iv.cache_write_1h_price != null || iv.cache_write_12h_price != null)
              || officialIntervals(m).some(iv => iv.cache_write_1h_price != null || iv.cache_write_12h_price != null)
          }"
          class="border-b border-gray-100 transition-colors last:border-b-0 hover:bg-gray-50/70 dark:border-dark-800 dark:hover:bg-dark-800/50"
        >
          <!-- 模型名 + 非 token 计费模式徽章;分时时段行额外标注时段 -->
          <td class="pz-model-cell border-r border-gray-100 py-2.5 pl-5 pr-4 align-middle dark:border-dark-700/60">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="inline-flex min-w-0 items-center gap-1">
                <span class="pz-model-name min-w-0 break-words font-medium text-gray-900 dark:text-white">{{ m.name }}</span>
                <button
                  type="button"
                  class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:text-dark-300 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                  :title="t('modelPlaza.table.copyModelId', { model: m.name })"
                  :aria-label="t('modelPlaza.table.copyModelId', { model: m.name })"
                  @click="copyToClipboard(m.name)"
                >
                  <Icon name="copy" size="sm" aria-hidden="true" />
                </button>
              </span>
              <!-- 时段徽章紧跟模型名,其余徽章排在后面,空间不足时先换行的是它们 -->
              <span
                v-if="period"
                class="inline-flex items-center whitespace-nowrap rounded-md bg-gray-100 px-1 py-0.5 font-mono text-[10px] font-medium text-gray-500 dark:bg-dark-700/70 dark:text-dark-300"
                :title="timePricingRowHint(m)"
              >
                <span v-if="m.time_pricing?.weekdays_only" class="mr-1 font-sans">{{
                  t('modelPlaza.table.timePricingWeekdays')
                }}</span>
                {{ formatTimeWindow(period) }}
              </span>
              <span
                v-if="platform && m.platform !== platform"
                :class="[
                  'inline-flex items-center rounded-md px-1.5 py-0.5 text-[10px] font-medium',
                  platformBadgeLightClass(m.platform)
                ]"
              >
                {{ platformLabel(m.platform) }}
              </span>
              <span
                v-if="billingMode(m) !== BILLING_MODE_TOKEN"
                class="rounded-md bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-500 dark:bg-dark-700/70 dark:text-dark-300"
              >
                {{ billingModeLabel(m) }}
              </span>
              <span
                v-if="m.long_context_basis === 'marginal'"
                class="rounded-md bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-500 dark:bg-dark-700/70 dark:text-dark-300"
                :title="t('modelPlaza.table.tierHintMarginal')"
              >
                {{ t('modelPlaza.table.marginalBadge') }}
              </span>
              <span
                v-for="([effort, multiplier]) in reasoningEffortMultipliers(m)"
                :key="effort"
                class="rounded-md bg-amber-50 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-900/20 dark:text-amber-300"
                :title="t('modelPlaza.table.reasoningMultiplierHint', { effort, multiplier })"
                :data-reasoning-effort="effort"
              >
                {{ t('modelPlaza.table.reasoningMultiplierBadge', { effort, multiplier }) }}
              </span>
            </div>
            <PlazaDiscountBadge
              v-if="offer?.status === 'discount'"
              :offer="offer"
              :hint="comparisonHint(offer)"
              compact
            />
            <span
              v-else-if="offer"
              class="mt-1 inline-flex max-w-full items-center rounded-md px-1.5 py-0.5 text-[10px] font-medium"
              :class="offer.status === 'above_official'
                ? 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300'
                : 'bg-gray-100 text-gray-500 dark:bg-dark-700/70 dark:text-dark-300'"
              :title="comparisonHint(offer)"
              :data-plaza-comparison-status="offer.status"
              role="note"
            >{{ comparisonStatusLabel(offer) }}</span>
          </td>

          <!-- token 计费:输入 / 输出 / 缓存(写/读),有阶梯时每档一行;档位标签只放输入列,其余列按行对齐 -->
          <template v-if="billingMode(m) === BILLING_MODE_TOKEN">
            <td class="pz-cell px-3 py-2.5 align-middle font-mono font-semibold text-gray-900 dark:text-gray-50">
              <template v-if="tokenIntervals(m).length">
                <div
                  v-for="(iv, idx) in tokenIntervals(m)"
                  :key="idx"
                  class="pz-tier-row pz-tier-price text-xs leading-5"
                >
                  <span class="pz-tier-label font-sans font-normal text-gray-400 dark:text-dark-500" :title="tierHint(m)">{{ tierLabel(iv) }}</span>{{ ' ' }}
                  <span class="pz-price-value">{{ paidPerMillion(iv.input_price, period) }}</span>
                </div>
              </template>
              <template v-else>{{ paidPerMillion(m.pricing?.input_price, period) }}</template>
            </td>
            <td class="pz-cell px-3 py-2.5 align-middle font-mono font-semibold text-gray-900 dark:text-gray-50">
              <template v-if="tokenIntervals(m).length">
                <div
                  v-for="(iv, idx) in tokenIntervals(m)"
                  :key="idx"
                  class="pz-tier-row pz-tier-price text-xs leading-5"
                  :title="tierHint(m)"
                >
                  <span class="pz-price-value">{{ paidPerMillion(iv.output_price, period) }}</span>
                </div>
              </template>
              <template v-else>{{ paidPerMillion(m.pricing?.output_price, period) }}</template>
            </td>
            <td class="pz-cell pz-cache-cell px-3 py-2.5 align-middle">
              <template v-if="hasTierCachePricing(tokenIntervals(m))">
                <div
                  v-for="(iv, idx) in tokenIntervals(m)"
                  :key="idx"
                  class="pz-tier-row pz-cache-stack font-mono text-xs leading-5 text-gray-800 dark:text-gray-200"
                  :title="tierHint(m)"
                >
                  <template v-if="iv.cache_write_price != null || iv.cache_write_1h_price != null || iv.cache_write_12h_price != null || iv.cache_read_price != null">
                    <span class="pz-cache-item">
                      <span class="pz-cache-label font-sans font-normal">{{ t('modelPlaza.table.cacheWriteShort') }}</span>
                      <span class="pz-price-value">{{ paidPerMillion(iv.cache_write_price, period) }}</span>
                    </span>
                    <span v-if="iv.cache_write_1h_price != null" class="pz-cache-item pz-cache-duration">
                      <span class="pz-cache-label font-sans font-normal">(1h</span>{{ ' ' }}<span class="pz-price-value">{{ paidPerMillion(iv.cache_write_1h_price, period) }})</span>
                    </span>
                    <span v-if="iv.cache_write_12h_price != null" class="pz-cache-item pz-cache-duration">
                      <span class="pz-cache-label font-sans font-normal">(12h</span>{{ ' ' }}<span class="pz-price-value">{{ paidPerMillion(iv.cache_write_12h_price, period) }})</span>
                    </span>
                    <span class="pz-cache-item">
                      <span class="pz-cache-label font-sans font-normal">{{ t('modelPlaza.table.cacheReadShort') }}</span>
                      <span class="pz-price-value">{{ paidPerMillion(iv.cache_read_price, period) }}</span>
                    </span>
                  </template>
                  <span v-else class="text-gray-400 dark:text-dark-500">-</span>
                </div>
              </template>
              <div
                v-else-if="hasCachePricing(m)"
                class="pz-cache-stack font-mono text-xs text-gray-800 dark:text-gray-200"
              >
                <div class="pz-cache-item">
                  <span class="pz-cache-label font-sans font-normal">{{ t('modelPlaza.table.cacheWrite') }}</span>
                  <span class="pz-price-value">{{ paidPerMillion(m.pricing?.cache_write_price, period) }}</span>
                </div>
                <div v-if="m.pricing?.cache_write_1h_price != null" class="pz-cache-item pz-cache-duration">
                  <span class="pz-cache-label font-sans font-normal">(1h</span>{{ ' ' }}<span class="pz-price-value">{{ paidPerMillion(m.pricing.cache_write_1h_price, period) }})</span>
                </div>
                <div v-if="m.pricing?.cache_write_12h_price != null" class="pz-cache-item pz-cache-duration">
                  <span class="pz-cache-label font-sans font-normal">(12h</span>{{ ' ' }}<span class="pz-price-value">{{ paidPerMillion(m.pricing.cache_write_12h_price, period) }})</span>
                </div>
                <div class="pz-cache-item">
                  <span class="pz-cache-label font-sans font-normal">{{ t('modelPlaza.table.cacheRead') }}</span>
                  <span class="pz-price-value">{{ paidPerMillion(m.pricing?.cache_read_price, period) }}</span>
                </div>
              </div>
              <span v-else class="text-gray-400 dark:text-dark-500">-</span>
            </td>
          </template>

          <!-- 按次 / 按图片计费:实付区整体合并,阶梯芯片或单一按次价 -->
          <template v-else>
            <td colspan="3" class="pz-cell px-3 py-2.5 align-middle">
              <div
                v-if="requestIntervals(m).length"
                class="flex flex-wrap items-center gap-1.5"
              >
                <span
                  v-for="(iv, idx) in requestIntervals(m)"
                  :key="idx"
                  class="inline-flex items-center gap-1 rounded-md bg-gray-100 px-2 py-0.5 font-mono text-xs text-gray-800 dark:bg-dark-700/60 dark:text-gray-200"
                >
                  <span class="font-sans text-gray-400 dark:text-dark-500">{{ tierLabel(iv) }}</span>
                  {{ paidRequestPrice(m, iv.per_request_price)
                  }}<span class="font-sans text-gray-400 dark:text-dark-500">{{ perUnitSuffix(m) }}</span>
                </span>
              </div>
              <template v-else-if="m.pricing?.per_request_price != null">
                <span class="font-mono font-semibold text-gray-900 dark:text-gray-50">
                  {{ paidRequestPrice(m, m.pricing.per_request_price) }}
                </span>
                <span class="ml-1 text-xs text-gray-400 dark:text-dark-500">{{ perUnitSuffix(m) }}</span>
              </template>
              <span v-else class="text-gray-400 dark:text-dark-500">-</span>
            </td>
          </template>

          <!-- 官方价格(参考价,不乘倍率;官方有阶梯时每档一行) -->
          <td
            class="pz-official-cell border-l border-gray-100 px-3 py-2.5 align-middle font-mono text-xs text-gray-500 dark:border-dark-700/60 dark:text-dark-400"
          >
            <template v-if="officialIntervals(m).length">
              <div
                v-for="(iv, idx) in officialIntervals(m)"
                :key="idx"
                class="pz-tier-row pz-tier-price leading-5"
              >
                <span class="pz-tier-label font-sans text-gray-400 dark:text-dark-500" :title="t('modelPlaza.table.tierHint')">{{ tierLabel(iv) }}</span>{{ ' ' }}
                <span class="pz-price-value">{{ official(iv.input_price) }}</span>
              </div>
            </template>
            <template v-else>{{ official(m.official_pricing?.input_price) }}</template>
          </td>
          <td class="pz-official-cell px-3 py-2.5 align-middle font-mono text-xs text-gray-500 dark:text-dark-400">
            <template v-if="officialIntervals(m).length">
              <div
                v-for="(iv, idx) in officialIntervals(m)"
                :key="idx"
                class="pz-tier-row pz-tier-price leading-5"
                :title="t('modelPlaza.table.tierHint')"
              >
                <span class="pz-price-value">{{ official(iv.output_price) }}</span>
              </div>
            </template>
            <template v-else>{{ official(m.official_pricing?.output_price) }}</template>
          </td>
          <td class="pz-official-cell pz-cache-cell px-3 py-2.5 align-middle">
            <template v-if="hasTierCachePricing(officialIntervals(m))">
              <div
                v-for="(iv, idx) in officialIntervals(m)"
                :key="idx"
                class="pz-tier-row pz-cache-stack font-mono text-xs leading-5 text-gray-500 dark:text-dark-400"
                :title="t('modelPlaza.table.tierHint')"
              >
                <template v-if="iv.cache_write_price != null || iv.cache_write_1h_price != null || iv.cache_write_12h_price != null || iv.cache_read_price != null">
                  <span class="pz-cache-item">
                    <span class="pz-cache-label font-sans">{{ t('modelPlaza.table.cacheWriteShort') }}</span>
                    <span class="pz-price-value">{{ official(iv.cache_write_price) }}</span>
                  </span>
                  <span v-if="iv.cache_write_1h_price != null" class="pz-cache-item pz-cache-duration">
                    <span class="pz-cache-label font-sans">(1h</span>{{ ' ' }}<span class="pz-price-value">{{ official(iv.cache_write_1h_price) }})</span>
                  </span>
                  <span v-if="iv.cache_write_12h_price != null" class="pz-cache-item pz-cache-duration">
                    <span class="pz-cache-label font-sans">(12h</span>{{ ' ' }}<span class="pz-price-value">{{ official(iv.cache_write_12h_price) }})</span>
                  </span>
                  <span class="pz-cache-item">
                    <span class="pz-cache-label font-sans">{{ t('modelPlaza.table.cacheReadShort') }}</span>
                    <span class="pz-price-value">{{ official(iv.cache_read_price) }}</span>
                  </span>
                </template>
                <span v-else class="text-gray-400 dark:text-dark-500">-</span>
              </div>
            </template>
            <div
              v-else-if="m.official_pricing && hasOfficialCache(m.official_pricing)"
              class="pz-cache-stack font-mono text-xs text-gray-500 dark:text-dark-400"
            >
              <div class="pz-cache-item">
                <span class="pz-cache-label font-sans font-normal">{{ t('modelPlaza.table.cacheWrite') }}</span>
                <span class="pz-price-value">{{ official(m.official_pricing.cache_write_price) }}</span>
              </div>
              <div v-if="m.official_pricing.cache_write_1h_price != null" class="pz-cache-item pz-cache-duration">
                <span class="pz-cache-label font-sans font-normal">(1h</span>{{ ' ' }}<span class="pz-price-value">{{ official(m.official_pricing.cache_write_1h_price) }})</span>
              </div>
              <div v-if="m.official_pricing.cache_write_12h_price != null" class="pz-cache-item pz-cache-duration">
                <span class="pz-cache-label font-sans font-normal">(12h</span>{{ ' ' }}<span class="pz-price-value">{{ official(m.official_pricing.cache_write_12h_price) }})</span>
              </div>
              <div class="pz-cache-item">
                <span class="pz-cache-label font-sans font-normal">{{ t('modelPlaza.table.cacheRead') }}</span>
                <span class="pz-price-value">{{ official(m.official_pricing.cache_read_price) }}</span>
              </div>
            </div>
            <span v-else class="text-gray-400 dark:text-dark-500">-</span>
          </td>

          <!-- 折扣倍率(分时时段行展示 生效倍率×时段倍率;生图独立倍率行展示独立倍率;专属倍率划线展示原倍率) -->
          <td
            class="pz-rate-cell border-l border-gray-100 py-2.5 pl-3 pr-5 text-right align-middle font-mono text-xs dark:border-dark-700/60"
          >
            <span
              v-if="period"
              class="font-bold text-primary-600 dark:text-primary-400"
              :title="t('modelPlaza.table.timePricingRateHint', { rate: effectiveRate, multiplier: period.multiplier })"
              >{{ periodRate(period) }}x</span
            >
            <span
              v-else-if="usesIndependentMediaRate(m)"
              class="font-bold text-gray-700 dark:text-gray-300"
              >{{ requestRate(m) }}x</span
            >
            <template v-else-if="hasCustomRate">
              <span class="mr-1 text-gray-400 line-through dark:text-dark-500">{{ rateMultiplier }}x</span>
              <span class="font-bold text-primary-600 dark:text-primary-400">{{ effectiveRate }}x</span>
            </template>
            <span v-else class="font-bold text-gray-700 dark:text-gray-300">{{ effectiveRate }}x</span>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, onUpdated, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { formatScaled, resolveIntervalPrices } from '@/utils/pricing'
import { platformBadgeLightClass, platformLabel } from '@/utils/platformColors'
import {
  getModelPlazaComparison,
  type ModelPlazaComparison,
  type ModelPlazaComparisonField,
  type ModelPlazaDiscount
} from '@/utils/modelPlazaDiscount'
import PlazaDiscountBadge from './PlazaDiscountBadge.vue'
import {
  BILLING_MODE_TOKEN,
  BILLING_MODE_IMAGE,
  BILLING_MODE_VIDEO,
  REASONING_EFFORT_LEVELS,
  type BillingMode
} from '@/constants/channel'
import type { PlazaModel, PlazaTimePricingPeriod } from '@/api/modelPlaza'
import type { UserPricingInterval } from '@/api/channels'

function reasoningEffortMultipliers(model: PlazaModel): [string, number][] {
  const multipliers = model.pricing?.reasoning_effort_multipliers
  return REASONING_EFFORT_LEVELS.flatMap(effort => {
    const multiplier = multipliers?.[effort]
    return typeof multiplier === 'number' && Number.isFinite(multiplier) && multiplier > 0
      ? [[effort, multiplier] as [string, number]]
      : []
  })
}

const props = defineProps<{
  models: PlazaModel[]
  /** 分组平台；跨平台模型额外展示平台标识。 */
  platform?: string
  /** 分组默认倍率。 */
  rateMultiplier: number
  /** 用户专属倍率;与默认不同,实付价按此计算并划线展示原倍率。 */
  userRateMultiplier?: number | null
  /** 生图独立倍率:true 时图片计费模型的实付倍率取 imageRateMultiplier,不取分组/专属倍率。 */
  imageRateIndependent?: boolean
  imageRateMultiplier?: number | null
  /** 视频独立倍率开启时，覆盖分组/用户专属倍率，与后端视频计费保持一致。 */
  videoRateIndependent?: boolean
  videoRateMultiplier?: number | null
  /**
   * 高峰窗口描述(含倍率与服务器时区标注),空串/缺省 = 分组未启用高峰。
   * 表格所有价格均为不含高峰因子的口径,该窗口仅用于分时时段行的 tooltip 披露:
   * 与高峰重叠的部分实付还会再乘高峰倍率。
   */
  peakWindow?: string
  peakRateMultiplier?: number | null
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const PER_MILLION = 1_000_000

/**
 * 展示顺序:
 * 1. token 计费的排在前,按图/按次计费的沉到末尾——它们的官方 token 价与实付的按张/按次价不同量纲,混排无意义;
 * 2. 组内按官方输出价从高到低,无官方价的排最后;
 * 3. 同价按名称降序(新版本号在前,如 gpt-5.6 先于 gpt-5.5)。
 */
const sortedModels = computed(() => {
  return [...props.models].sort((a, b) => {
    const ta = billingMode(a) === BILLING_MODE_TOKEN
    const tb = billingMode(b) === BILLING_MODE_TOKEN
    if (ta !== tb) return ta ? -1 : 1
    const pa = a.official_pricing?.output_price ?? null
    const pb = b.official_pricing?.output_price ?? null
    if (pa != null && pb != null && pa !== pb) return pb - pa
    if (pa != null && pb == null) return -1
    if (pa == null && pb != null) return 1
    return b.name.localeCompare(a.name)
  })
})

const effectiveRate = computed(() => props.userRateMultiplier ?? props.rateMultiplier)
const hasCustomRate = computed(
  () => props.userRateMultiplier != null && props.userRateMultiplier !== props.rateMultiplier
)

function billingMode(m: PlazaModel): BillingMode {
  return (m.pricing?.billing_mode || BILLING_MODE_TOKEN) as BillingMode
}

function billingModeLabel(m: PlazaModel): string {
  return billingMode(m) === BILLING_MODE_IMAGE
    ? t('modelPlaza.table.perImage')
    : t('modelPlaza.table.perRequest')
}

/** 价格统一保底 2 位小数,更长的有效小数原样保留。 */
const MIN_DECIMALS = 2

/** 表格行:每个模型一行标准价;配置了分时倍率的模型再按时段各加一行。 */
interface PlazaRow {
  model: PlazaModel
  period: PlazaTimePricingPeriod | null
  key: string
  offer: ModelPlazaComparison | null
}

const rows = computed<PlazaRow[]>(() =>
  sortedModels.value.flatMap((m) => {
    const base: PlazaRow = {
      model: m, period: null, key: `${m.platform}:${m.name}`,
      offer: getModelPlazaComparison(m, effectiveRate.value)
    }
    const periodRows = timePeriods(m).map<PlazaRow>((p, idx) => ({
      model: m,
      period: p,
      key: `${m.platform}:${m.name}:${idx}`,
      offer: getModelPlazaComparison(m, periodRate(p))
    }))
    return [base, ...periodRows]
  })
)

// Headline offers use standard rows only; time-window prices stay on their named row.
const headlineOffer = computed<ModelPlazaDiscount | null>(() => {
  const standardRows = rows.value.filter(row => !row.period)
  const offers = standardRows.flatMap(row => row.offer?.status === 'discount' ? [row.offer] : [])
  if (!offers.length) return null
  const best = offers.reduce((a, b) => a.ratio < b.ratio ? a : b)
  const excludedFields = [...new Set(standardRows.flatMap(row => row.offer?.excludedFields ?? []))]
  return {
    status: 'discount',
    ratio: best.ratio,
    isPartial: offers.length < standardRows.length || offers.some(offer => offer.isPartial),
    excludedFields,
    isStartingAt: offers.length < standardRows.length || offers.some(offer =>
      offer.isStartingAt || Math.abs(offer.ratio - best.ratio) > 1e-9
    )
  }
})

const headlineOfferHint = computed(() => headlineOffer.value?.isPartial
  ? t('modelPlaza.promotion.headlinePartialComparisonHint')
  : t('modelPlaza.promotion.comparisonHint'))

const comparisonFieldLabelKeys: Record<ModelPlazaComparisonField, string> = {
  input_price: 'modelPlaza.promotion.comparisonFields.input',
  output_price: 'modelPlaza.promotion.comparisonFields.output',
  cache_write_price: 'modelPlaza.promotion.comparisonFields.cacheWrite',
  cache_write_1h_price: 'modelPlaza.promotion.comparisonFields.cacheWrite1h',
  cache_write_12h_price: 'modelPlaza.promotion.comparisonFields.cacheWrite12h',
  cache_read_price: 'modelPlaza.promotion.comparisonFields.cacheRead',
  context: 'modelPlaza.promotion.comparisonFields.context'
}

function comparisonFieldNames(fields: ModelPlazaComparisonField[]): string {
  return [...new Set(fields)].map(field => t(comparisonFieldLabelKeys[field])).join(', ')
}

function comparisonHint(comparison: ModelPlazaComparison): string {
  const excludedItems = comparisonFieldNames(comparison.excludedFields)
  if (comparison.status === 'discount') {
    return comparison.isPartial
      ? t('modelPlaza.promotion.partialComparisonHint', { items: excludedItems })
      : t('modelPlaza.promotion.comparisonHint')
  }
  if (comparison.status === 'above_official') {
    const aboveItems = comparisonFieldNames(comparison.aboveFields)
    const partialNote = excludedItems
      ? t('modelPlaza.promotion.partialComparisonHint', { items: excludedItems })
      : ''
    return [t('modelPlaza.promotion.aboveOfficialHint', { items: aboveItems }), partialNote]
      .filter(Boolean)
      .join(' ')
  }
  if (comparison.status === 'insufficient') {
    return t('modelPlaza.promotion.insufficientHint', {
      items: excludedItems || t('modelPlaza.promotion.comparisonFields.unknown')
    })
  }
  const partialNote = excludedItems
    ? t('modelPlaza.promotion.partialComparisonHint', { items: excludedItems })
    : ''
  return [t('modelPlaza.promotion.noDiscountHint'), partialNote].filter(Boolean).join(' ')
}

function comparisonStatusLabel(comparison: ModelPlazaComparison): string {
  if (comparison.status === 'above_official') return t('modelPlaza.promotion.status.aboveOfficial')
  if (comparison.status === 'insufficient') return t('modelPlaza.promotion.status.insufficient')
  return t('modelPlaza.promotion.status.noDiscount')
}

/** 时段行的生效倍率 = 生效倍率 × 时段倍率(去掉浮点噪声)。 */
function periodRate(period: PlazaTimePricingPeriod): number {
  return Math.round(effectiveRate.value * period.multiplier * 1000) / 1000
}

/** 实付价 = 渠道单价 × 生效倍率(时段行再乘时段倍率),按 $/1M token 展示。 */
function paidPerMillion(value: number | null | undefined, period: PlazaTimePricingPeriod | null = null): string {
  if (value == null) return '-'
  const rate = period ? periodRate(period) : effectiveRate.value
  return formatScaled(value * rate, PER_MILLION, MIN_DECIMALS)
}

/** 图片和视频分别使用对应的独立倍率开关。 */
function usesIndependentMediaRate(m: PlazaModel): boolean {
  return (billingMode(m) === BILLING_MODE_IMAGE && props.imageRateIndependent === true) ||
    (billingMode(m) === BILLING_MODE_VIDEO && props.videoRateIndependent === true)
}

/** 非 token 行的生效倍率，图片和视频可分别覆盖通用倍率。 */
function requestRate(m: PlazaModel): number {
  if (billingMode(m) === BILLING_MODE_VIDEO && props.videoRateIndependent === true) {
    return Math.max(0, props.videoRateMultiplier ?? 1)
  }
  return billingMode(m) === BILLING_MODE_IMAGE && props.imageRateIndependent === true
    ? (props.imageRateMultiplier ?? 1)
    : effectiveRate.value
}

/** 非 token 单价乘该行生效倍率，不换算为每百万 token。 */
function paidRequestPrice(m: PlazaModel, value: number | null | undefined): string {
  if (value == null) return '-'
  return formatScaled(value * requestRate(m), 1, MIN_DECIMALS)
}

/** 官方参考价不乘倍率。 */
function official(value: number | null | undefined): string {
  if (value == null) return '-'
  return formatScaled(value, PER_MILLION, MIN_DECIMALS)
}

/** 非 token 计费的单位后缀:按图片 → “/ 张”,按次 → “/ 次”。 */
function perUnitSuffix(m: PlazaModel): string {
  return billingMode(m) === BILLING_MODE_IMAGE
    ? t('modelPlaza.table.perUnitImage')
    : t('modelPlaza.table.perUnitRequest')
}

function hasCachePricing(m: PlazaModel): boolean {
  return m.pricing?.cache_write_price != null || m.pricing?.cache_write_1h_price != null || m.pricing?.cache_write_12h_price != null || m.pricing?.cache_read_price != null
}

function hasOfficialCache(o: NonNullable<PlazaModel['official_pricing']>): boolean {
  return o.cache_write_price != null || o.cache_read_price != null || o.cache_write_1h_price != null || o.cache_write_12h_price != null
}

/** 分时倍率时段(后端只给出倍率 ≠ 1 的时段,已升序)。 */
function timePeriods(m: PlazaModel): PlazaTimePricingPeriod[] {
  return m.time_pricing?.periods ?? []
}

/**
 * 时段行 tooltip:仅工作日生效的配置换用带周末回落说明的文案;
 * 分组启用高峰倍率时追加披露——本行价格不含高峰因子,与高峰窗口重叠的部分实付再乘高峰倍率。
 */
function timePricingRowHint(m: PlazaModel): string {
  const key = m.time_pricing?.weekdays_only
    ? 'modelPlaza.table.timePricingRowHintWeekdays'
    : 'modelPlaza.table.timePricingRowHint'
  let hint = t(key, { timezone: m.time_pricing?.timezone })
  if (props.peakWindow) {
    hint += t('modelPlaza.table.timePricingRowHintPeak', {
      window: props.peakWindow,
      multiplier: props.peakRateMultiplier ?? 1
    })
  }
  return hint
}

/** “00:30–08:30”;整分钟的 HH:mm:ss 省略秒。 */
function formatTimeWindow(p: PlazaTimePricingPeriod): string {
  const clock = (v: string) => v.replace(/^(\d{2}:\d{2}):00$/, '$1')
  return `${clock(p.start_time)}–${clock(p.end_time)}`
}

/** 上下文档位按下限升序展示(后端已升序,此处兜底)。 */
function sortByContext(intervals: UserPricingInterval[]): UserPricingInterval[] {
  return [...intervals].sort((a, b) => a.min_tokens - b.min_tokens)
}

/** token 模式的阶梯定价(内联进输入/输出/缓存列)。 */
function tokenIntervals(m: PlazaModel): UserPricingInterval[] {
  return sortByContext(m.pricing?.intervals ?? []).map(iv => resolveIntervalPrices(iv, m.pricing!))
}

/** 官方阶梯(后端按目录规则合成,不受分组开关影响)。 */
function officialIntervals(m: PlazaModel): UserPricingInterval[] {
  return sortByContext(m.official_pricing?.intervals ?? [])
}

/** 任一档带缓存价才按档渲染缓存列;否则沿用平价的写入/读取两行。 */
function hasTierCachePricing(intervals: UserPricingInterval[]): boolean {
  return intervals.some((iv) =>
    iv.cache_write_price != null || iv.cache_write_1h_price != null || iv.cache_write_12h_price != null || iv.cache_read_price != null ||
    iv.cache_write_multiplier != null || iv.cache_read_multiplier != null
  )
}

/** 档位说明:整单按档计价,或(平台旧规则)仅超出部分按档计价。 */
function tierHint(m: PlazaModel): string {
  return m.long_context_basis === 'marginal'
    ? t('modelPlaza.table.tierHintMarginal')
    : t('modelPlaza.table.tierHint')
}


/** 按次/按图模式的阶梯定价(仅保留配了按次价的档位)。 */
function requestIntervals(m: PlazaModel): UserPricingInterval[] {
  return (m.pricing?.intervals ?? []).filter((iv) => iv.per_request_price != null)
}

/**
 * 档位标签:优先后端/管理员给出的 tier_label,否则按区间生成统一形态——
 * 有上限为「≤上限」,末档为「>下限」;档位升序排列,相邻的 ≤100K / ≤200K 即表示 (100K,200K]。
 */
function tierLabel(iv: UserPricingInterval): string {
  if (iv.tier_label) return iv.tier_label
  const { min_tokens: min, max_tokens: max } = iv
  return max == null ? `>${formatTokenCount(min)}` : `≤${formatTokenCount(max)}`
}

function formatTokenCount(n: number): string {
  if (n >= 1_000_000) return `${trimZero(n / 1_000_000)}M`
  if (n >= 1_000) return `${trimZero(n / 1_000)}K`
  return String(n)
}

function trimZero(n: number): string {
  return String(Math.round(n * 100) / 100)
}

// Browser minimum-font settings can enlarge rendered text without scaling em lengths.
// Keep each model's tiers aligned using their rendered content, without changing prices.
const pricingRegion = ref<HTMLElement | null>(null)
let tierResizeObserver: ResizeObserver | null = null
let tierAnimationFrame: number | null = null
let tierAlignmentDisposed = false

function alignTierRows(): void {
  tierAnimationFrame = null
  const region = pricingRegion.value
  if (!region || tierAlignmentDisposed) return

  const measurements: { row: HTMLElement; height: number }[] = []
  for (const row of region.querySelectorAll<HTMLElement>('tbody tr')) {
    const tiers = row.querySelectorAll<HTMLElement>('.pz-tier-row')
    if (!tiers.length) continue

    let height = 0
    for (const tier of tiers) {
      const style = getComputedStyle(tier)
      const children = Array.from(tier.children)
      const contentHeight = children.reduce((total, child) => total + child.getBoundingClientRect().height, 0)
      const spacing = Math.max(0, children.length - 1) * (parseFloat(style.rowGap) || 0)
      const edges = [style.paddingTop, style.paddingBottom, style.borderTopWidth, style.borderBottomWidth]
        .reduce((total, value) => total + (parseFloat(value) || 0), 0)
      height = Math.max(height, Math.ceil(contentHeight + spacing + edges))
    }
    measurements.push({ row, height })
  }

  // Finish all layout reads before updating the shared tier size for each model.
  for (const { row, height } of measurements) {
    const value = `${height}px`
    if (row.style.getPropertyValue('--pz-tier-measured-size') !== value) {
      row.style.setProperty('--pz-tier-measured-size', value)
    }
  }
}

function scheduleTierAlignment(): void {
  if (tierAlignmentDisposed || tierAnimationFrame != null) return
  tierAnimationFrame = window.requestAnimationFrame(alignTierRows)
}

function observeTierContent(): void {
  tierResizeObserver?.disconnect()
  const region = pricingRegion.value
  if (!region || tierAlignmentDisposed) return

  const content = region.querySelectorAll<HTMLElement>('.pz-tier-row > *')
  if (!content.length) return
  tierResizeObserver?.observe(region)
  for (const element of content) tierResizeObserver?.observe(element)
  scheduleTierAlignment()
}

onMounted(() => {
  if (typeof ResizeObserver !== 'undefined') tierResizeObserver = new ResizeObserver(scheduleTierAlignment)
  observeTierContent()
  window.addEventListener('resize', scheduleTierAlignment, { passive: true })
  void document.fonts?.ready.then(scheduleTierAlignment)
})

onUpdated(observeTierContent)

onBeforeUnmount(() => {
  tierAlignmentDisposed = true
  tierResizeObserver?.disconnect()
  if (tierAnimationFrame != null) window.cancelAnimationFrame(tierAnimationFrame)
  window.removeEventListener('resize', scheduleTierAlignment)
})
</script>

<style scoped>
.plaza-pricing-block {
  min-width: 0;
}

.plaza-pricing-table {
  min-width: 0;
  max-width: 100%;
  overflow-x: auto;
  overscroll-behavior-x: contain;
  scrollbar-gutter: auto;
  color: var(--color-text-primary);
  background: var(--color-surface);
}

.plaza-pricing-table:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: -2px;
}

.plaza-pricing-table table {
  min-width: 1240px;
  line-height: 1.6;
}

.pz-col-model {
  width: 20%;
}

.pz-col-input {
  width: 12%;
}

.pz-col-output,
.pz-col-rate {
  width: 8%;
}

.pz-col-cache {
  width: 16%;
}

.plaza-pricing-table thead {
  background: var(--color-surface-soft);
}

.plaza-pricing-table th {
  color: var(--color-text-secondary);
  padding-top: 12px;
  padding-bottom: 12px;
  font-size: 12px;
  letter-spacing: 0;
  text-transform: none;
  white-space: nowrap;
}

.plaza-pricing-table :is(th, td, tr, .border-b) {
  border-color: var(--color-border-subtle);
}

.plaza-pricing-table td {
  padding-top: 16px;
  padding-bottom: 16px;
  background: var(--color-surface);
  font-size: 13px;
  transition: background-color 150ms var(--ease-standard);
}

.plaza-pricing-table tbody tr {
  --pz-tier-row-size: calc(3.5em + 20px);
}

.plaza-pricing-table .pz-extended-cache-row {
  --pz-tier-row-size: calc(7em + 20px);
}

.plaza-pricing-table tbody tr:hover td {
  background: var(--color-surface-soft);
}

.plaza-pricing-table :is(.text-gray-400, .text-gray-500, .text-gray-600, .text-gray-700, .text-gray-800) {
  color: var(--color-text-secondary);
}

.plaza-pricing-table :is(.text-gray-900, .text-gray-50, .text-white) {
  color: var(--color-text-primary);
}

.plaza-pricing-table :is(.text-xs, .leading-5) {
  font-size: 12px;
  line-height: 1.75;
}

.plaza-pricing-table .pz-model-cell {
  padding-left: 20px;
  padding-right: 20px;
}

.pz-model-cell > div {
  min-width: 0;
  align-items: flex-start;
  gap: 6px;
}

.pz-model-name {
  flex: 1 1 auto;
  min-width: 0;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.65;
  overflow-wrap: anywhere;
}

.plaza-pricing-table .pz-model-cell .bg-gray-100 {
  background: var(--color-surface-soft);
}

.plaza-pricing-table .pz-model-cell :is(span[class*='text-[10px]']) {
  font-size: 12px;
}

.plaza-pricing-table td.pz-cell {
  color: var(--color-text-primary);
}

.plaza-pricing-table .pz-bg,
.plaza-pricing-table .pz-offer-row td.pz-cell {
  background: var(--color-primary-soft);
}

.plaza-pricing-table .pz-offer-row:hover td.pz-cell {
  background: var(--color-accent-soft);
}

.plaza-pricing-table .pz-offer-row td.pz-cell.font-semibold {
  color: var(--color-primary-hover);
  font-size: 14px;
}

.plaza-pricing-table .pz-offer-row td.pz-cell :is(.text-xs, .leading-5) {
  font-size: 13px;
}

.plaza-pricing-table tbody td:last-child {
  white-space: nowrap;
}

.plaza-pricing-table .pz-tier-row {
  /* Share a font-relative track across price columns, including enlarged browser fonts. */
  min-height: max(var(--pz-tier-row-size), var(--pz-tier-measured-size, 0px));
  box-sizing: border-box;
  padding-top: 8px;
  padding-bottom: 8px;
  font-size: 13px;
}

.plaza-pricing-table .pz-tier-row + .pz-tier-row {
  border-top: 1px solid var(--color-border-subtle);
}

.pz-tier-price {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  gap: 2px;
}

.pz-tier-label {
  max-width: 100%;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.pz-price-value {
  min-width: 0;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.pz-cache-stack {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 3px;
  min-width: 0;
}

.pz-cache-item {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  min-width: 0;
  line-height: 1.5;
}

.pz-cache-item .pz-price-value {
  text-align: right;
}

.pz-cache-label {
  flex: 0 0 auto;
  color: var(--color-text-secondary);
  font-size: 12px;
  white-space: nowrap;
}

.pz-cache-duration {
  justify-content: flex-start;
  gap: 6px;
  font-weight: 400;
}

.plaza-pricing-table .pz-official-cell {
  color: var(--color-text-secondary);
}

.plaza-pricing-table .pz-rate-cell {
  padding-right: 20px;
}

.pz-rate-cell .line-through {
  display: block;
  margin-right: 0;
  color: var(--color-text-muted);
}

.pz-title {
  border-color: var(--color-primary-border);
  color: var(--color-primary);
  font-size: 13px;
}

.pz-official-heading > div {
  color: var(--color-text-secondary);
  font-weight: 600;
}

.pz-unit {
  color: var(--color-text-secondary);
  font-size: 12px;
}

@media (max-width: 639px) {
  .plaza-pricing-table table {
    width: 1240px;
  }

  .plaza-pricing-table .pz-col-model {
    width: 176px;
  }

  .plaza-pricing-table .pz-col-input {
    width: 160px;
  }

  .plaza-pricing-table .pz-col-output {
    width: 112px;
  }

  .plaza-pricing-table .pz-col-cache {
    width: 208px;
  }

  .plaza-pricing-table .pz-col-rate {
    width: 104px;
  }

  .plaza-pricing-table .pz-model-cell {
    position: sticky;
    z-index: 1;
    left: 0;
    width: 176px;
    min-width: 176px;
    max-width: 176px;
    padding-left: 16px;
    padding-right: 12px;
    box-shadow: 1px 0 0 var(--color-border-subtle);
  }

  .plaza-pricing-table th.pz-model-cell {
    z-index: 2;
    background: var(--color-surface-soft);
  }

  .plaza-pricing-table td.pz-model-cell {
    background: var(--color-surface);
  }

  .plaza-pricing-table tbody tr:hover td.pz-model-cell {
    background: var(--color-surface-soft);
  }
}

@media (prefers-reduced-motion: reduce) {
  .plaza-pricing-table td { transition: none; }
}

@media (forced-colors: active) {
  .plaza-pricing-table { background: Canvas; color: CanvasText; }
  .plaza-pricing-table :is(th, td, tr, .border-b) { border-color: CanvasText; }
  .plaza-pricing-table .pz-model-cell { box-shadow: none; border-right: 1px solid CanvasText; }
}
</style>

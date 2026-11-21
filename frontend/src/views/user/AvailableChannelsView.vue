<template>
  <AppLayout>
    <section class="available-channels-page console-data-page console-user-operations console-available-channels" aria-labelledby="available-channels-title">
      <header class="console-data-heading">
        <div>
          <h1 id="available-channels-title" class="console-data-title">{{ t('nav.availableChannels') }}</h1>
          <p class="console-data-description">{{ t('availableChannels.description') }}</p>
        </div>
      </header>

      <div class="available-channels-toolbar" role="search" :aria-label="t('nav.availableChannels')">
        <label class="available-channels-search" for="available-channels-search">
          <span class="sr-only">{{ t('availableChannels.searchPlaceholder') }}</span>
          <Icon name="search" size="md" aria-hidden="true" />
          <input
            id="available-channels-search"
            v-model="searchQuery"
            type="text"
            :aria-label="t('availableChannels.searchPlaceholder')"
            :placeholder="t('availableChannels.searchPlaceholder')"
            class="input"
          />
        </label>
        <button
          type="button"
          @click="loadChannels"
          :disabled="loading"
          :aria-busy="loading"
          class="btn btn-secondary available-channels-refresh"
          :title="t('common.refresh', 'Refresh')"
          :aria-label="t('common.refresh', 'Refresh')"
        >
          <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" aria-hidden="true" />
          <span>{{ t('common.refresh', 'Refresh') }}</span>
        </button>
      </div>

      <AvailableChannelsTable
        :columns="columnLabels"
        :rows="filteredChannels"
        :loading="loading"
        :user-group-rates="userGroupRates"
        pricing-key-prefix="availableChannels.pricing"
        :no-pricing-label="t('availableChannels.noPricing')"
        :no-models-label="t('availableChannels.noModels')"
        :empty-label="t('availableChannels.empty')"
      />
    </section>
  </AppLayout>
</template>

<script setup lang="ts">
import '@/styles/console-user-operations.css'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import AvailableChannelsTable from '@/components/channels/AvailableChannelsTable.vue'
import userChannelsAPI, { type UserAvailableChannel } from '@/api/channels'
import userGroupsAPI from '@/api/groups'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()

const channels = ref<UserAvailableChannel[]>([])
const userGroupRates = ref<Record<number, number>>({})
const loading = ref(false)
const searchQuery = ref('')

const columnLabels = computed(() => ({
  name: t('availableChannels.columns.name'),
  description: t('availableChannels.columns.description'),
  platform: t('availableChannels.columns.platform'),
  groups: t('availableChannels.columns.groups'),
  supportedModels: t('availableChannels.columns.supportedModels'),
}))

/**
 * 搜索过滤：
 * - 命中渠道名/描述 → 整个渠道（所有 platforms）都保留
 * - 否则按 platform/group/model 维度在 sections 里过滤，保留有匹配的 section
 * - 所有 sections 都不匹配时，渠道本身被过滤掉
 */
const filteredChannels = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return channels.value
  return channels.value
    .map((ch) => {
      const nameHit = ch.name.toLowerCase().includes(q)
      const descHit = (ch.description || '').toLowerCase().includes(q)
      if (nameHit || descHit) return ch
      const matchingSections = ch.platforms.filter(
        (p) =>
          p.platform.toLowerCase().includes(q) ||
          p.groups.some((g) => g.name.toLowerCase().includes(q)) ||
          p.supported_models.some((m) => m.name.toLowerCase().includes(q)),
      )
      if (matchingSections.length === 0) return null
      return { ...ch, platforms: matchingSections }
    })
    .filter((ch): ch is UserAvailableChannel => ch !== null)
})

async function loadChannels() {
  loading.value = true
  try {
    // 渠道列表和用户专属倍率并发拉取。专属倍率失败不阻塞渠道展示——
    // 失败时只是无法渲染专属倍率角标，降级为仅显示默认倍率。
    const [list, rates] = await Promise.all([
      userChannelsAPI.getAvailable(),
      userGroupsAPI.getUserGroupRates().catch((err: unknown) => {
        console.error('Failed to load user group rates:', err)
        return {} as Record<number, number>
      }),
    ])
    channels.value = list
    userGroupRates.value = rates
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('common.error')))
  } finally {
    loading.value = false
  }
}

onMounted(loadChannels)
</script>

<style scoped>
.available-channels-page {
  display: grid;
  width: 100%;
  min-width: 0;
  align-content: start;
  gap: 20px;
  padding-bottom: 24px;
}

.available-channels-toolbar {
  position: relative;
  z-index: 1;
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  box-shadow: var(--shadow-xs);
}

.available-channels-toolbar::before {
  position: absolute;
  z-index: -1;
  inset: 0;
  border-radius: inherit;
  background: var(--glass-fallback-strong);
  content: '';
  pointer-events: none;
}

.available-channels-search {
  position: relative;
  display: block;
  width: min(100%, 440px);
  min-width: 0;
  flex: 1 1 440px;
}

.available-channels-search > :deep(svg) {
  position: absolute;
  z-index: 1;
  top: 50%;
  left: 12px;
  color: var(--color-text-muted);
  transform: translateY(-50%);
  pointer-events: none;
}

.available-channels-search .input { width: 100%; min-width: 0; padding-left: 38px; }
.available-channels-refresh { min-height: 36px; flex: none; gap: 7px; margin-left: auto; }

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .available-channels-toolbar::before {
    background: var(--glass-bg-strong);
    -webkit-backdrop-filter: blur(var(--glass-blur));
    backdrop-filter: blur(var(--glass-blur));
  }
}

@media (max-width: 639px), (pointer: coarse) {
  .available-channels-search .input, .available-channels-refresh { min-height: 40px; }
}

@media (max-width: 639px) {
  .available-channels-page { gap: 16px; }
  .available-channels-toolbar { gap: 8px; padding: 10px; }
  .available-channels-refresh { padding-inline: 10px; }
}

@media (prefers-reduced-motion: reduce) {
  .available-channels-refresh :deep(.animate-spin) { animation: none; }
}

@media (prefers-reduced-transparency: reduce) {
  .available-channels-toolbar::before {
    background: var(--color-surface);
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
  }
}

@media (forced-colors: active) {
  .available-channels-toolbar { border-color: CanvasText; box-shadow: none; }
  .available-channels-toolbar::before { background: Canvas; -webkit-backdrop-filter: none; backdrop-filter: none; }
}
</style>

<template>
  <div class="channel-directory">
    <div
      v-for="surface in surfaces"
      :key="surface"
      :data-testid="`${surface}-channels`"
      class="channel-directory-surface"
      :class="`channel-directory-surface--${surface}`"
      :aria-busy="loading"
    >
      <div
        v-if="loading"
        :data-testid="surface === 'mobile' ? 'mobile-loading' : undefined"
        class="channel-directory-state"
        role="status"
        :aria-label="t('common.loading')"
      >
        <Icon name="refresh" size="lg" class="channel-directory-spinner animate-spin" aria-hidden="true" />
      </div>
      <div
        v-else-if="rows.length === 0"
        :data-testid="surface === 'mobile' ? 'mobile-empty' : undefined"
        class="channel-directory-state"
      >
        <span class="channel-directory-state-icon" aria-hidden="true">
          <Icon name="inbox" size="xl" />
        </span>
        <p>{{ emptyLabel }}</p>
      </div>
      <template v-else>
        <section
          v-for="(channel, channelIndex) in rows"
          :key="`${channel.name}-${channelIndex}`"
          class="channel-directory-card"
          :aria-label="channel.name"
        >
          <header class="channel-directory-header">
            <span class="channel-directory-mark" aria-hidden="true">
              <Icon name="server" size="md" />
            </span>
            <div class="channel-directory-heading">
              <h2>{{ channel.name }}</h2>
              <p>{{ channel.description || '-' }}</p>
            </div>
          </header>

          <div
            v-for="section in channel.platforms"
            :key="section.platform"
            class="channel-platform-section"
          >
            <div class="channel-platform-heading">
              <span class="channel-platform-label">{{ columns.platform }}</span>
              <span :class="['channel-platform-badge', platformBadgeClass(section.platform)]">
                <PlatformIcon :platform="section.platform as GroupPlatform" size="xs" />
                {{ section.platform }}
              </span>
            </div>

            <dl class="channel-platform-content">
              <div class="channel-directory-area channel-directory-groups">
                <dt>{{ columns.groups }}</dt>
                <dd>
                  <div
                    v-for="groupSection in groupSections(section)"
                    :key="groupSection.visibility"
                    class="channel-group-category"
                  >
                    <span
                      class="channel-group-category-label"
                      :class="{ 'channel-group-category-label--exclusive': groupSection.visibility === 'exclusive' }"
                      :title="t(`availableChannels.${groupSection.visibility}Tooltip`)"
                    >
                      <Icon :name="groupSection.visibility === 'exclusive' ? 'shield' : 'globe'" size="xs" aria-hidden="true" />
                      {{ t(`availableChannels.${groupSection.visibility}`) }}
                    </span>
                    <div class="channel-group-list">
                      <div v-for="g in groupSection.groups" :key="g.id" class="channel-group-item">
                        <GroupBadge
                          class="channel-group-badge"
                          :name="g.name"
                          :user-whitelist-allowed="g.user_whitelist_allowed"
                          :platform="g.platform as GroupPlatform"
                          :subscription-type="(g.subscription_type || 'standard') as SubscriptionType"
                          :rate-multiplier="g.rate_multiplier"
                          :user-rate-multiplier="userGroupRates[g.id] ?? null"
                          :truncate="false"
                          full-name-title
                          always-show-rate
                        />
                        <span v-if="hasPeakRate(g)" class="channel-peak-rate" :title="peakRateTitle(g)">
                          <Icon name="clock" size="xs" aria-hidden="true" />
                          {{ peakRateLabel(g) }}
                        </span>
                      </div>
                    </div>
                  </div>
                  <span v-if="section.groups.length === 0" class="channel-directory-placeholder">-</span>
                </dd>
              </div>

              <div class="channel-directory-area channel-directory-models">
                <dt>{{ columns.supportedModels }}</dt>
                <dd class="channel-model-list">
                  <SupportedModelChip
                    v-for="model in section.supported_models"
                    :key="model.name"
                    class="channel-model-chip"
                    :model="model"
                    :pricing-key-prefix="pricingKeyPrefix"
                    :no-pricing-label="noPricingLabel"
                    :show-platform="false"
                    :platform-hint="section.platform"
                  />
                  <span v-if="section.supported_models.length === 0" class="channel-directory-placeholder">
                    {{ noModelsLabel }}
                  </span>
                </dd>
              </div>
            </dl>
          </div>
        </section>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import SupportedModelChip from './SupportedModelChip.vue'
import type { UserAvailableChannel, UserAvailableGroup, UserChannelPlatformSection } from '@/api/channels'
import type { GroupPlatform, SubscriptionType } from '@/types'
import { platformBadgeClass } from '@/utils/platformColors'
import { useAppStore } from '@/stores/app'
import { hasPeakRate as groupHasPeakRate, formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'

defineProps<{
  columns: {
    name: string
    description: string
    platform: string
    groups: string
    supportedModels: string
  }
  rows: UserAvailableChannel[]
  loading: boolean
  pricingKeyPrefix: string
  noPricingLabel: string
  noModelsLabel: string
  emptyLabel: string
  /** Personal rates by group ID; absent entries keep the default group rate. */
  userGroupRates: Record<number, number>
}>()

const { t } = useI18n()
const surfaces = ['desktop', 'mobile'] as const

function exclusiveGroups(section: UserChannelPlatformSection): UserAvailableGroup[] {
  return section.groups.filter((g) => g.is_exclusive)
}

function publicGroups(section: UserChannelPlatformSection): UserAvailableGroup[] {
  return section.groups.filter((g) => !g.is_exclusive)
}

function groupSections(section: UserChannelPlatformSection) {
  return [
    { visibility: 'exclusive', groups: exclusiveGroups(section) },
    { visibility: 'public', groups: publicGroups(section) },
  ].filter((entry) => entry.groups.length > 0)
}

const appStore = useAppStore()

function hasPeakRate(group: UserAvailableGroup): boolean {
  return groupHasPeakRate(group)
}

function peakRateLabel(group: UserAvailableGroup): string {
  return formatPeakRateWindow(group, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
}

function peakRateTitle(group: UserAvailableGroup): string {
  return t('common.peakRateTooltip', { window: peakRateLabel(group) }) + t('common.peakRateImageNote')
}
</script>

<style scoped>
.channel-directory,
.channel-directory-surface {
  width: 100%;
  min-width: 0;
}

.channel-directory-surface {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.channel-directory-surface--desktop {
  display: none;
}

.channel-directory-card {
  min-width: 0;
  border: 1px solid var(--color-border);
  border-radius: 20px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}

.channel-directory-header {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 24px;
}

.channel-directory-mark {
  display: flex;
  flex: 0 0 40px;
  align-items: center;
  justify-content: center;
  height: 40px;
  border-radius: 12px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.channel-directory-heading {
  min-width: 0;
  overflow-wrap: anywhere;
}

.channel-directory-heading h2 {
  color: var(--color-text-primary);
  font-size: 16px;
  font-weight: 650;
  line-height: 24px;
}

.channel-directory-heading p {
  margin-top: 4px;
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 21px;
}

.channel-platform-section {
  min-width: 0;
  padding: 20px 24px 24px;
  border-top: 1px solid var(--color-border-subtle);
}

.channel-platform-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 18px;
}

.channel-platform-label {
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 18px;
}

.channel-platform-badge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 9px;
  border: 1px solid;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 600;
  line-height: 18px;
  text-transform: uppercase;
}

.channel-platform-content {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 22px;
}

.channel-directory-area,
.channel-directory-area dd {
  min-width: 0;
}

.channel-directory-area dt {
  margin-bottom: 12px;
  color: var(--color-text-secondary);
  font-size: 12px;
  font-weight: 600;
  line-height: 18px;
}

.channel-directory-groups dd {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.channel-group-category-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-bottom: 8px;
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 18px;
}

.channel-group-category-label--exclusive {
  color: var(--color-primary);
}

.channel-group-list,
.channel-group-item,
.channel-model-list {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 8px;
}

.channel-group-item {
  max-width: 100%;
  align-items: center;
  gap: 6px;
}

.channel-group-badge {
  max-width: 100%;
  min-width: 0;
  flex-wrap: nowrap;
  padding: 5px 8px;
  line-height: 20px;
}

.channel-group-badge :deep(> span) {
  font-size: 12px;
}

.channel-group-badge :deep(> .min-w-0) {
  flex: 1 1 auto;
}

.channel-group-badge :deep(> svg),
.channel-group-badge :deep(> .rounded),
.channel-group-badge :deep(> .shrink-0) {
  flex: none;
  white-space: nowrap;
}

.channel-peak-rate {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  gap: 5px;
  padding: 4px 7px;
  border-radius: 7px;
  background: var(--color-warning-soft, var(--color-surface-soft));
  color: var(--color-warning);
  font-size: 12px;
  font-weight: 500;
  line-height: 20px;
  overflow-wrap: anywhere;
}

.channel-peak-rate :deep(svg) {
  flex-shrink: 0;
}

.channel-model-chip {
  max-width: 100%;
  min-width: 0;
}

.channel-model-chip :deep(> span) {
  max-width: 100%;
  padding: 5px 8px;
  line-height: 20px;
  overflow-wrap: anywhere;
}

.channel-model-chip :deep(> span:focus-visible) {
  outline: 2px solid var(--color-primary);
  outline-offset: 3px;
}

.channel-directory-placeholder {
  color: var(--color-text-muted);
  font-size: 13px;
  line-height: 24px;
}

.channel-directory-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 48px 20px;
  border: 1px solid var(--color-border);
  border-radius: 20px;
  background: var(--color-surface);
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 22px;
  text-align: center;
}

.channel-directory-spinner {
  color: var(--color-primary);
}

.channel-directory-state-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: 14px;
  background: var(--color-surface-soft);
  color: var(--color-text-muted);
}

@media (min-width: 1024px) {
  .channel-directory-surface--desktop {
    display: flex;
  }

  .channel-directory-surface--mobile {
    display: none;
  }

  .channel-platform-content {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.3fr);
    gap: 32px;
  }
}

@media (max-width: 639px) {
  .channel-directory-header {
    gap: 12px;
    padding: 20px 16px;
  }

  .channel-platform-section {
    padding: 18px 16px 20px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .channel-directory-spinner {
    animation: none;
  }
}
</style>

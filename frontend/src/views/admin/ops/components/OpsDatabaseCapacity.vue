<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { OpsDatabaseCapacity } from '@/api/admin/ops'
import Icon from '@/components/icons/Icon.vue'
import OpsCapacityMeter from './OpsCapacityMeter.vue'
import './ops-monitoring.css'

defineProps<{ capacity?: OpsDatabaseCapacity | null }>()
const { t } = useI18n()
const databases = ['postgresql', 'redis'] as const
</script>

<template>
  <section class="ops-capacity" aria-labelledby="db-capacity-title">
    <div class="ops-monitor-heading">
      <span class="ops-monitor-icon" aria-hidden="true"><Icon name="database" size="md" /></span>
      <div class="min-w-0">
        <h3 id="db-capacity-title" class="ops-monitor-title">{{ t('admin.ops.monitoring.capacity.title') }}</h3>
        <p class="ops-monitor-description">{{ t('admin.ops.monitoring.capacity.description') }}</p>
      </div>
    </div>

    <div class="ops-capacity-grid">
      <article v-for="key in databases" :key="key" class="ops-capacity-item" :data-testid="`capacity-${key}`">
        <div class="ops-monitor-row">
          <h4 class="ops-capacity-name"><span class="ops-monitor-dot" :class="{ 'ops-monitor-dot--secondary': key === 'redis' }" aria-hidden="true" />{{ key === 'postgresql' ? 'PostgreSQL' : 'Redis' }}</h4>
          <span class="ops-monitor-state" :data-state="capacity?.[key].state ?? 'Unknown'">{{ t(`admin.ops.monitoring.states.${capacity?.[key].state ?? 'Unknown'}`) }}</span>
        </div>
        <div class="ops-capacity-reading">
          <span v-if="capacity?.[key].state === 'Available'" class="ops-capacity-number">{{ capacity[key].used ?? '—' }} <span class="ops-capacity-limit">/ {{ capacity[key].limit ?? '—' }}</span></span>
          <span v-else class="ops-capacity-number ops-capacity-number--unknown">{{ t('admin.ops.monitoring.states.Unknown') }}</span>
          <span class="ops-monitor-meta">{{ t('admin.ops.monitoring.capacity.usage') }}</span>
        </div>
        <OpsCapacityMeter
          :used="capacity?.[key].state === 'Available' ? capacity[key].used : null"
          :limit="capacity?.[key].limit"
          :label="`${key === 'postgresql' ? 'PostgreSQL' : 'Redis'} · ${t('admin.ops.monitoring.capacity.usage')}`"
          :secondary="key === 'redis'"
        />
        <dl class="ops-capacity-budget">
          <dt>{{ t('admin.ops.monitoring.capacity.poolBudget') }}</dt>
          <dd>{{ capacity?.[`${key}_pool_limit`] === 0 ? t('admin.ops.monitoring.capacity.unlimited') : capacity?.[`${key}_pool_limit`] ?? '—' }}</dd>
        </dl>
        <p class="ops-capacity-source"><span>{{ t('admin.ops.monitoring.capacity.source') }}</span><span>{{ capacity?.[key].source || t('admin.ops.monitoring.states.Unknown') }}</span></p>
      </article>
    </div>

    <div v-if="capacity?.redis.nodes?.length" class="ops-monitor-table-wrap">
      <table class="ops-monitor-table">
        <caption>{{ t('admin.ops.monitoring.capacity.redisNodes') }}</caption>
        <thead><tr>
          <th scope="col">{{ t('admin.ops.monitoring.capacity.instance') }}</th>
          <th scope="col">{{ t('admin.ops.monitoring.capacity.usage') }}</th>
          <th scope="col">{{ t('admin.ops.monitoring.billing.status') }}</th>
        </tr></thead>
        <tbody><tr v-for="node in capacity.redis.nodes" :key="node.node">
          <td class="ops-monitor-identifier">{{ node.node }}</td>
          <td class="ops-capacity-pool-cell">
            <span class="font-mono">{{ node.state === 'Available' ? `${node.used ?? '—'} / ${node.limit ?? '—'}` : '—' }}</span>
            <OpsCapacityMeter :used="node.state === 'Available' ? node.used : null" :limit="node.limit" :label="`${node.node} · ${t('admin.ops.monitoring.capacity.usage')}`" secondary />
          </td>
          <td><span class="ops-monitor-state" :data-state="node.state">{{ t(`admin.ops.monitoring.states.${node.state}`) }}</span></td>
        </tr></tbody>
      </table>
    </div>

    <div v-if="capacity?.database_pools?.length" class="ops-monitor-table-wrap">
      <table class="ops-monitor-table">
        <caption>
          {{ t('admin.ops.monitoring.capacity.pools') }}
          <span class="ops-monitor-caption-hint">{{ t('admin.ops.monitoring.capacity.poolMeterHint') }}</span>
        </caption>
        <thead><tr>
          <th scope="col">{{ t('admin.ops.monitoring.capacity.applicationInstance') }}</th>
          <th scope="col">{{ t('admin.ops.monitoring.capacity.poolRole') }}</th>
          <th scope="col">{{ t('admin.ops.monitoring.capacity.poolUsage') }}</th>
          <th scope="col">{{ t('admin.ops.monitoring.capacity.waits') }}</th>
        </tr></thead>
        <tbody><tr v-for="pool in capacity.database_pools" :key="`${pool.instance}/${pool.role}`">
          <td class="ops-monitor-identifier">{{ pool.instance }}</td>
          <td><span class="ops-monitor-tag">{{ t(`admin.ops.monitoring.capacity.roles.${pool.role}`) }}</span></td>
          <td class="ops-capacity-pool-cell">
            <span class="font-mono">{{ pool.active }} / {{ pool.idle }} / {{ pool.limit === 0 ? t('admin.ops.monitoring.capacity.unlimited') : pool.limit }}</span>
            <OpsCapacityMeter v-if="pool.limit > 0" :used="pool.active + pool.idle" :limit="pool.limit" :label="`${pool.instance} · ${t(`admin.ops.monitoring.capacity.roles.${pool.role}`)} · ${t('admin.ops.monitoring.capacity.poolMeterHint')}`" />
          </td>
          <td class="whitespace-nowrap font-mono">{{ pool.wait_count }} / {{ pool.wait_seconds.toLocaleString(undefined, { maximumFractionDigits: 3 }) }} s</td>
        </tr></tbody>
      </table>
    </div>
  </section>
</template>

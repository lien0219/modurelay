<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsMonitoringQuery, type OpsKubernetesEventsResult } from '@/api/admin/ops'
import Icon from '@/components/icons/Icon.vue'
import './ops-monitoring.css'
const props = defineProps<{ query: OpsMonitoringQuery; enabled: boolean }>()
const { t, locale } = useI18n()
const data = ref<OpsKubernetesEventsResult | null>(null)
const loading = ref(false)
const failed = ref(false)
const unsupported = computed(() => !!props.query.service && !props.query.deployment && !props.query.pod && !props.query.uid)
const resourceScope = computed(() => [props.query.cluster ?? '', props.query.namespace ?? '', props.query.deployment ?? '', props.query.service ?? '', props.query.pod ?? '', props.query.uid ?? ''].join('\0'))
let loadedScope = ''
let controller: AbortController | null = null
async function load() {
  controller?.abort()
  const active = new AbortController()
  controller = active
  failed.value = false
  if (!props.enabled || unsupported.value) { data.value = null; loadedScope = ''; loading.value = false; return }
  if (loadedScope !== resourceScope.value) data.value = null
  loading.value = true
  const { cluster, namespace, pod, uid, start, end, deployment } = props.query
  const object = deployment && !pod && !uid ? { object_kind: 'Deployment', object_name: deployment } : {}
  try {
    const response = await opsAPI.getKubernetesEvents({ cluster, namespace, pod, uid, start, end, ...object, limit: 100 }, { signal: active.signal })
    if (!active.signal.aborted) { data.value = response; loadedScope = resourceScope.value }
  } catch { if (!active.signal.aborted) { data.value = null; failed.value = true } }
  finally { if (!active.signal.aborted) loading.value = false }
}
watch(() => [props.query, props.enabled], load, { immediate: true, deep: true })
onBeforeUnmount(() => controller?.abort())
</script>
<template>
  <section class="ops-monitor-subsection" aria-labelledby="pod-events-title">
    <div class="ops-monitor-row">
      <div class="ops-monitor-heading">
        <span class="ops-monitor-icon" aria-hidden="true"><Icon name="clock" size="md" /></span>
        <h3 id="pod-events-title" class="ops-monitor-title">{{ t('admin.ops.monitoring.events.title') }}</h3>
      </div>
      <button class="btn btn-sm btn-secondary" :disabled="loading || !enabled || unsupported" @click="load"><Icon name="refresh" size="sm" aria-hidden="true" />{{ t('common.refresh') }}</button>
    </div>
    <p class="ops-monitor-description ops-monitor-section-description">{{ t('admin.ops.monitoring.events.description') }}</p>
    <p v-if="!enabled" class="ops-monitor-notice mt-3">{{ t('admin.ops.monitoring.events.disabled') }}</p>
    <p v-else-if="unsupported" class="ops-monitor-notice mt-3">{{ t('admin.ops.monitoring.events.drillDown') }}</p>
    <template v-else>
      <p class="ops-monitor-status" role="status"><span class="ops-monitor-state" :data-state="loading ? 'Unknown' : data?.state ?? 'Unknown'">{{ loading ? t('common.loading') : t(`admin.ops.monitoring.states.${data?.state ?? 'Unknown'}`) }}</span><time v-if="data?.last_collected_at" :datetime="data.last_collected_at" class="ops-monitor-meta">{{ new Date(data.last_collected_at).toLocaleString(locale) }}</time></p>
      <p v-if="failed" role="alert" class="mt-2 text-sm text-[var(--color-danger)]">{{ t('admin.ops.monitoring.queryFailed') }}</p>
      <p v-if="data?.state === 'Unknown'" class="mt-2 text-sm text-[var(--color-warning)]">{{ t('admin.ops.monitoring.events.stale') }}</p>
      <p v-if="data?.state === 'Available'&& !data.events.length" class="mt-3 text-sm text-[var(--color-text-secondary)]">{{ t('admin.ops.monitoring.events.empty') }}</p>
      <div v-if="data?.events.length" class="ops-monitor-table-wrap"><table class="ops-monitor-table"><thead><tr><th scope="col">{{ t('admin.ops.monitoring.events.object') }}</th><th scope="col">{{ t('admin.ops.monitoring.events.reason') }}</th><th scope="col">{{ t('admin.ops.monitoring.events.message') }}</th><th scope="col">{{ t('admin.ops.monitoring.events.count') }}</th><th scope="col">{{ t('admin.ops.monitoring.events.lastSeen') }}</th></tr></thead>
        <tbody><tr v-for="event in data.events" :key="`${event.cluster}/${event.event_uid}`" class="border-t border-[var(--color-border)]"><td class="min-w-48 max-w-sm break-all p-2 font-mono text-xs">{{ event.cluster }} / {{ event.namespace }} / {{ event.object_kind || 'Pod' }} / {{ event.object_name || event.pod }}<div class="mt-1">{{ event.object_uid || event.pod_uid }}</div></td><td class="whitespace-nowrap p-2">{{ event.reason }}<div class="mt-1 text-xs">{{ event.type }}</div></td><td class="min-w-64 max-w-lg break-words p-2">{{ event.message }}<div class="mt-1 text-xs text-[var(--color-text-secondary)]">{{ event.source }}</div></td><td class="p-2 font-mono">{{ event.count }}</td><td class="whitespace-nowrap p-2">{{ new Date(event.last_seen_at).toLocaleString(locale) }}</td></tr></tbody>
      </table></div>
    </template>
  </section>
</template>

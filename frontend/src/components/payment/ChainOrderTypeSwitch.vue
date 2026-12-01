<template>
  <nav class="chain-order-type-switch" :aria-label="t('cryptoRecharge.orderType')">
    <RouterLink :to="path" custom v-slot="{ href, navigate }">
      <a :href="href" :aria-current="active ? undefined : 'page'" @click="navigate">{{ t('cryptoRecharge.regularOrders') }}</a>
    </RouterLink>
    <RouterLink :to="`${path}?type=chain`" custom v-slot="{ href, navigate }">
      <a :href="href" :aria-current="active ? 'page' : undefined" @click="navigate">{{ t('cryptoRecharge.nav') }}</a>
    </RouterLink>
  </nav>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ path: string; active: boolean }>()
const { t } = useI18n()
</script>

<style scoped>
.chain-order-type-switch { display: flex; width: fit-content; max-width: 100%; flex-wrap: wrap; gap: 4px; padding: 4px; border: 1px solid var(--color-border); border-radius: 12px; background: var(--color-surface-soft); }
.chain-order-type-switch a { display: inline-flex; align-items: center; min-height: 36px; padding: 6px 14px; border: 1px solid transparent; border-radius: 8px; color: var(--color-text-secondary); font-size: 14px; font-weight: 500; }
.chain-order-type-switch a:hover { color: var(--color-text-primary); background: var(--color-surface); }
.chain-order-type-switch a[aria-current='page'] { border-color: var(--color-border); color: var(--color-text-primary); background: var(--color-surface); box-shadow: var(--shadow-xs); font-weight: 600; }
@media (pointer: coarse) { .chain-order-type-switch a { min-height: 44px; } }
@media (forced-colors: active) { .chain-order-type-switch a[aria-current='page'] { border-color: Highlight; } }
</style>

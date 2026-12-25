<template>
  <div role="status" class="flex min-h-36 flex-col items-center justify-center gap-3 py-8 text-center text-sm text-[var(--color-text-secondary)]">
    <Icon name="inbox" size="xl" class="text-[var(--color-text-muted)]" aria-hidden="true" />
    <slot />
  </div>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'
</script>

<template>
  <span class="support-chat-status" :data-state="status">
    <Icon :name="status === 'waiting' ? 'clock' : status === 'active' ? 'checkCircle' : 'x'" size="sm" aria-hidden="true" />
    {{ t(`supportChat.status.${status}`) }}
  </span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { SupportChatStatus } from '@/api/supportChat'

defineProps<{ status: SupportChatStatus }>()
const { t } = useI18n()
</script>

<style scoped>
.support-chat-status {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  gap: 0.3125rem;
  padding: 0.1875rem 0.5rem;
  border-radius: 0.5rem;
  background: var(--color-surface-soft);
  color: var(--color-text-secondary);
  font-size: 0.75rem;
  line-height: 1.45;
  font-weight: 550;
}
.support-chat-status[data-state='active'] {
  background: var(--color-primary-soft);
  color: var(--color-primary-hover);
}
.support-chat-status > svg { flex-shrink: 0; width: 0.875rem; height: 0.875rem; }
</style>

<template>
  <span
    class="support-chat-availability"
    :data-availability="availability"
    role="status"
    aria-atomic="true"
    data-testid="support-chat-availability"
  >
    <Icon :name="availability === 'online' ? 'chat' : availability === 'offline' ? 'clock' : 'chatBubble'" size="sm" aria-hidden="true" />
    {{ t(`supportChat.availability.${availability}`) }}
  </span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { SupportChatAvailability } from '@/api/supportChat'

defineProps<{ availability: SupportChatAvailability }>()
const { t } = useI18n()
</script>

<style scoped>
.support-chat-availability {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.125rem 0.4375rem;
  border: 1px solid var(--color-border);
  border-radius: 0.5rem;
  background: var(--color-surface-soft);
  color: var(--color-text-secondary);
  font-size: 0.75rem;
  font-weight: 600;
  line-height: 1.4;
  white-space: nowrap;
}
.support-chat-availability[data-availability='online'] {
  border-color: var(--color-success-border, var(--color-primary-border));
  background: var(--color-success-soft, var(--color-primary-soft));
  color: var(--color-success);
}
.support-chat-availability > svg { flex: 0 0 0.875rem; width: 0.875rem; height: 0.875rem; }
</style>

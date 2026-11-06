<template>
  <section
    class="whitelist-editor"
    data-testid="group-user-whitelist-editor"
    :aria-labelledby="titleId"
  >
    <div class="whitelist-editor__header mb-4">
      <div class="min-w-0">
        <h3 :id="titleId" class="whitelist-editor__title">
          {{ t('admin.groups.userWhitelist.title') }}
        </h3>
        <p class="whitelist-editor__hint">
          {{ t('admin.groups.userWhitelist.description') }}
        </p>
      </div>
      <Toggle
        v-if="loaded"
        v-model="enabled"
        data-testid="group-user-whitelist-toggle"
        :disabled="busy || disabled"
        :label="t('admin.groups.userWhitelist.enabled')"
        @update:model-value="clearTransientFeedback"
      />
    </div>

    <div
      v-if="loading"
      class="whitelist-editor__state"
      data-testid="group-user-whitelist-loading"
      role="status"
    >
      {{ t('admin.groups.userWhitelist.loading') }}
    </div>

    <div
      v-else-if="loadError"
      class="whitelist-editor__error"
      data-testid="group-user-whitelist-load-error"
      role="alert"
    >
      {{ loadError }}
    </div>

    <div v-else-if="loaded" class="space-y-3">
      <template v-if="enabled || users.length > 0 || normalizedEmails.length > 0">
      <div>
        <label :for="emailsId" class="input-label">
          {{ t('admin.groups.userWhitelist.addEmails') }}
        </label>
        <textarea
          :id="emailsId"
          v-model="emailInput"
          class="input min-h-16 resize-y"
          rows="2"
          data-testid="group-user-whitelist-emails"
          :placeholder="t('admin.groups.userWhitelist.emailPlaceholder')"
          :disabled="busy || disabled"
          :aria-describedby="emailsHintId"
          @input="clearTransientFeedback"
        />
        <div class="mt-2 flex flex-wrap items-center justify-between gap-2">
          <p :id="emailsHintId" class="input-hint m-0">
            {{ t('admin.groups.userWhitelist.emailHint') }}
          </p>
          <button
            type="button"
            class="btn btn-secondary"
            data-testid="group-user-whitelist-resolve"
            :disabled="busy || disabled || normalizedEmails.length === 0"
            @click="resolveInputEmails"
          >
            {{
              resolving
                ? t('admin.groups.userWhitelist.resolving')
                : t('admin.groups.userWhitelist.resolve')
            }}
          </button>
        </div>
      </div>

      <div class="whitelist-editor__members">
        <div class="whitelist-editor__members-header">
          <span class="whitelist-editor__label">
            {{ t('admin.groups.userWhitelist.members') }}
          </span>
          <span class="whitelist-editor__count">
            {{ t('admin.groups.userWhitelist.memberCount', { count: users.length }) }}
          </span>
        </div>

        <div v-if="users.length === 0" class="whitelist-editor__empty">
          {{ t('admin.groups.userWhitelist.noMembers') }}
        </div>
        <div v-else class="whitelist-editor__table-wrap">
          <table class="whitelist-editor__table">
            <thead>
              <tr>
                <th scope="col">{{ t('admin.groups.userWhitelist.columns.id') }}</th>
                <th scope="col" class="whitelist-editor__email">{{ t('admin.groups.userWhitelist.columns.email') }}</th>
                <th scope="col">{{ t('admin.groups.userWhitelist.columns.status') }}</th>
                <th scope="col" class="text-right">
                  {{ t('admin.groups.userWhitelist.columns.actions') }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="user in users"
                :key="user.id"
                data-testid="group-user-whitelist-user"
              >
                <td class="font-mono text-xs">#{{ user.id }}</td>
                <td class="whitelist-editor__email" :title="user.email">{{ user.email }}</td>
                <td>
                  <span
                    :class="['badge', user.status === 'active' ? 'badge-success' : 'badge-danger']"
                  >
                    {{ userStatusLabel(user.status) }}
                  </span>
                </td>
                <td class="text-right">
                  <button
                    type="button"
                    class="whitelist-editor__remove"
                    :data-testid="`group-user-whitelist-remove-${user.id}`"
                    :disabled="busy || disabled"
                    :aria-label="t('admin.groups.userWhitelist.removeUser', { email: user.email })"
                    @click="removeUser(user.id)"
                  >
                    {{ t('common.remove') }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      </template>
      <p
        v-if="enabled && users.length === 0 && normalizedEmails.length === 0"
        class="whitelist-editor__warning"
        data-testid="group-user-whitelist-empty-error"
        aria-live="polite"
      >
        {{ t('admin.groups.userWhitelist.emptyEnabled') }}
      </p>

      <div
        v-if="conflict"
        class="whitelist-editor__warning"
        data-testid="group-user-whitelist-conflict"
        role="alert"
      >
        {{ t('admin.groups.userWhitelist.conflict') }}
      </div>
      <div
        v-else-if="actionError"
        class="whitelist-editor__error"
        data-testid="group-user-whitelist-error"
        role="alert"
      >
        {{ actionError }}
      </div>
    </div>
    <button
      v-if="loadError || conflict"
      type="button"
      class="btn btn-secondary mt-3"
      data-testid="group-user-whitelist-reload"
      :disabled="busy || disabled"
      @click="load"
    >{{ t('admin.groups.userWhitelist.reload') }}</button>
  </section>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import {
  getGroupUserWhitelist,
  resolveGroupUserWhitelistEmails,
  type GroupUserWhitelistConfig,
  type GroupUserWhitelistUser,
  type ReplaceGroupUserWhitelistRequest,
} from '@/api/admin/groupUserWhitelist'
import Toggle from '@/components/common/Toggle.vue'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  groupId?: number
  disabled?: boolean
}>()

const emit = defineEmits<{
  busy: [value: boolean]
}>()

const { t } = useI18n()
const instanceId = Math.random().toString(36).slice(2)
const titleId = `group-user-whitelist-title-${instanceId}`
const emailsId = `group-user-whitelist-emails-${instanceId}`
const emailsHintId = `group-user-whitelist-emails-hint-${instanceId}`

const loaded = ref(false)
const loading = ref(false)
const resolving = ref(false)
const enabled = ref(false)
const revision = ref(0)
const users = ref<GroupUserWhitelistUser[]>([])
const emailInput = ref('')
const loadError = ref('')
const actionError = ref('')
const conflict = ref(false)

const busy = computed(() => loading.value || resolving.value)
let initialState = ''
const stateKey = () => JSON.stringify([enabled.value, users.value.map((user) => user.id).sort((a, b) => a - b)])

let generation = 0
const controllers = new Set<AbortController>()

const normalizedEmails = computed(() => {
  const unique = new Set<string>()
  for (const value of emailInput.value.split(/[\n,]+/)) {
    const email = value.trim().toLowerCase()
    if (email) unique.add(email)
  }
  return [...unique]
})

const userStatusLabel = (status: string) => {
  if (status === 'active' || status === 'inactive') {
    return t(`admin.accounts.status.${status}`)
  }
  return status
}

const abortPending = () => {
  generation += 1
  controllers.forEach((controller) => controller.abort())
  controllers.clear()
}

const beginRequest = () => {
  const controller = new AbortController()
  controllers.add(controller)
  return { controller, requestGeneration: generation, groupId: props.groupId }
}

const isCurrent = (requestGeneration: number, groupId: number | undefined, controller: AbortController) =>
  requestGeneration === generation && groupId === props.groupId && !controller.signal.aborted

const finishRequest = (controller: AbortController) => {
  controllers.delete(controller)
}

const clearTransientFeedback = () => {
  actionError.value = ''
}

const applyConfig = (config: GroupUserWhitelistConfig) => {
  enabled.value = config.whitelist_enabled
  revision.value = config.revision
  users.value = [...config.users]
  conflict.value = false
  initialState = stateKey()
}

const load = async () => {
  abortPending()
  loaded.value = false
  loading.value = true
  resolving.value = false
  emailInput.value = ''
  loadError.value = ''
  clearTransientFeedback()
  if (props.groupId === undefined) {
    applyConfig({ group_id: 0, whitelist_enabled: false, revision: 0, users: [] })
    loaded.value = true
    loading.value = false
    return
  }
  const { controller, requestGeneration, groupId } = beginRequest()
  try {
    const config = await getGroupUserWhitelist(groupId!, { signal: controller.signal })
    if (!isCurrent(requestGeneration, groupId, controller)) return
    applyConfig(config)
    loaded.value = true
  } catch (error) {
    if (!isCurrent(requestGeneration, groupId, controller)) return
    loadError.value = extractApiErrorMessage(error, t('admin.groups.userWhitelist.loadFailed'))
  } finally {
    finishRequest(controller)
    if (requestGeneration === generation && groupId === props.groupId) loading.value = false
  }
}

const resolveInputEmails = async () => {
  const emails = normalizedEmails.value
  if (busy.value || props.disabled || emails.length === 0) return
  clearTransientFeedback()
  resolving.value = true
  const { controller, requestGeneration, groupId } = beginRequest()
  try {
    const resolved = await resolveGroupUserWhitelistEmails(groupId, emails, {
      signal: controller.signal,
    })
    if (!isCurrent(requestGeneration, groupId, controller)) return
    const byId = new Map(users.value.map((user) => [user.id, user]))
    resolved.forEach((user) => byId.set(user.id, user))
    users.value = [...byId.values()]
    emailInput.value = ''
  } catch (error) {
    if (!isCurrent(requestGeneration, groupId, controller)) return
    actionError.value = extractApiErrorMessage(error, t('admin.groups.userWhitelist.resolveFailed'))
  } finally {
    finishRequest(controller)
    if (requestGeneration === generation && groupId === props.groupId) resolving.value = false
  }
}

const removeUser = (userId: number) => {
  if (busy.value || props.disabled) return
  clearTransientFeedback()
  users.value = users.value.filter((user) => user.id !== userId)
}

// null blocks submission; undefined preserves an unchanged policy. Pending
// emails go with the form so a single click never silently drops typed input.
const prepare = (): ReplaceGroupUserWhitelistRequest | null | undefined => {
  if (!loaded.value || busy.value || loadError.value || conflict.value) return null
  if (stateKey() === initialState && normalizedEmails.value.length === 0) return undefined
  if (enabled.value && users.value.length === 0 && normalizedEmails.value.length === 0) return null
  return {
    whitelist_enabled: enabled.value,
    revision: revision.value,
    user_ids: users.value.map((user) => user.id),
    ...(normalizedEmails.value.length > 0 ? { emails: normalizedEmails.value } : {}),
  }
}

const handleSubmitError = (error: unknown) => {
  if (!error || typeof error !== 'object') return
  const value = error as { reason?: string }
  if (value.reason === 'GROUP_USER_WHITELIST_CONFLICT') conflict.value = true
  else if (value.reason?.startsWith('GROUP_USER_WHITELIST_')) {
    actionError.value = extractApiErrorMessage(error, t('admin.groups.userWhitelist.saveFailed'))
  }
}

defineExpose({ prepare, handleSubmitError })
watch(busy, (value) => emit('busy', value), { immediate: true, flush: 'sync' })
watch(() => props.groupId, load, { immediate: true })
onUnmounted(abortPending)
</script>

<style scoped>
.whitelist-editor {
  min-width: 0;
  padding-top: 1.25rem;
  border-top: 1px solid var(--color-border);
}

.whitelist-editor__header,
.whitelist-editor__toggle-row,
.whitelist-editor__members-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}

.whitelist-editor__title,
.whitelist-editor__label {
  color: var(--color-text-primary);
  font-size: 0.875rem;
  font-weight: 600;
}

.whitelist-editor__hint,
.whitelist-editor__count {
  margin-top: 0.25rem;
  color: var(--color-text-muted);
  font-size: 0.75rem;
  line-height: 1.4;
}

.whitelist-editor__state,
.whitelist-editor__empty {
  padding: 1.25rem 0;
  color: var(--color-text-muted);
  font-size: 0.875rem;
  text-align: center;
}

.whitelist-editor__members {
  overflow: hidden;
  border: 1px solid var(--color-border-subtle);
  border-radius: 0.5rem;
  background: var(--color-surface);
}

.whitelist-editor__members-header {
  align-items: center;
  padding: 0.625rem 0.5rem;
  border-bottom: 1px solid var(--color-border-subtle);
}

.whitelist-editor__table-wrap {
  max-height: 16rem;
  overflow: auto;
}

.whitelist-editor__table {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
  font-size: 0.8125rem;
}

.whitelist-editor__table th,
.whitelist-editor__table td {
  padding: 0.625rem 0.5rem;
  border-bottom: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  text-align: left;
  vertical-align: middle;
}

.whitelist-editor__table th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--color-surface-raised);
  color: var(--color-text-muted);
  font-size: 0.75rem;
  font-weight: 600;
}

.whitelist-editor__email {
  width: 48%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.whitelist-editor__remove {
  padding: 0.25rem 0.5rem;
  border-radius: 0.375rem;
  color: var(--color-danger);
  font-size: 0.75rem;
  font-weight: 600;
  transition: background-color var(--motion-fast, 150ms), color var(--motion-fast, 150ms);
}

.whitelist-editor__remove:hover:not(:disabled) {
  background: color-mix(in srgb, var(--color-danger) 10%, transparent);
}

.whitelist-editor__remove:focus-visible {
  outline: 2px solid var(--color-primary-ring, var(--color-primary));
  outline-offset: 2px;
}

.whitelist-editor__remove:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}

.whitelist-editor__error,
.whitelist-editor__warning,
.whitelist-editor__success {
  padding: 0.625rem 0.75rem;
  border-radius: 0.5rem;
  font-size: 0.8125rem;
  line-height: 1.4;
}

.whitelist-editor__error {
  color: var(--color-danger);
  background: color-mix(in srgb, var(--color-danger) 10%, transparent);
}

.whitelist-editor__warning {
  color: var(--color-warning);
  background: color-mix(in srgb, var(--color-warning) 12%, transparent);
}

.whitelist-editor__success {
  color: var(--color-success);
  background: color-mix(in srgb, var(--color-success) 10%, transparent);
}

@media (max-width: 640px) {
  .whitelist-editor__table th:first-child,
  .whitelist-editor__table td:first-child {
    display: none;
  }

  .whitelist-editor__remove {
    min-height: 2.75rem;
  }
}
</style>

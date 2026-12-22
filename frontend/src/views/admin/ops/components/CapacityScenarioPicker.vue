<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAuthStore } from '@/stores/auth'
import type { CapacityPlanInput } from '@/api/admin/ops'
import { maxScenarios, parseScenarios, type SavedScenario } from '../capacityScenarios'

const props = defineProps<{
  active: string
  input: CapacityPlanInput | null
  disabled: boolean
}>()
const emit = defineEmits<{
  load: [scenario: SavedScenario]
  saved: [name: string]
  invalid: []
}>()
const auth = useAuthStore()
const { t } = useI18n()
const text = (key: string) => t(`admin.ops.planner.${key}`)
const key = computed(() => auth.user?.id ? `modurelay:ops:capacity:v1:${auth.user.id}` : '')
const plans = ref<SavedScenario[]>([])
const options = computed(() => plans.value.map(p => ({ value: p.name, label: p.name })))
const dialog = ref<'save' | 'remove' | null>(null)
const name = ref('')
const problem = ref('')
const unavailable = ref(false)
const updating = computed(() => !!props.active && props.active === name.value.trim())
const duplicate = computed(() => !updating.value && plans.value.some(p => p.name === name.value.trim()))

watch(key, owner => {
  dialog.value = null
  unavailable.value = !owner
  plans.value = []
  if (!owner) return
  try {
    plans.value = parseScenarios(localStorage.getItem(owner))
  } catch {
    unavailable.value = true
  }
}, { immediate: true })

function choose(value: unknown) {
  const plan = plans.value.find(p => p.name === value)
  if (plan) emit('load', plan)
}
function open(action: 'save' | 'remove') {
  if (action === 'save' && !props.input) {
    emit('invalid')
    return
  }
  name.value = props.active
  problem.value = ''
  dialog.value = action
}
function commit() {
  if (!key.value || !dialog.value) return
  const remove = dialog.value === 'remove'
  const title = name.value.trim()
  const next = plans.value.filter(p => p.name !== title)
  if (!remove) {
    if (!props.input || duplicate.value || !title || title.length > 40) return
    if (next.length >= maxScenarios) {
      problem.value = 'limitReached'
      return
    }
    next.unshift({ name: title, input: { ...props.input } })
  }
  try {
    // Check for edits made in another tab since this list was loaded.
    const latest = parseScenarios(localStorage.getItem(key.value))
    if (JSON.stringify(latest) !== JSON.stringify(plans.value)) {
      problem.value = 'staleList'
      return
    }
    const normalized = parseScenarios(JSON.stringify(next))
    localStorage.setItem(key.value, JSON.stringify(normalized))
    plans.value = normalized
    emit('saved', remove ? '' : title)
    dialog.value = null
  } catch {
    problem.value = 'storageError'
  }
}
</script>

<template>
  <div class="scenario-tools">
    <Select v-if="plans.length" class="scenario-select" :model-value="active || null" :options="options"
      :aria-label="text('saved')" :placeholder="text('saved')" :disabled="disabled" @update:model-value="choose" />
    <button type="button" class="btn btn-secondary btn-sm" :disabled="disabled || unavailable" data-testid="save-scenario" @click="open('save')">
      <Icon name="plus" size="sm" aria-hidden="true" />{{ text('save') }}
    </button>
    <button v-if="active" type="button" class="btn btn-secondary btn-sm" :disabled="disabled || unavailable"
      data-testid="remove-scenario" :aria-label="text('remove')" @click="open('remove')">
      <Icon name="trash" size="sm" aria-hidden="true" />{{ text('remove') }}
    </button>
    <p v-if="unavailable" class="storage-note" role="status">{{ text('storageError') }}</p>
  </div>
  <BaseDialog :show="!!dialog" :title="text(dialog === 'remove' ? 'remove' : 'save')" width="narrow" @close="dialog = null">
    <template v-if="dialog === 'save'">
      <label for="scenario-name" class="input-label">{{ text('name') }}</label>
      <input id="scenario-name" v-model="name" class="input" maxlength="40" autocomplete="off" :placeholder="text('nameHint')"
        :aria-invalid="duplicate" aria-describedby="scenario-note" @keydown.enter.prevent="commit" />
      <p id="scenario-note" class="storage-note mt-2">{{ text('localOnly') }}</p>
      <p v-if="duplicate" class="problem" role="alert">{{ text('duplicate') }}</p>
    </template>
    <p v-else class="break-words">{{ t('admin.ops.planner.removeConfirm', { name: active }) }}</p>
    <p v-if="problem" role="alert" class="problem">{{ text(problem) }}</p>
    <template #footer>
      <div class="flex flex-wrap justify-end gap-2">
        <button type="button" class="btn btn-secondary" @click="dialog = null">{{ text('cancel') }}</button>
        <button type="button" class="btn" :class="dialog === 'remove' ? 'btn-danger' : 'btn-primary'" data-testid="confirm-scenario"
          :disabled="dialog === 'save' && (!name.trim() || duplicate || !input)" @click="commit">
          {{ text(dialog === 'remove' ? 'remove' : updating ? 'overwrite' : 'saveNew') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<style scoped>
.scenario-tools { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; min-width: 0; flex: 1 1 auto; }
.scenario-select { flex: 1 1 160px; min-width: 0; max-width: 100%; }
.storage-note, .problem { font-size: 13px; line-height: 1.6; color: var(--color-text-secondary); }
.problem { color: var(--color-danger); }
@container (max-width: 510px) { .btn { min-height: 42px; } }
</style>

import { nextTick } from 'vue'
import type { VueWrapper } from '@vue/test-utils'
import Select, { type SelectOption } from '@/components/common/Select.vue'

/** Exercise the shared Select's event contract in page-level business tests. */
export async function updateSelect(
  select: VueWrapper<InstanceType<typeof Select>>,
  value: string | number | boolean | null,
): Promise<void> {
  const option = (select.props('options') as SelectOption[]).find(item => item.value === value) ?? null
  select.vm.$emit('update:modelValue', value)
  select.vm.$emit('change', value, option)
  await nextTick()
}

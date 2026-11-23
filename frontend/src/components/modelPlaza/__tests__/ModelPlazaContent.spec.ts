import { defineComponent } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import type { ModelPlazaGroup, ModelPlazaResponse, PlazaModel } from '@/api/modelPlaza'
import ModelPlazaContent from '../ModelPlazaContent.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key} ${Object.values(params).join(' ')}` : key
    })
  }
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ isAuthenticated: true })
}))

enableAutoUnmount(afterEach)

const FilterBarStub = defineComponent({
  name: 'PlazaFilterBar',
  props: {
    search: { type: String, required: true }
  },
  emits: ['update:search', 'update:platform'],
  template: `
    <div>
      <input
        aria-label="Model search"
        :value="search"
        @input="$emit('update:search', $event.target.value)"
      />
      <button type="button" data-testid="search-last-model" @click="$emit('update:search', 'needle-model')">Search last model</button>
      <button type="button" data-testid="clear-search" @click="$emit('update:search', '')">Clear search</button>
      <button type="button" data-testid="filter-platform" @click="$emit('update:platform', 'anthropic')">Filter platform</button>
      <button type="button" data-testid="clear-platform" @click="$emit('update:platform', 'all')">Clear platform</button>
    </div>
  `
})

const GroupSectionStub = defineComponent({
  name: 'PlazaGroupSection',
  props: {
    group: { type: Object, required: true }
  },
  template: '<article class="test-group">{{ group.name }}</article>'
})

function model(name: string, platform: string): PlazaModel {
  return {
    name,
    platform,
    pricing: null,
    official_pricing: null
  }
}

function group(index: number): ModelPlazaGroup {
  const number = index + 1
  const platform = number <= 2 || number % 2 === 1 ? 'openai' : 'anthropic'
  const modelName = number <= 2 ? 'shared-model' : number === 21 ? 'needle-model' : `model-${number}`

  return {
    id: number,
    name: `Group ${String(number).padStart(2, '0')}`,
    description: '',
    platform,
    subscription_type: 'standard',
    rate_multiplier: 1,
    peak_rate_enabled: false,
    peak_start: '',
    peak_end: '',
    peak_rate_multiplier: 1,
    is_exclusive: false,
    image_rate_independent: false,
    image_rate_multiplier: 1,
    video_rate_independent: false,
    video_rate_multiplier: 1,
    long_context_pricing_enabled: true,
    models: [model(modelName, platform)]
  }
}

function catalog(): ModelPlazaResponse {
  return {
    description: '',
    groups: Array.from({ length: 21 }, (_, index) => group(index))
  }
}

function mountContent() {
  return mount(ModelPlazaContent, {
    props: { response: catalog(), loading: false },
    global: {
      stubs: {
        PlazaFilterBar: FilterBarStub,
        PlazaGroupSection: GroupSectionStub,
        Icon: true
      }
    }
  })
}

function visibleGroupNames(wrapper: ReturnType<typeof mountContent>): string[] {
  return wrapper.findAll('.test-group').map((item) => item.text())
}

function summaryText(wrapper: ReturnType<typeof mountContent>): string {
  return wrapper.get('.plaza-results-summary > span').text()
}

describe('ModelPlazaContent 渐进渲染', () => {
  it('renders the first batch and keeps summary counts based on the full catalog', async () => {
    const wrapper = mountContent()

    expect(visibleGroupNames(wrapper)).toHaveLength(12)
    expect(visibleGroupNames(wrapper)).toContain('Group 12')
    expect(visibleGroupNames(wrapper)).not.toContain('Group 13')
    expect(summaryText(wrapper)).toContain('21 20')

    await wrapper.get('.plaza-load-more-button').trigger('click')

    expect(visibleGroupNames(wrapper)).toHaveLength(21)
    expect(summaryText(wrapper)).toContain('21 20')
    expect(wrapper.find('.plaza-load-more').exists()).toBe(false)
  })

  it('resets the visible batch after a platform filter changes', async () => {
    const wrapper = mountContent()
    await wrapper.get('.plaza-load-more-button').trigger('click')

    await wrapper.get('[data-testid="filter-platform"]').trigger('click')
    expect(visibleGroupNames(wrapper)).toHaveLength(9)

    await wrapper.get('[data-testid="clear-platform"]').trigger('click')
    expect(visibleGroupNames(wrapper)).toHaveLength(12)
    expect(visibleGroupNames(wrapper)).not.toContain('Group 13')
    expect(summaryText(wrapper)).toContain('21 20')
  })

  it('searches all groups and returns to the first batch when search clears', async () => {
    const wrapper = mountContent()
    await wrapper.get('.plaza-load-more-button').trigger('click')

    await wrapper.get('[data-testid="search-last-model"]').trigger('click')
    expect(visibleGroupNames(wrapper)).toEqual(['Group 21'])
    expect(summaryText(wrapper)).toContain('1 1')

    await wrapper.get('[data-testid="clear-search"]').trigger('click')
    expect(visibleGroupNames(wrapper)).toHaveLength(12)
    expect(visibleGroupNames(wrapper)).not.toContain('Group 13')
    expect(summaryText(wrapper)).toContain('21 20')
  })
})

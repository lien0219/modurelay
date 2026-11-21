import { computed } from 'vue'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import { getPresetMappingsByPlatform } from '../useModelWhitelist'

vi.mock('@/api/admin/accounts', () => ({
  getAntigravityDefaultModelMapping: vi.fn(),
}))

const passthroughModels = [
  ['gemini-3.1-pro-high', '3.1-Pro-High'],
  ['gemini-3.1-pro-low', '3.1-Pro-Low'],
  ['gemini-2.5-flash-image', '2.5-Flash-Image'],
  ['gemini-3.1-flash-image', '3.1-Flash-Image'],
  ['gemini-3-flash', '3-Flash'],
  ['gemini-2.5-flash-lite', '2.5-Flash-Lite'],
] as const

describe('model mapping preset language', () => {
  it('updates only system passthrough labels when the language changes and preserves mapping data', () => {
    const i18n = createI18n({
      legacy: false,
      locale: 'zh',
      messages: {
        zh: { admin: { accounts: { modelPassthrough: '{model} 透传' } } },
        en: { admin: { accounts: { modelPassthrough: '{model} passthrough' } } },
      },
    })
    const original = getPresetMappingsByPlatform('antigravity').map(preset => ({ ...preset }))
    const presets = computed(() => getPresetMappingsByPlatform('antigravity', i18n.global.t))
    const mappingData = (items: typeof original) => items.map(({ from, to, color }) => ({ from, to, color }))

    for (const [model, name] of passthroughModels) {
      expect(presets.value.find(preset => preset.from === model && preset.to === model)?.label).toBe(name + ' 透传')
    }
    expect(mappingData(presets.value)).toEqual(mappingData(original))

    i18n.global.locale.value = 'en'
    for (const [model, name] of passthroughModels) {
      expect(presets.value.find(preset => preset.from === model && preset.to === model)?.label).toBe(name + ' passthrough')
    }
    expect(mappingData(presets.value)).toEqual(mappingData(original))
    expect(presets.value.filter((preset, index) => preset.label !== original[index].label)).toHaveLength(6)
    expect(getPresetMappingsByPlatform('antigravity')).toEqual(original)
  })

  it.each(['openai', 'gemini', 'grok', 'xai', 'bedrock', 'anthropic', 'claude'])(
    'preserves all %s presets without translating model identifiers', platform => {
      const translate = vi.fn((key: string) => key)
      expect(getPresetMappingsByPlatform(platform, translate)).toEqual(getPresetMappingsByPlatform(platform))
      expect(translate).not.toHaveBeenCalled()
    },
  )
})

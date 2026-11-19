export type HomeProviderBrand = 'openai' | 'anthropic' | 'gemini' | 'deepseek'

const assets: Record<HomeProviderBrand, string> = {
  openai: '/images/home/providers/openai.svg',
  anthropic: '/images/home/providers/anthropic.svg',
  gemini: '/images/home/providers/gemini.svg',
  deepseek: '/images/home/providers/deepseek.svg'
}

const brandByProvider: Record<string, HomeProviderBrand> = {
  openai: 'openai',
  sora: 'openai',
  anthropic: 'anthropic',
  claude: 'anthropic',
  gemini: 'gemini',
  veo: 'gemini',
  deepseek: 'deepseek'
}

export function getHomeProviderLogo(providerId: string) {
  const brand = brandByProvider[providerId.toLowerCase()]
  return brand ? { brand, src: assets[brand] } : undefined
}

const assets = {
  openai: '/images/home/providers/openai.svg',
  anthropic: '/images/home/providers/anthropic.svg',
  gemini: '/images/home/providers/gemini.svg',
  deepseek: '/images/home/providers/deepseek.svg',
  grok: '/images/home/providers/grok.svg',
  llama: '/images/home/providers/llama.svg',
  mistral: '/images/home/providers/mistral.svg',
  kimi: '/images/home/providers/kimi.svg',
  qwen: '/images/home/providers/qwen.svg',
  glm: '/images/home/providers/glm.svg',
  minimax: '/images/home/providers/minimax.svg',
  doubao: '/images/home/providers/doubao.svg',
  hunyuan: '/images/home/providers/hunyuan.svg',
  ernie: '/images/home/providers/ernie.svg',
  spark: '/images/home/providers/spark.svg',
  step: '/images/home/providers/step.svg',
  yi: '/images/home/providers/yi.svg',
  baichuan: '/images/home/providers/baichuan.svg',
  internlm: '/images/home/providers/internlm.svg',
  sensenova: '/images/home/providers/sensenova.svg',
  seedance: '/images/home/providers/seedance.svg',
  wan: '/images/home/providers/wan.png',
  kling: '/images/home/providers/kling.svg',
  hailuo: '/images/home/providers/hailuo.svg',
  vidu: '/images/home/providers/vidu.svg'
} as const

export type HomeProviderBrand = keyof typeof assets

const brandByProvider: Record<string, HomeProviderBrand> = {
  openai: 'openai',
  sora: 'openai',
  anthropic: 'anthropic',
  claude: 'anthropic',
  gemini: 'gemini',
  veo: 'gemini',
  deepseek: 'deepseek',
  grok: 'grok',
  llama: 'llama',
  mistral: 'mistral',
  kimi: 'kimi',
  qwen: 'qwen',
  glm: 'glm',
  minimax: 'minimax',
  doubao: 'doubao',
  hunyuan: 'hunyuan',
  ernie: 'ernie',
  spark: 'spark',
  step: 'step',
  yi: 'yi',
  baichuan: 'baichuan',
  internlm: 'internlm',
  sensenova: 'sensenova',
  seedance: 'seedance',
  wan: 'wan',
  kling: 'kling',
  hailuo: 'hailuo',
  vidu: 'vidu',
  hunyuanvideo: 'hunyuan'
}

export function getHomeProviderLogo(providerId: string) {
  const brand = brandByProvider[providerId.toLowerCase()]
  return brand ? { brand, src: assets[brand] } : undefined
}

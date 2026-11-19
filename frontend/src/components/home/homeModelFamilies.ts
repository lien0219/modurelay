export type HomeModelCategory = 'text' | 'video'

export interface HomeModelFamily {
  id: string
  name: string
  chineseName?: string
  iconModel: string
}

const families: Record<HomeModelCategory, HomeModelFamily[]> = {
  text: [
    { id: 'openai', name: 'OpenAI', iconModel: 'gpt-4' },
    { id: 'claude', name: 'Claude', iconModel: 'claude' },
    { id: 'gemini', name: 'Gemini', iconModel: 'gemini' },
    { id: 'grok', name: 'Grok', iconModel: 'grok' },
    { id: 'llama', name: 'Llama', iconModel: 'llama' },
    { id: 'mistral', name: 'Mistral', iconModel: 'mistral' },
    { id: 'deepseek', name: 'DeepSeek', iconModel: 'deepseek' },
    { id: 'kimi', name: 'Kimi', iconModel: 'kimi' },
    { id: 'qwen', name: 'Qwen', chineseName: '通义千问', iconModel: 'qwen' },
    { id: 'glm', name: 'GLM', chineseName: '智谱', iconModel: 'glm' },
    { id: 'minimax', name: 'MiniMax', iconModel: 'minimax' },
    { id: 'doubao', name: 'Doubao', chineseName: '豆包', iconModel: 'doubao' },
    { id: 'hunyuan', name: 'Hunyuan', chineseName: '腾讯混元', iconModel: 'hunyuan' },
    { id: 'ernie', name: 'ERNIE', chineseName: '文心', iconModel: 'ernie' },
    { id: 'spark', name: 'Spark', chineseName: '讯飞星火', iconModel: 'spark' },
    { id: 'step', name: 'Step', chineseName: '阶跃星辰', iconModel: 'step' },
    { id: 'yi', name: 'Yi', chineseName: '零一万物', iconModel: 'yi-large' },
    { id: 'baichuan', name: 'Baichuan', chineseName: '百川', iconModel: 'baichuan' },
    { id: 'internlm', name: 'InternLM', chineseName: '书生', iconModel: 'internlm' },
    { id: 'sensenova', name: 'SenseNova', chineseName: '日日新', iconModel: 'sensenova' }
  ],
  video: [
    { id: 'sora', name: 'Sora', iconModel: 'sora' },
    { id: 'veo', name: 'Veo', iconModel: 'veo-3' },
    { id: 'seedance', name: 'Seedance', iconModel: 'seedance' },
    { id: 'wan', name: 'Wan', chineseName: '通义万相', iconModel: 'wan' },
    { id: 'kling', name: 'Kling', chineseName: '可灵', iconModel: 'kling' },
    { id: 'hailuo', name: 'Hailuo', chineseName: '海螺', iconModel: 'hailuo' },
    { id: 'vidu', name: 'Vidu', iconModel: 'vidu' },
    { id: 'hunyuanvideo', name: 'HunyuanVideo', chineseName: '混元视频', iconModel: 'hunyuan' }
  ]
}

export function getHomeModelFamilies(category: HomeModelCategory): HomeModelFamily[] {
  return families[category]
}

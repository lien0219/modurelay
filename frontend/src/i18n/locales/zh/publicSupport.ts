export default {
  title: '帮助与客服',
  replyNotification: '客服有新回复，点击查看对话',
  description: '查找常见问题，或联系站方。',
  search: '搜索常见问题',
  faqTitle: '常见问题',
  matches: '找到 {count} 条常见问题',
  noMatches: '没有找到匹配的常见问题。可以换个关键词，或通过下方方式求助。',
  documentation: '使用文档',
  modelPlaza: '模型广场',
  openAiBase: 'OpenAI 兼容 Base URL',
  pricingUnavailable: '当前没有可直接打开的模型价格页面。',
  contactTitle: '仍需帮助？',
  noContact: '站点暂未配置免登录联系方式。',
  telegram: '通过 Telegram 联系',
  ticket: '提交工单',
  loginForTicket: '登录后提交工单',
  quietMode: '不打扰',
  quietModeHint: '停止自动巡游和冒泡，仍可手动拖拽。',
  mascotSpeech: {
    stretch: '伸个懒腰。',
    view: '嗯，这里视野不错。',
    back: '溜达一圈，回来啦。',
    rest: '歇一小会儿。'
  },
  faq: {
    apiKey: {
      question: '怎么创建 API 密钥？',
      answer: '登录后在控制台打开「API 密钥」，点击创建。只把密钥填入需要调用 API 的客户端，不要在客服或工单中粘贴完整密钥。',
      keywords: 'API key apikey token 令牌 密钥 新建 生成 密码 sk key'
    },
    baseUrl: {
      question: 'Base URL 怎么填？',
      answer: '使用站点提供的 API 接入地址作为 Base URL。不同客户端对路径的要求可能不同，请按接入文档填写，避免重复添加版本路径。',
      keywords: 'endpoint base url baseurl api_base_url api 接口 地址 接入 域名 v1 客户端 SDK'
    },
    pricing: {
      question: '在哪里查看模型和价格？',
      answer: '打开模型广场查看当前可见的模型和展示价格，以页面所示为准。',
      keywords: 'model pricing 价格 多少钱 费率 单价 计费 模型 列表'
    },
    access: {
      question: '登录失败或收不到验证码怎么办？',
      answer: '确认账号或邮箱填写正确；若未收到邮件验证码，请检查垃圾邮件，并在倒计时结束后再试。仍无法登录，可使用下方已公开的联系方式。不要提供密码或验证码。',
      keywords: 'login register verify otp email 登录 注册 验证码 收不到 邮件 邮箱 密码 找回 无法登录'
    },
    payment: {
      question: '充值未到账或有订单问题怎么办？',
      answer: '先在登录后查看订单状态。如果仍有疑问，请提交工单并附订单号，便于客服核对。不要附带支付凭据或完整密钥。',
      keywords: 'payment recharge refund order 充值 到账 订单 余额 支付 退款'
    }
  }
}

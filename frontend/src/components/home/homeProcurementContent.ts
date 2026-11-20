export type ProcurementStageIcon = 'server' | 'creditCard' | 'shield' | 'link' | 'check' | 'swap' | 'terminal' | 'database'

export type ProcurementSceneId = 'corporate' | 'onchain' | 'channels'

export interface ProcurementStage {
  label: string
  icon: ProcurementStageIcon
  code: string
  summary: string
  detail: string
  fields: [string, string]
}

export interface ProcurementScene {
  id: ProcurementSceneId
  title: string
  code: string
  subtitle: string
  headline: string
  description: string
  tags: [string, string, string]
  preparation: [string, string, string]
  stages: [ProcurementStage, ProcurementStage, ProcurementStage]
}

export interface ProcurementContent {
  optionsLabel: string
  introduction: string
  eyebrow: string
  workflowLabel: string
  illustrationLabel: string
  detailLabel: string
  preparationLabel: string
  pauseLabel: string
  resumeLabel: string
  pausedLabel: string
  playingLabel: string
  stepsLabel: string
  roles: [string, string, string]
  scenes: ProcurementScene[]
}

const zhContent: ProcurementContent = {
  optionsLabel: '采购方式',
  introduction: '面向企业与跨区域业务，以清晰的采购流程，连接业务、财务与技术团队。',
  eyebrow: 'ENTERPRISE PROCUREMENT',
  workflowLabel: '标准化协作流程',
  illustrationLabel: '采购协作流程示意',
  detailLabel: '环节说明',
  preparationLabel: '对接前，明确这些要点',
  pauseLabel: '暂停自动切换',
  resumeLabel: '继续自动切换',
  pausedLabel: '已暂停切换',
  playingLabel: '自动演示',
  stepsLabel: '选择流程环节',
  roles: ['业务团队', '财务团队', '技术团队'],
  scenes: [
    {
      id: 'corporate',
      title: '企业对公',
      code: 'CORPORATE',
      subtitle: '企业采购与财务协作',
      headline: '让企业采购与财务流程有序衔接',
      description: '从采购主体、预算范围到付款信息，将业务需求与财务核验逐项对齐，以清晰的资料和协作流程，推进企业 AI 采购。',
      tags: ['主体信息', '付款核对', '采购核验'],
      preparation: ['采购主体与对接联系人', '预算范围与采购周期', '付款信息与核验材料'],
      stages: [
        {
          label: '企业账户', icon: 'server', code: 'ENTITY',
          summary: '明确主体与采购需求',
          detail: '梳理企业主体、业务场景与预算范围，明确采购需求和后续对接负责人。',
          fields: ['采购主体', '业务需求']
        },
        {
          label: '对公转账', icon: 'creditCard', code: 'TRANSFER',
          summary: '对齐付款与财务信息',
          detail: '按双方确认的采购安排，核对付款信息、金额与相关凭证，衔接财务流程。',
          fields: ['付款信息', '相关凭证']
        },
        {
          label: '采购核验', icon: 'shield', code: 'REVIEW',
          summary: '核对资料与采购安排',
          detail: '核对采购资料与付款信息的一致性，明确本次采购范围和后续接入安排。',
          fields: ['资料一致性', '采购范围']
        }
      ]
    },
    {
      id: 'onchain',
      title: '链上结算',
      code: 'SETTLEMENT',
      subtitle: '跨区域业务结算协作',
      headline: '以清晰的信息衔接跨区域结算',
      description: '围绕跨区域业务的结算需求，先明确网络、资产与交易信息，再逐项核对确认状态与结算口径，让沟通与核验有据可循。',
      tags: ['网络信息', '交易确认', '结算核验'],
      preparation: ['拟用资产与结算网络', '交易信息与确认要求', '结算口径与对接联系人'],
      stages: [
        {
          label: '结算网络', icon: 'link', code: 'NETWORK',
          summary: '明确资产与网络要素',
          detail: '对齐拟使用的资产、结算网络及交易要求，确认本次业务的结算安排。',
          fields: ['资产类型', '结算网络']
        },
        {
          label: '网络确认', icon: 'check', code: 'CONFIRM',
          summary: '核对交易与确认状态',
          detail: '结合交易标识与网络状态核对交易信息，明确待确认事项和核验依据。',
          fields: ['交易标识', '确认状态']
        },
        {
          label: '链上结算', icon: 'swap', code: 'RECONCILE',
          summary: '衔接核验与结算记录',
          detail: '根据交易确认结果核对结算信息，明确结算口径与后续采购安排。',
          fields: ['结算信息', '采购安排']
        }
      ]
    },
    {
      id: 'channels',
      title: '多渠道对接',
      code: 'INTEGRATION',
      subtitle: '业务系统与 API 集成',
      headline: '用标准化接口连接现有业务系统',
      description: '从现有系统与调用场景出发，梳理接口、模型和鉴权要求，通过联调验证请求与响应，让 AI 能力有序融入业务流程。',
      tags: ['系统梳理', '接口配置', '联调验证'],
      preparation: ['现有系统与调用场景', '目标模型与接口要求', '测试用例与验收范围'],
      stages: [
        {
          label: '业务系统', icon: 'database', code: 'SYSTEM',
          summary: '梳理场景与系统边界',
          detail: '明确现有系统、调用场景和数据流向，梳理模型需求与本次集成范围。',
          fields: ['调用场景', '集成范围']
        },
        {
          label: 'API 接入', icon: 'terminal', code: 'CONNECT',
          summary: '配置接口与鉴权信息',
          detail: '依据接口约定配置调用地址、模型与鉴权信息，对齐请求结构和返回格式。',
          fields: ['接口约定', '鉴权配置']
        },
        {
          label: '平台联通', icon: 'link', code: 'VALIDATE',
          summary: '验证请求与业务响应',
          detail: '通过约定的测试用例核对模型调用、响应格式与异常处理，确认联调结果。',
          fields: ['测试用例', '响应校验']
        }
      ]
    }
  ]
}

const enContent: ProcurementContent = {
  optionsLabel: 'Procurement options',
  introduction: 'Connect business, finance and engineering through clear procurement workflows for enterprise and cross-region operations.',
  eyebrow: 'ENTERPRISE PROCUREMENT',
  workflowLabel: 'A structured coordination workflow',
  illustrationLabel: 'Procurement coordination illustration',
  detailLabel: 'Step details',
  preparationLabel: 'Align these details before onboarding',
  pauseLabel: 'Pause automatic switching',
  resumeLabel: 'Resume automatic switching',
  pausedLabel: 'Switching paused',
  playingLabel: 'Automatic walkthrough',
  stepsLabel: 'Select a workflow step',
  roles: ['Business', 'Finance', 'Engineering'],
  scenes: [
    {
      id: 'corporate',
      title: 'Corporate transfer',
      code: 'CORPORATE',
      subtitle: 'Procurement and finance coordination',
      headline: 'Align enterprise procurement with your finance workflow',
      description: 'Define company details, budgets and payment information in a structured process. Give business and finance teams a shared basis for reviewing requirements, supporting records and the next steps in AI procurement.',
      tags: ['Company details', 'Payment review', 'Procurement checks'],
      preparation: ['Company details and primary contact', 'Budget range and procurement timeline', 'Payment details and supporting records'],
      stages: [
        {
          label: 'Company account', icon: 'server', code: 'ENTITY',
          summary: 'Define your entity and requirements',
          detail: 'Align company details, use cases and budget requirements, and identify the people responsible for procurement and subsequent coordination.',
          fields: ['Company details', 'Business requirements']
        },
        {
          label: 'Bank transfer', icon: 'creditCard', code: 'TRANSFER',
          summary: 'Align payment and finance details',
          detail: 'Review payment instructions, amounts and supporting records against the agreed procurement arrangements to coordinate the next finance steps.',
          fields: ['Payment details', 'Supporting records']
        },
        {
          label: 'Procurement review', icon: 'shield', code: 'REVIEW',
          summary: 'Review records and procurement scope',
          detail: 'Check that procurement records and payment information align, then clarify the agreed purchase scope and subsequent integration arrangements.',
          fields: ['Record consistency', 'Procurement scope']
        }
      ]
    },
    {
      id: 'onchain',
      title: 'On-chain settlement',
      code: 'SETTLEMENT',
      subtitle: 'Cross-region settlement coordination',
      headline: 'Bring clarity to cross-region settlement coordination',
      description: 'Start with the network, asset and transaction details for your settlement requirements. Align confirmation information and reconciliation criteria so teams can coordinate cross-region procurement around a clear set of records.',
      tags: ['Network details', 'Transaction checks', 'Reconciliation'],
      preparation: ['Proposed asset and settlement network', 'Transaction details and confirmation requirements', 'Reconciliation criteria and primary contact'],
      stages: [
        {
          label: 'Settlement network', icon: 'link', code: 'NETWORK',
          summary: 'Align asset and network requirements',
          detail: 'Review the proposed asset, settlement network and transaction requirements together before confirming the settlement arrangements for this procurement.',
          fields: ['Asset type', 'Settlement network']
        },
        {
          label: 'Network confirmation', icon: 'check', code: 'CONFIRM',
          summary: 'Review transaction and confirmation details',
          detail: 'Use the transaction reference and network status to review transaction details, identify outstanding questions and align the basis for verification.',
          fields: ['Transaction reference', 'Confirmation status']
        },
        {
          label: 'On-chain settlement', icon: 'swap', code: 'RECONCILE',
          summary: 'Connect verification with settlement records',
          detail: 'Review settlement information against transaction confirmation results, then align reconciliation criteria and the next steps in the procurement process.',
          fields: ['Settlement details', 'Procurement arrangements']
        }
      ]
    },
    {
      id: 'channels',
      title: 'Multi-channel integration',
      code: 'INTEGRATION',
      subtitle: 'Business systems and API integration',
      headline: 'Connect existing systems through a structured integration',
      description: 'Map your existing systems and use cases, then align API, model and authentication requirements. Validate requests and responses with agreed test cases to bring AI capabilities into your business workflows.',
      tags: ['System mapping', 'API configuration', 'Integration checks'],
      preparation: ['Existing systems and target use cases', 'Target models and API requirements', 'Test cases and acceptance scope'],
      stages: [
        {
          label: 'Business app', icon: 'database', code: 'SYSTEM',
          summary: 'Map use cases and boundaries',
          detail: 'Identify existing systems, use cases and data flows, then agree on model requirements and the scope of the integration.',
          fields: ['Target use cases', 'Integration scope']
        },
        {
          label: 'API access', icon: 'terminal', code: 'CONNECT',
          summary: 'Configure API and authentication details',
          detail: 'Configure endpoints, models and authentication against the agreed API requirements, and align request structures with the expected response formats.',
          fields: ['API requirements', 'Authentication setup']
        },
        {
          label: 'Validate APIs', icon: 'link', code: 'VALIDATE',
          summary: 'Validate requests and business responses',
          detail: 'Run agreed test cases to check model requests, response formats and error handling, then review the results with the integration team.',
          fields: ['Test cases', 'Response validation']
        }
      ]
    }
  ]
}

export function getProcurementContent(locale: 'zh' | 'en'): ProcurementContent {
  return locale === 'zh' ? zhContent : enContent
}

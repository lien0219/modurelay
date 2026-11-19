import type { Activity } from '@/types'

type Translate = (key: string) => string
type ActivityIdentity = Pick<Activity, 'slug' | 'type' | 'title'>

const builtInCopy = {
  'recharge-lottery': {
    type: 'recharge_lottery',
    titleKey: 'activityCenter.lottery.title',
    titles: ['充值转盘抽奖', '累充转盘抽奖', '充值转盘', 'Recharge Wheel'],
  },
  'limited-time-benefit': {
    type: 'limited_time_benefit',
    titleKey: 'activityCenter.benefit.title',
    titles: ['限时福利', 'Limited-time Benefit'],
  },
} satisfies Record<string, { type: Activity['type']; titleKey: string; titles: string[] }>

/** Localize shipped defaults only; administrator-authored campaign content stays intact. */
export function getActivityDisplayTitle(activity: ActivityIdentity, t: Translate): string {
  const copy = builtInCopy[activity.slug as keyof typeof builtInCopy]
  return copy?.type === activity.type && copy.titles.includes(activity.title.trim())
    ? t(copy.titleKey)
    : activity.title
}

export function getActivityDisplayDescription(activity: Pick<Activity, 'slug' | 'type' | 'description'>, t: Translate): string {
  const description = activity.description?.trim() || ''
  if (activity.slug === 'limited-time-benefit' && activity.type === 'limited_time_benefit'
    && (!description || description === '在活动时间内领取限量余额福利')) {
    return t('activityCenter.benefit.defaultDescription')
  }
  return activity.description
}

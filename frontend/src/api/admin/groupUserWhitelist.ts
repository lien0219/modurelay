import type { AxiosRequestConfig } from 'axios'

import { apiClient } from '../client'

export interface GroupUserWhitelistUser {
  id: number
  email: string
  status: string
}

export interface GroupUserWhitelistConfig {
  group_id: number
  whitelist_enabled: boolean
  revision: number
  users: GroupUserWhitelistUser[]
}

export interface GroupUserWhitelistSummary {
  group_id: number
  whitelist_enabled: boolean
  member_count: number
}

export interface ReplaceGroupUserWhitelistRequest {
  whitelist_enabled: boolean
  revision: number
  user_ids: number[]
  emails?: string[]
}

type RequestOptions = Pick<AxiosRequestConfig, 'signal'>

export async function getGroupUserWhitelist(
  groupId: number,
  options: RequestOptions = {},
): Promise<GroupUserWhitelistConfig> {
  const { data } = await apiClient.get<GroupUserWhitelistConfig>(
    `/admin/groups/${groupId}/user-whitelist`,
    options,
  )
  return data
}

export async function getGroupUserWhitelistSummaries(
  groupIds: number[],
  options: RequestOptions = {},
): Promise<GroupUserWhitelistSummary[]> {
  if (groupIds.length === 0) return []
  const { data } = await apiClient.get<GroupUserWhitelistSummary[]>(
    '/admin/groups/user-whitelist-summary',
    {
      params: { group_ids: groupIds.join(',') },
      ...options,
    },
  )
  return data
}

export async function resolveGroupUserWhitelistEmails(
  groupId: number | undefined,
  emails: string[],
  options: RequestOptions = {},
): Promise<GroupUserWhitelistUser[]> {
  const { data } = await apiClient.post<GroupUserWhitelistUser[]>(
    `/admin/groups/${groupId ?? 0}/user-whitelist/resolve`,
    { emails },
    options,
  )
  return data
}

export async function replaceGroupUserWhitelist(
  groupId: number,
  request: ReplaceGroupUserWhitelistRequest,
  options: RequestOptions = {},
): Promise<GroupUserWhitelistConfig> {
  const { data } = await apiClient.put<GroupUserWhitelistConfig>(
    `/admin/groups/${groupId}/user-whitelist`,
    request,
    options,
  )
  return data
}

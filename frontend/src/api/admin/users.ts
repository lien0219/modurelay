/**
 * Admin Users API endpoints
 * Handles user management for administrators
 */

import { apiClient } from '../client'
import { listPlatformIds } from '@/constants/platformCatalog'
import type { AccountPlatform, AdminUser, UpdateUserRequest, PaginatedResponse, ApiKey } from '@/types'

export interface AdminBindAuthIdentityChannelRequest {
  channel: string
  channel_app_id: string
  channel_subject: string
  metadata?: Record<string, unknown> | null
}

export interface AdminBindAuthIdentityRequest {
  provider_type: string
  provider_key: string
  provider_subject: string
  issuer?: string | null
  metadata?: Record<string, unknown> | null
  channel?: AdminBindAuthIdentityChannelRequest
}

export interface AdminBoundAuthIdentityChannel {
  channel: string
  channel_app_id: string
  channel_subject: string
  metadata: Record<string, unknown> | null
  created_at: string
  updated_at: string
}

export interface AdminBoundAuthIdentity {
  user_id: number
  provider_type: string
  provider_key: string
  provider_subject: string
  verified_at?: string | null
  issuer?: string | null
  metadata: Record<string, unknown> | null
  created_at: string
  updated_at: string
  channel?: AdminBoundAuthIdentityChannel | null
}

export interface BatchUpdateUserLimitsRequest {
  user_ids: number[]
  all?: boolean
  concurrency?: number
  rpm_limit?: number
}

export interface BatchUpdateUserLimitsResponse {
  affected: number
}

/**
 * List all users with pagination
 * @param page - Page number (default: 1)
 * @param pageSize - Items per page (default: 20)
 * @param filters - Optional filters (status, role, search, attributes)
 * @param options - Optional request options (signal)
 * @returns Paginated list of users
 */
export async function list(
  page: number = 1,
  pageSize: number = 20,
  filters?: {
    status?: 'active' | 'disabled'
    role?: 'admin' | 'user'
    search?: string
    group_name?: string         // fuzzy filter by allowed group name
    api_key_group_id?: number   // filter users by the group their API keys are bound to
    attributes?: Record<number, string>  // attributeId -> value
    include_subscriptions?: boolean
    sort_by?: string
    sort_order?: 'asc' | 'desc'
  },
  options?: {
    signal?: AbortSignal
  }
): Promise<PaginatedResponse<AdminUser>> {
  // Build params with attribute filters in attr[id]=value format
  const params: Record<string, any> = {
    page,
    page_size: pageSize,
    status: filters?.status,
    role: filters?.role,
    search: filters?.search,
    group_name: filters?.group_name,
    api_key_group_id: filters?.api_key_group_id,
    include_subscriptions: filters?.include_subscriptions,
    sort_by: filters?.sort_by,
    sort_order: filters?.sort_order
  }

  // Add attribute filters as attr[id]=value
  if (filters?.attributes) {
    for (const [attrId, value] of Object.entries(filters.attributes)) {
      if (value) {
        params[`attr[${attrId}]`] = value
      }
    }
  }
  const { data } = await apiClient.get<PaginatedResponse<AdminUser>>('/admin/users', {
    params,
    signal: options?.signal
  })
  return data
}

/**
 * Get user by ID
 * @param id - User ID
 * @param includeDeleted - Whether to include soft-deleted users
 * @param signal - Optional cancellation for the account lookup
 * @returns User details
 */
export async function getById(id: number, includeDeleted = false, signal?: AbortSignal): Promise<AdminUser> {
  const url = includeDeleted ? `/admin/users/${id}?include_deleted=true` : `/admin/users/${id}`
  const { data } = await apiClient.get<AdminUser>(url, { signal })
  return data
}

/**
 * Create new user
 * @param userData - User data (email, password, etc.)
 * @returns Created user
 */
export async function create(userData: {
  email: string
  password: string
  username?: string
  notes?: string
  role?: 'admin' | 'user'
  balance?: number
  concurrency?: number
  rpm_limit?: number
  allowed_groups?: number[] | null
}): Promise<AdminUser> {
  const { data } = await apiClient.post<AdminUser>('/admin/users', userData)
  return data
}

/**
 * Update user
 * @param id - User ID
 * @param updates - Fields to update
 * @returns Updated user
 */
export async function update(id: number, updates: UpdateUserRequest): Promise<AdminUser> {
  const { data } = await apiClient.put<AdminUser>(`/admin/users/${id}`, updates)
  return data
}

/**
 * Delete user
 * @param id - User ID
 * @returns Success confirmation
 */
export async function deleteUser(id: number): Promise<{ message: string }> {
  const { data } = await apiClient.delete<{ message: string }>(`/admin/users/${id}`)
  return data
}

/**
 * Update user balance
 * @param id - User ID
 * @param balance - New balance
 * @param operation - Operation type ('set', 'add', 'subtract')
 * @param notes - Optional notes for the balance adjustment
 * @returns Updated user
 */
export async function updateBalance(
  id: number,
  balance: number,
  operation: 'set' | 'add' | 'subtract' = 'set',
  notes?: string
): Promise<AdminUser> {
  const { data } = await apiClient.post<AdminUser>(`/admin/users/${id}/balance`, {
    balance,
    operation,
    notes: notes || ''
  })
  return data
}

/**
 * Update user concurrency
 * @param id - User ID
 * @param concurrency - New concurrency limit
 * @returns Updated user
 */
export async function updateConcurrency(id: number, concurrency: number): Promise<AdminUser> {
  return update(id, { concurrency })
}

/** Overwrite concurrency and/or RPM limits for multiple users in one request. */
export async function batchUpdateLimits(
  request: BatchUpdateUserLimitsRequest
): Promise<BatchUpdateUserLimitsResponse> {
  const { data } = await apiClient.post<BatchUpdateUserLimitsResponse>(
    '/admin/users/batch-limits',
    request
  )
  return data
}

/** Active non-admin user whose inbox identity matches a blacklisted email. */
export interface BlacklistedEmailUser {
  id: number
  email: string
  username: string
}

/** Find active non-admin users whose email (or an alias of it) is in the given list. */
export async function findBlacklistedEmailUsers(
  emails: string[]
): Promise<{ items: BlacklistedEmailUser[]; total: number }> {
  const { data } = await apiClient.post<{ items: BlacklistedEmailUser[]; total: number }>(
    '/admin/users/blacklist-matches',
    { emails }
  )
  return data
}

/** Disable multiple users; admins and already-disabled users are skipped. */
export async function batchDisable(userIds: number[]): Promise<{ affected: number }> {
  const { data } = await apiClient.post<{ affected: number }>('/admin/users/batch-disable', {
    user_ids: userIds
  })
  return data
}

/**
 * Toggle user status
 * @param id - User ID
 * @param status - New status
 * @returns Updated user
 */
export async function toggleStatus(id: number, status: 'active' | 'disabled'): Promise<AdminUser> {
  return update(id, { status })
}

/**
 * Get user's API keys
 * @param id - User ID
 * @returns List of user's API keys
 */
export async function getUserApiKeys(id: number): Promise<PaginatedResponse<ApiKey>> {
  const { data } = await apiClient.get<PaginatedResponse<ApiKey>>(`/admin/users/${id}/api-keys`)
  return data
}

/**
 * Get user's usage statistics
 * @param id - User ID
 * @param period - Time period
 * @returns User usage statistics
 */
export async function getUserUsageStats(
  id: number,
  period: string = 'month'
): Promise<{
  total_requests: number
  total_cost: number
  total_tokens: number
}> {
  const { data } = await apiClient.get<{
    total_requests: number
    total_cost: number
    total_tokens: number
  }>(`/admin/users/${id}/usage`, {
    params: { period }
  })
  return data
}

/**
 * Balance history item returned from the API
 */
export interface BalanceHistoryItem {
  id: number
  code: string
  type: string
  value: number
  status: string
  used_by: number | null
  used_at: string | null
  created_at: string
  group_id: number | null
  validity_days: number
  notes: string
  user?: { id: number; email: string } | null
  group?: { id: number; name: string } | null
}

// Balance history response extends pagination with total_recharged summary
export interface BalanceHistoryResponse extends PaginatedResponse<BalanceHistoryItem> {
  total_recharged: number
  reservation_summary?: {
    mode: HoldMode
    balance: string
    reserved: string
    available: string
    count: number
    older_than_2h: number
    recent_usd?: string
    aged_usd?: string
    inconsistent?: boolean
  } | null
}

/**
 * Get user's balance/concurrency change history
 * @param id - User ID
 * @param page - Page number
 * @param pageSize - Items per page
 * @param type - Optional type filter (balance, affiliate_balance, activity_reward, admin_balance, concurrency, admin_concurrency, subscription)
 * @returns Paginated balance history with total_recharged
 */
export async function getUserBalanceHistory(
  id: number,
  page: number = 1,
  pageSize: number = 20,
  type?: string
): Promise<BalanceHistoryResponse> {
  const params: Record<string, any> = { page, page_size: pageSize }
  if (type) params.type = type
  const { data } = await apiClient.get<BalanceHistoryResponse>(
    `/admin/users/${id}/balance-history`,
    { params: { ...params, include_reservations: true } }
  )
  return data
}

/**
 * Replace user's exclusive group
 * @param userId - User ID
 * @param oldGroupId - Current group ID to replace
 * @param newGroupId - New group ID to replace with
 * @returns Number of migrated keys
 */
export async function replaceGroup(
  userId: number,
  oldGroupId: number,
  newGroupId: number
): Promise<{ migrated_keys: number }> {
  const { data } = await apiClient.post<{ migrated_keys: number }>(
    `/admin/users/${userId}/replace-group`,
    { old_group_id: oldGroupId, new_group_id: newGroupId }
  )
  return data
}

export async function bindUserAuthIdentity(
  userId: number,
  input: AdminBindAuthIdentityRequest
): Promise<AdminBoundAuthIdentity> {
  const { data } = await apiClient.post<AdminBoundAuthIdentity>(
    `/admin/users/${userId}/auth-identities`,
    input
  )
  return data
}

/**
 * Platform quota types
 */
// 与后端 AllowedQuotaPlatforms 同源：平台清单中的全部具体平台。
export function platformQuotaPlatforms(): PlatformQuotaPlatform[] {
  return listPlatformIds()
}
export type PlatformQuotaPlatform = AccountPlatform
export type PlatformQuotaWindow = 'daily' | 'weekly' | 'monthly'

export interface PlatformQuotaItem {
  platform: PlatformQuotaPlatform
  daily_limit_usd: number | null
  weekly_limit_usd: number | null
  monthly_limit_usd: number | null
  daily_usage_usd: number
  weekly_usage_usd: number
  monthly_usage_usd: number
  daily_window_start?: string | null
  weekly_window_start?: string | null
  monthly_window_start?: string | null
  daily_window_resets_at?: string | null
  weekly_window_resets_at?: string | null
  monthly_window_resets_at?: string | null
}

export interface PlatformQuotaUpdateItem {
  platform: PlatformQuotaPlatform
  daily_limit_usd: number | null
  weekly_limit_usd: number | null
  monthly_limit_usd: number | null
}

export interface PlatformQuotasResponse {
  platform_quotas: PlatformQuotaItem[]
}

/**
 * Get user's platform quotas
 */
export async function getPlatformQuotas(id: number): Promise<PlatformQuotasResponse> {
  const { data } = await apiClient.get<PlatformQuotasResponse>(
    `/admin/users/${id}/platform-quotas`
  )
  return data
}

/**
 * Replace user's platform quotas (全量替换)
 */
export async function updatePlatformQuotas(
  id: number,
  quotas: PlatformQuotaUpdateItem[]
): Promise<PlatformQuotasResponse> {
  const { data } = await apiClient.put<PlatformQuotasResponse>(
    `/admin/users/${id}/platform-quotas`,
    { quotas }
  )
  return data
}

/**
 * Reset a single (platform, window) usage immediately
 */
export async function resetPlatformQuotaWindow(
  id: number,
  platform: PlatformQuotaPlatform,
  window: PlatformQuotaWindow
): Promise<PlatformQuotasResponse> {
  const { data } = await apiClient.post<PlatformQuotasResponse>(
    `/admin/users/${id}/platform-quotas/reset`,
    { platform, window }
  )
  return data
}

export type HoldMode = 'postgres' | 'redis' | 'disabled'
export interface HoldAlert {
  user_id: number
  count: number
  amount: string
  available: string
  oldest: string | null
  aged_count: number
  inconsistent?: boolean
}
export interface HoldPatrol {
  marked_review?: number
  unresolved_day?: number
  late_charges_24h?: number
  conflicts?: number
  conflict_usd?: string
  elevated_users?: number
  critical_users?: number
  attention_users?: number[]
  sampled_at: number
  aged: number
  aged_usd: string
  oldest_seconds: number
  missing_proof: number
  missing_usd: string
  blocked_users: number
  pending: number
  oldest_pending: number
  repeated: number
}
export type HoldException = 'orphan' | 'zero_usage' | 'upstream_uncertain'
export interface BalanceHold {
  api_key_id?: number
  exception_kind?: HoldException
  exception_snapshot?: string
  diagnosis?: {
    reason?: string
    model?: string
    route?: string
    source?: string
    usage_cost?: string
    balance_cost?: string
    subscription_cost?: string
    intent_state?: string
    upstream_status?: number
    wire_status?: number
    barrier?: string
  }
  available?: string
  conflict_reason?: string
  review_snapshot?: string
  waiver_snapshot?: string
  provider_check?: string
  reservation_id: string
  gateway_request_id: string
  created_at?: string
  expires_at?: string
  amount_usd: string
  path: string
  status: number
  disposition: string
  reviewable: boolean
  error_id: number
  attempts: { account_id: string | null; request_id: string | null; status: string | null; provider_status?: string; provider_ref?: string }[] | null
}
export interface BalanceHoldApproval {
  snapshot: string
  gateway_request_id: string
  error_id: number
  amount_usd: string
  kind: 'confirmed_not_sent' | 'provider_confirmed_unbilled'
  reference: string
  confirm_drained: boolean
}

async function holdAlerts(page: number, scope: 'all' | 'aged' = 'aged', userId?: number) {
  return (await apiClient.get<{ items: HoldAlert[]; more: boolean; total_users?: number; batches_enabled?: boolean; patrol?: HoldPatrol }>(
    '/admin/users/balance-reservation-alerts', { params: { page, scope, user_id: userId } }
  )).data
}

async function holdDetails(userId: number, page: number, durable = false) {
  return (await apiClient.get<{ mode: HoldMode; items: BalanceHold[]; more: boolean; waiver_history?: boolean; waiver_id?: string }>(
    `/admin/users/${userId}/balance-reservations`, { params: { page, source: durable ? 'postgres' : undefined } }
  )).data
}

async function approveHold(userId: number, reservationId: string, approval: BalanceHoldApproval) {
  return (await apiClient.post<{ released: boolean; reservation_id: string }>(
    `/admin/users/${userId}/balance-reservations/${encodeURIComponent(reservationId)}/review`, approval
  )).data
}

export interface HoldCursor {
  user_id?: number
  before: string
  after_user_id: number
  after_reservation_id: string
}
export interface HoldBatchRow extends BalanceHold {
  user_id: number
  snapshot: string
  api_key_id: number
  reserved_total: string
  available: string
  reference?: string
}
export interface HoldScan {
  id: string
  items: HoldBatchRow[]
  next?: HoldCursor
}
export interface HoldBatchSummary {
  id: string
  digest: string
  created_at: string
  expires_at: string
  expired: boolean
  prepared_by: number
  applied_by?: number
  applied_at?: string
  count: number
  users: number
  amount_usd: string
  can_apply: boolean
}
export interface HoldBatch extends HoldBatchSummary {
  items: HoldBatchRow[]
}
export interface HoldBatchSelection {
  user_id: number
  reservation_id: string
  snapshot: string
  reference: string
}
export interface LateHoldCharge {
  type: 'late_charge'
  user_id: number
  reservation_id: string
  released_hold_usd: string
  source: 'automatic' | 'single' | 'batch' | 'platform_waiver'
  released_at: string
  detected_at: string
  billed_attempts: {
    account_id: string
    upstream_request_id: string
    evidence_ref: string
    imported_at: string
  }[]
}
const holdBatchPath = '/admin/users/balance-reservation-batches'
async function scanHoldBatch(cursor?: HoldCursor | { user_id: number }) {
  return (await apiClient.get<HoldScan>(`${holdBatchPath}/scan`, { params: cursor })).data
}
async function listLateHoldCharges(page: number) {
  return (await apiClient.get<{ items: LateHoldCharge[]; more: boolean }>(`${holdBatchPath}/late`, { params: { page } })).data
}
async function listHoldBatches(page: number) {
  return (await apiClient.get<{ items: HoldBatchSummary[]; more: boolean }>(holdBatchPath, { params: { page } })).data
}
async function getHoldBatch(id: string) {
  return (await apiClient.get<HoldBatch>(`${holdBatchPath}/${encodeURIComponent(id)}`)).data
}
async function prepareHoldBatch(body: { id: string; items: HoldBatchSelection[]; verified: boolean }) {
  return (await apiClient.post<HoldBatch>(`${holdBatchPath}/prepare`, body)).data
}
async function applyHoldBatch(id: string, body: { digest: string; verified: boolean; confirm_drained: boolean }) {
  return (await apiClient.post<HoldBatch>(`${holdBatchPath}/${encodeURIComponent(id)}/apply`, body)).data
}

export type WaiverReason = 'upstream_failure' | 'no_statement' | 'legacy_holds' | 'goodwill'
export interface HoldWaiverRequest {
  exception_kind?: HoldException
  risk_reference?: string
  accept_unverified?: boolean
  id: string
  reason: WaiverReason
  expected_usd: string
  confirm_drained: boolean
  accept_cost: boolean
  items: { reservation_id: string; error_id: number; snapshot: string }[]
}
export interface HoldWaiverReceipt {
  risk_reference?: string
  id: string
  user_id: number
  actor_id: number
  reason: WaiverReason
  amount_usd: string
  reservation_ids: string[]
  created_at: string
}
async function waiveBalanceHolds(userId: number, body: HoldWaiverRequest) {
  return (await apiClient.post<HoldWaiverReceipt>(`/admin/users/${userId}/balance-waivers`, body)).data
}
async function listHoldWaivers(userId: number, page: number) {
  return (await apiClient.get<{ items: HoldWaiverReceipt[]; more: boolean }>(`/admin/users/${userId}/balance-waivers`, { params: { page } })).data
}

export const usersAPI = {
  waiveBalanceHolds,
  listHoldWaivers,
  scanHoldBatch,
  listHoldBatches,
  listLateHoldCharges,
  getHoldBatch,
  prepareHoldBatch,
  applyHoldBatch,
  holdAlerts,
  holdDetails,
  approveHold,
  list,
  getById,
  create,
  update,
  delete: deleteUser,
  updateBalance,
  updateConcurrency,
  batchUpdateLimits,
  findBlacklistedEmailUsers,
  batchDisable,
  toggleStatus,
  getUserApiKeys,
  getUserUsageStats,
  getUserBalanceHistory,
  replaceGroup,
  bindUserAuthIdentity,
  getPlatformQuotas,
  updatePlatformQuotas,
  resetPlatformQuotaWindow,
}

export default usersAPI

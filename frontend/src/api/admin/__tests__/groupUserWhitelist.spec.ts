import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post, put } = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
}))

vi.mock('@/api/client', () => ({
  apiClient: { get, post, put },
}))

import {
  getGroupUserWhitelist,
  getGroupUserWhitelistSummaries,
  replaceGroupUserWhitelist,
  resolveGroupUserWhitelistEmails,
} from '../groupUserWhitelist'

describe('group user whitelist API', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
  })

  it('uses the dedicated admin contracts and forwards abort signals', async () => {
    const signal = new AbortController().signal
    get
      .mockResolvedValueOnce({ data: { group_id: 7, whitelist_enabled: false, revision: 0, users: [] } })
      .mockResolvedValueOnce({ data: [{ group_id: 7, whitelist_enabled: true, member_count: 2 }] })
    post.mockResolvedValue({ data: [{ id: 11, email: 'one@example.com', status: 'active' }] })
    put.mockResolvedValue({ data: { group_id: 7, whitelist_enabled: true, revision: 2, users: [] } })

    await getGroupUserWhitelist(7, { signal })
    await getGroupUserWhitelistSummaries([7, 9], { signal })
    await resolveGroupUserWhitelistEmails(7, ['one@example.com'], { signal })
    await replaceGroupUserWhitelist(
      7,
      { whitelist_enabled: true, revision: 1, user_ids: [11] },
      { signal },
    )

    expect(get).toHaveBeenNthCalledWith(1, '/admin/groups/7/user-whitelist', { signal })
    expect(get).toHaveBeenNthCalledWith(2, '/admin/groups/user-whitelist-summary', {
      params: { group_ids: '7,9' },
      signal,
    })
    expect(post).toHaveBeenCalledWith(
      '/admin/groups/7/user-whitelist/resolve',
      { emails: ['one@example.com'] },
      { signal },
    )
    expect(put).toHaveBeenCalledWith(
      '/admin/groups/7/user-whitelist',
      { whitelist_enabled: true, revision: 1, user_ids: [11] },
      { signal },
    )
  })

  it('does not request summaries for an empty group list', async () => {
    await expect(getGroupUserWhitelistSummaries([])).resolves.toEqual([])
    expect(get).not.toHaveBeenCalled()
  })

  it('previews new group emails without creating a persisted group', async () => {
    post.mockResolvedValue({ data: [{ id: 11, email: 'one@example.com', status: 'active' }] })
    await resolveGroupUserWhitelistEmails(undefined, ['one@example.com'])
    expect(post).toHaveBeenCalledWith('/admin/groups/0/user-whitelist/resolve', { emails: ['one@example.com'] }, {})
    expect(put).not.toHaveBeenCalled()
  })
})

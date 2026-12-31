import { beforeEach, describe, expect, it, vi } from 'vitest'
import { create } from '../keys'

const { post } = vi.hoisted(() => ({ post: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { post } }))

describe('API key fallback group payload', () => {
  beforeEach(() => {
    post.mockReset()
    post.mockResolvedValue({ data: { id: 1, fallback_group_ids: [8, 9] } })
  })

  it('preserves the user-defined fallback order in the create payload', async () => {
    await create('routed key', 7, undefined, undefined, undefined, undefined, undefined, undefined, [8, 9])

    expect(post).toHaveBeenCalledWith('/keys', {
      name: 'routed key',
      group_id: 7,
      fallback_group_ids: [8, 9],
    })
  })

  it('omits the optional fallback field when no fallback is configured', async () => {
    await create('single group key', 7)

    expect(post).toHaveBeenCalledWith('/keys', {
      name: 'single group key',
      group_id: 7,
    })
  })
})

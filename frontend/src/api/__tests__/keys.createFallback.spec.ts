import { beforeEach, describe, expect, it, vi } from 'vitest'
import { create, getRouteCoverage } from '../keys'

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { get, post } }))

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

  it('only queries saved coverage by ID and public model, without a generation request', async () => {
    const signal = new AbortController().signal
    const data = { model: 'text/v2-2026-01-01', groups: [] }
    get.mockResolvedValueOnce({ data })

    expect(await getRouteCoverage(12, data.model, signal)).toEqual(data)
    expect(get).toHaveBeenCalledWith('/keys/12/route-coverage', { params: { model: data.model }, signal })
    expect(post).not.toHaveBeenCalled()
  })
})

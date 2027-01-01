import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { AdminUsageLog } from '@/types'
import UsageRouteAudit from '../UsageRouteAudit.vue'

const { listSystemLogs, settings } = vi.hoisted(() => ({
  listSystemLogs: vi.fn(), settings: { opsMonitoringEnabled: true }
}))
vi.mock('@/api/admin/ops', () => ({ listSystemLogs }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => settings }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const mountAudit = (request_id: string) => mount(UsageRouteAudit, {
  props: { row: {
    request_id, api_key_id: 7, created_at: '2026-01-02T00:00:00Z', group_id: 6, actual_cost: 0.02,
  } as AdminUsageLog },
  global: { stubs: { BaseDialog: { template: '<div role="dialog"><slot /></div>' } } }
})

describe('admin usage route audit', () => {
  beforeEach(() => {
    listSystemLogs.mockReset()
    settings.opsMonitoringEnabled = true
  })

  it('does not guess correlations from an upstream ID or query disabled monitoring', () => {
    expect(mountAudit('upstream-1').find('button').exists()).toBe(false)
    settings.opsMonitoringEnabled = false
    expect(mountAudit('local:abc').find('button').exists()).toBe(false)
    expect(listSystemLogs).not.toHaveBeenCalled()
  })

  it('requests the matching API key and client ID only on click, showing allowed events oldest first', async () => {
    const event = {
      component: 'audit.smart_route', message: 'gateway.smart_route.attempt', api_key_id: 7,
      client_request_id: 'abc', account_id: 21,
      extra: { group_id: 4, attempt: 1, decision: 'account_failover', upstream_status: 502, raw: 'private' }
    }
    listSystemLogs.mockResolvedValue({ items: [
      { ...event, id: 4, api_key_id: 8 }, { ...event, id: 3, client_request_id: 'other' },
      { ...event, id: 2, message: 'gateway.smart_route.group', extra: { group_id: 6, decision: 'served' } },
      { ...event, id: 1 },
    ] })
    const wrapper = mountAudit('client:abc')
    expect(listSystemLogs).not.toHaveBeenCalled()
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(listSystemLogs).toHaveBeenCalledWith(expect.objectContaining({
      api_key_id: 7, component: 'audit.smart_route', client_request_id: 'abc',
      start_time: expect.any(String), end_time: expect.any(String),
    }))
    const events = wrapper.findAll('li')
    expect(events).toHaveLength(2)
    expect(events[0].text()).toContain('502')
    expect(events[0].text()).toContain('#21')
    expect(events[1].text()).toContain('#6')
    expect(wrapper.text()).not.toContain('private')
  })

  it('uses request_id for local IDs, and distinguishes missing logs from load failures', async () => {
    listSystemLogs.mockResolvedValueOnce({ items: [] }).mockRejectedValueOnce(new Error('private'))
    const empty = mountAudit('local:abc')
    await empty.get('button').trigger('click')
    await flushPromises()
    expect(listSystemLogs).toHaveBeenCalledWith(expect.objectContaining({ request_id: 'abc' }))
    expect(empty.text()).toContain('admin.usage.routeAudit.empty')
    const failed = mountAudit('local:abc')
    await failed.get('button').trigger('click')
    await flushPromises()
    expect(failed.text()).toContain('admin.usage.routeAudit.failed')
    expect(failed.text()).not.toContain('private')
  })
})

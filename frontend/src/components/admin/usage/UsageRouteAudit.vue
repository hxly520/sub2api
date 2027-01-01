<template>
  <button
    v-if="settings.opsMonitoringEnabled && correlation"
    type="button"
    class="mt-1 block text-xs text-primary-600 hover:underline dark:text-primary-400"
    @click="open"
  >{{ t('admin.usage.routeAudit.title') }}</button>
  <BaseDialog v-if="visible" :show="true" :title="t('admin.usage.routeAudit.title')" @close="visible = false">
    <div class="space-y-3 text-sm text-gray-700 dark:text-gray-200">
      <div class="space-y-1 text-xs">
        <p class="break-all font-mono">{{ row.request_id }}</p>
        <p>{{ t('admin.usage.group') }}: {{ row.group?.name || row.group_id || '—' }} · {{ t('usage.userBilled') }}: ${{ row.actual_cost }}</p>
      </div>
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <p v-else-if="failed" role="alert">{{ t('admin.usage.routeAudit.failed') }}</p>
      <p v-else-if="!events.length">{{ t('admin.usage.routeAudit.empty') }}</p>
      <template v-else>
        <ol class="divide-y divide-gray-100 dark:divide-dark-700">
          <li v-for="event in events" :key="event.id" class="space-y-1 py-2">
            <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1 font-medium">
              <span v-if="event.attempt">{{ t('admin.usage.routeAudit.attempt') }} #{{ event.attempt }}</span>
              <span v-if="event.group">{{ t('admin.usage.group') }} #{{ event.group }}</span>
              <span v-if="event.account">{{ t('admin.usage.account') }} #{{ event.account }}</span>
            </div>
            <div class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-gray-500 dark:text-gray-400">
              <span>{{ t('admin.usage.routeAudit.' + event.decision) }}</span>
              <span v-if="event.status">{{ event.attempt ? t('usage.upstream') : t('common.status') }}: {{ event.status }}</span>
              <span v-if="event.elapsed !== null">{{ event.elapsed }} ms</span>
              <span v-if="event.committed">{{ t('admin.usage.routeAudit.committed') }}</span>
              <span v-if="event.exhausted">{{ t('admin.usage.routeAudit.exhausted') }}</span>
              <span v-if="event.submitted">{{ t('admin.usage.routeAudit.submitted') }}</span>
            </div>
          </li>
        </ol>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.usage.routeAudit.hint') }}</p>
      </template>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listSystemLogs, type OpsSystemLog } from '@/api/admin/ops'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import type { AdminUsageLog } from '@/types'

const props = defineProps<{ row: AdminUsageLog }>()
const settings = useAdminSettingsStore()
const { t } = useI18n()
const visible = ref(false)
const loading = ref(false)
const failed = ref(false)
const events = ref<ReturnType<typeof toEvent>[]>([])

// Only these billing ID namespaces map directly to Ops correlation fields.
const correlation = computed(() => /^(client|local):(.+)$/.exec(props.row.request_id))

function toEvent(log: OpsSystemLog) {
  const fields = log.extra ?? {}
  const attempt = log.message === 'gateway.smart_route.attempt'
  const decisions = ['completed', 'client_gone', 'partial_or_committed', 'account_failover', 'terminal',
    'budget_exhausted', 'try_next_group', 'stopped', 'served']
  const number = (v: unknown) => typeof v === 'number' && Number.isSafeInteger(v) && v >= 0 ? v : null
  return {
    id: log.id,
    attempt: attempt ? number(fields.attempt) : null,
    group: number(fields.group_id),
    account: attempt ? number(log.account_id) : null,
    status: number(attempt ? fields.upstream_status : fields.status),
    elapsed: number(fields.elapsed_ms),
    decision: decisions.includes(fields.decision) ? fields.decision : 'unknown',
    committed: fields.committed === true,
    exhausted: fields.pool_exhausted === true,
    submitted: fields.usage_submitted === true
  }
}

async function open() {
  if (!correlation.value || loading.value) return
  const [, namespace, id] = correlation.value
  const field = namespace === 'client' ? 'client_request_id' : 'request_id'
  const row = props.row
  const created = Date.parse(row.created_at)
  const windowMs = 60 * 60 * 1000
  visible.value = true
  loading.value = true
  failed.value = false
  events.value = []
  try {
    const { items } = await listSystemLogs({
      component: 'audit.smart_route', api_key_id: row.api_key_id, [field]: id,
      start_time: new Date(created - windowMs).toISOString(),
      end_time: new Date(created + windowMs).toISOString(),
      page_size: 100
    })
    // Ops returns newest first. Do not render arbitrary log payloads or unrelated requests.
    events.value = items.filter((log) => log.component === 'audit.smart_route' &&
      log.api_key_id === row.api_key_id && log[field] === id &&
      (log.message === 'gateway.smart_route.attempt' || log.message === 'gateway.smart_route.group')
    ).reverse().map(toEvent)
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
</script>

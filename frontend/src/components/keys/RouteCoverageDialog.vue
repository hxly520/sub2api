<template>
  <BaseDialog :show="true" :title="t('keys.coverage.title')" @close="emit('close')">
    <div class="space-y-4">
      <div class="space-y-1">
        <p class="break-words text-sm font-medium text-gray-900 dark:text-white">{{ keyName }}</p>
        <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('keys.coverage.hint') }}</p>
      </div>
      <form id="route-coverage-form" @submit.prevent="check">
        <label for="route-model" class="input-label">{{ t('keys.coverage.model') }}</label>
        <div class="flex items-center gap-2">
          <input
            id="route-model"
            v-model="model"
            type="text"
            required
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
            :disabled="loading"
            :placeholder="t('keys.coverage.placeholder')"
            class="input min-w-0 flex-1"
          />
          <button type="submit" class="btn btn-primary shrink-0" :disabled="loading || !model.trim() || tooLong">
            <Icon :name="loading ? 'refresh' : 'search'" size="sm" class="mr-1.5" :class="{ 'animate-spin': loading }" />
            {{ loading ? t('common.loading') : t('keys.coverage.check') }}
          </button>
        </div>
        <p v-if="tooLong || failed" role="alert" class="mt-1.5 text-xs text-red-600 dark:text-red-400">
          {{ tooLong ? t('keys.coverage.tooLong') : t('keys.coverage.failed') }}
        </p>
      </form>

      <div aria-live="polite" :aria-busy="loading">
        <ol v-if="result?.groups.length" class="divide-y divide-gray-100 border-y border-gray-100 dark:divide-dark-700 dark:border-dark-700">
          <li v-for="(group, index) in result.groups" :key="group.group_id" class="space-y-1.5 py-3">
            <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-sm">
              <span class="font-medium text-gray-900 [overflow-wrap:anywhere] dark:text-white">
                <span class="mr-1.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ index === 0 ? t('keys.routePrimary') : t('keys.routeFallback', { index }) }}
                </span>
                {{ groupName(group.group_id) }}
              </span>
              <span class="text-xs" :class="group.available ? 'text-emerald-700 dark:text-emerald-400' : 'text-amber-700 dark:text-amber-300'">
                {{ reasonLabel(group.reason) }}
              </span>
            </div>
            <div class="flex flex-wrap gap-x-3 gap-y-1 text-xs tabular-nums text-gray-500 dark:text-gray-400">
              <span>{{ t('keys.coverage.matches', { count: group.matched_accounts }) }}</span>
              <span v-if="group.platform">{{ platformLabel(group.platform) }}</span>
              <span v-if="group.rate_multiplier > 0">{{ group.rate_multiplier }}×</span>
            </div>
          </li>
        </ol>
        <p v-else-if="result" class="text-sm text-gray-500 dark:text-gray-400">{{ t('keys.noGroup') }}</p>
      </div>
      <p v-if="result" class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('keys.routeBilling') }}</p>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { keysAPI } from '@/api'
import type { RouteCoverage } from '@/api/keys'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { platformLabel } from '@/utils/platformColors'

const props = defineProps<{
  keyId: number
  keyName: string
  groupName: (id: number) => string
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const model = ref('')
const tooLong = computed(() => new TextEncoder().encode(model.value.trim()).length > 512)
const loading = ref(false)
const failed = ref(false)
const result = ref<RouteCoverage | null>(null)
const controller = new AbortController()

// Only display known public statuses. Never echo a diagnostic returned by the server.
function reasonLabel(reason: string) {
  switch (reason) {
    case 'ok': return t('keys.coverage.reason.ok')
    case 'unavailable': return t('keys.coverage.reason.unavailable')
    case 'not_allowed': return t('keys.coverage.reason.not_allowed')
    case 'unsupported': return t('keys.coverage.reason.unsupported')
    case 'no_match': return t('keys.coverage.reason.no_match')
    default: return t('keys.coverage.reason.unknown')
  }
}

function reset() {
  failed.value = false
  result.value = null
}

async function check() {
  const name = model.value.trim()
  if (loading.value || !name || tooLong.value) return
  reset()
  loading.value = true
  try {
    result.value = await keysAPI.getRouteCoverage(props.keyId, name, controller.signal)
  } catch {
    failed.value = !controller.signal.aborted
  } finally {
    loading.value = false
  }
}

watch(model, reset)
onBeforeUnmount(() => controller.abort())
</script>

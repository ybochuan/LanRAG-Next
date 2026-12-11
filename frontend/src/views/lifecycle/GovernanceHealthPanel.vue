<template>
  <section class="governance-health" :aria-labelledby="titleId">
    <header class="health-heading">
      <div>
        <h2 :id="titleId">{{ $t('workbench.workspace.governanceHealth') }}</h2>
        <p class="health-subtitle">{{ $t('workbench.workspace.governanceHealthSubtitle') }}</p>
      </div>
      <div class="health-actions">
        <t-button variant="outline" :loading="loading" @click="load">{{ $t('workbench.common.refresh') }}</t-button>
        <t-button v-if="canWrite" theme="primary" :loading="retrying" :disabled="!canRetry" @click="retry">{{ $t('workbench.workspace.retryBlocked') }}</t-button>
      </div>
    </header>

    <t-alert v-if="error" theme="error" role="alert">{{ error }}</t-alert>
    <t-alert v-if="notice" theme="success" role="status">{{ notice }}</t-alert>
    <p v-if="loading && !health" class="health-loading" role="status"><t-loading size="small" :loading="true" /> {{ $t('workbench.workspace.governanceHealthLoading') }}</p>
    <t-empty v-else-if="!health && !error" :description="$t('workbench.workspace.governanceHealthEmpty')" />

    <div v-if="health" class="health-scope" role="group" :aria-label="$t('workbench.workspace.healthScope')">
      <span class="health-scope-label">{{ $t('workbench.workspace.healthScope') }}</span>
      <t-tag variant="outline">{{ health.knowledge_base_id }}</t-tag>
      <t-tag :theme="health.outbox.blocked > 0 ? 'warning' : 'success'" variant="light">
        {{ $t('workbench.workspace.outboxBlocked') }} {{ health.outbox.blocked }}
      </t-tag>
      <span class="health-scope-hint">{{ $t('workbench.workspace.healthScopeHint') }}</span>
    </div>

    <div v-if="health" class="health-grid">
      <t-card v-if="health.reconciliation" :bordered="true" :title="$t('workbench.workspace.reconcileTitle')">
        <div class="health-tag-row">
          <t-tag :theme="health.reconciliation.state === 'observed' ? 'success' : 'warning'" variant="light">{{ $t(reconciliationLabel) }}</t-tag>
        </div>
        <p v-if="reconciliationPhase" class="health-hint">{{ $t(reconciliationPhase) }}</p>
        <p v-if="health.reconciliation.last_success_at" class="health-hint">{{ $t('workbench.workspace.reconcileLastSuccess') }}: {{ formatTime(health.reconciliation.last_success_at) }}</p>
        <p v-if="health.reconciliation.next_retry_at" class="health-hint">{{ $t('workbench.workspace.reconcileNextRetry') }}: {{ formatTime(health.reconciliation.next_retry_at) }}</p>
        <p class="health-hint">{{ $t('workbench.workspace.reconcileHint') }}</p>
      </t-card>

      <t-card :bordered="true" :title="$t('workbench.workspace.tagHealthTitle')">
        <div class="health-tag-row">
          <t-tag :theme="health.tags.ready ? 'success' : 'warning'" variant="light">{{ health.tags.ready ? $t('workbench.workspace.tagsReady') : $t('workbench.workspace.tagsMissing') }}</t-tag>
        </div>
        <t-alert v-if="health.tags.error" theme="warning" class="health-inline-alert">{{ $t('workbench.workspace.tagCatalogError') }}</t-alert>
        <p v-else-if="!health.tags.missing.length" class="health-hint">{{ $t('workbench.workspace.tagsAllConfigured') }}</p>
        <template v-else>
          <p class="health-hint">{{ $t('workbench.workspace.tagsMissingHint') }}</p>
          <div class="health-tag-row">
            <t-tag v-for="tag in health.tags.missing" :key="tag" :title="tagDisplayTitle(tag, t)" theme="warning" variant="light">{{ tagDisplayName(tag, t) }}</t-tag>
          </div>
        </template>
      </t-card>

      <t-card :bordered="true" :title="$t('workbench.workspace.outboxHealthTitle')">
        <div class="health-metrics">
          <div v-for="metric in metrics" :key="metric.key" class="health-metric">
            <span class="health-metric-label">{{ $t(metric.labelKey) }}</span>
            <strong class="health-metric-value" :class="{ 'health-metric-value--alert': metric.alert }">{{ metric.value }}</strong>
          </div>
        </div>
        <p v-if="health.outbox.blocked > 0" class="health-hint">{{ $t('workbench.workspace.outboxBlockedDocuments', { n: health.outbox.blocked_documents }) }}</p>
        <p v-if="canWrite && health.outbox.blocked > 0 && !health.tags.ready" class="health-hint">{{ $t('knowledgeBase.tagGovernanceRetryAfterReady') }}</p>
        <p class="health-hint">{{ $t('workbench.workspace.outboxOldestPending') }}: {{ health.outbox.oldest_pending_seconds }}s</p>
      </t-card>

      <t-card :bordered="true" :title="$t('workbench.workspace.tagFailuresTitle')">
        <p class="health-hint">{{ $t('workbench.workspace.tagFailuresTotal', { n: health.tag_failures.total }) }}</p>
        <p v-if="!health.tag_failures.last_reason" class="health-hint">{{ $t('workbench.workspace.tagFailuresNone') }}</p>
        <template v-else>
          <p class="health-reason">{{ health.tag_failures.last_reason }}</p>
          <p v-if="lastOccurred" class="health-hint">{{ $t('workbench.workspace.tagFailuresLastAt', { at: lastOccurred }) }}</p>
        </template>
      </t-card>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/lifecycle'
import { confirmAction } from '@/utils/confirm'
import { tagDisplayName, tagDisplayTitle } from '@/utils/tagDisplay'
import { errorMessage } from './model'

const props = defineProps<{ scope: string; canWrite?: boolean }>()
const emit = defineEmits<{ snapshot: [scope: string, health?: api.GovernanceHealth] }>()
const { t, locale } = useI18n()
const titleId = 'governance-health-title'
const health = ref<api.GovernanceHealth>()
const loading = ref(false)
const retrying = ref(false)
const error = ref('')
const notice = ref('')
let fence = 0
let scopeVersion = 0
const canRetry = computed(() => props.canWrite && !loading.value && !error.value &&
  health.value?.knowledge_base_id === props.scope && health.value.tags.ready === true && !health.value.tags.error && health.value.outbox.blocked > 0)

const metrics = computed(() => health.value ? [
  { key: 'pending', labelKey: 'workbench.workspace.outboxPending', value: health.value.outbox.pending, alert: false },
  { key: 'processing', labelKey: 'workbench.workspace.outboxProcessing', value: health.value.outbox.processing, alert: false },
  { key: 'blocked', labelKey: 'workbench.workspace.outboxBlocked', value: health.value.outbox.blocked, alert: health.value.outbox.blocked > 0 },
  { key: 'dead', labelKey: 'workbench.workspace.outboxDead', value: health.value.outbox.dead, alert: health.value.outbox.dead > 0 },
] : [])

const reconciliationLabels = {
  waiting: 'workbench.workspace.reconcileWaiting',
  observed: 'workbench.workspace.reconcileObserved',
  retrying: 'workbench.workspace.reconcileRetrying',
  core_waiting: 'workbench.workspace.reconcileCoreWaiting',
} as const
const reconciliationPhases = {
  core: 'workbench.workspace.reconcileCore',
  listing: 'workbench.workspace.reconcileListing',
  observing: 'workbench.workspace.reconcileObserving',
} as const
const reconciliationLabel = computed(() => reconciliationLabels[health.value?.reconciliation?.state ?? 'waiting'] ?? reconciliationLabels.waiting)
const reconciliationPhase = computed(() => {
  const phase = health.value?.reconciliation?.phase
  return phase ? reconciliationPhases[phase] ?? '' : ''
})

function formatTime(value?: string) {
  if (!value) return ''
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? value : parsed.toLocaleString(locale.value)
}
const lastOccurred = computed(() => formatTime(health.value?.tag_failures.last_occurred_at))

async function load() {
  const token = ++fence
  const scope = props.scope
  emit('snapshot', scope)
  if (!scope) { health.value = undefined; error.value = ''; loading.value = false; return }
  loading.value = true
  error.value = ''
  try {
    const value = await api.governanceHealth(scope)
    if (token !== fence) return
    if (!scope || value.knowledge_base_id !== scope) throw new Error(t('workbench.lifecycle.scopeUnavailable'))
    health.value = value
    emit('snapshot', scope, value)
  } catch (cause) {
    if (token === fence) {
      health.value = undefined
      error.value = errorMessage(cause, t)
    }
  } finally {
    if (token === fence) loading.value = false
  }
}

async function retry() {
  if (!canRetry.value || retrying.value) return
  const version = scopeVersion
  const scope = props.scope
  retrying.value = true
  try {
    const confirmed = await confirmAction({
      title: t('workbench.workspace.retryBlocked'),
      body: t('knowledgeBase.tagGovernanceRetryConfirm', { count: health.value?.outbox.blocked ?? 0 }),
      confirmText: t('common.confirm'),
      cancelText: t('common.cancel'),
    })
    if (!confirmed || version !== scopeVersion || !canRetry.value) return
    error.value = ''
    notice.value = ''
    const result = await api.retryBlocked(scope)
    if (version !== scopeVersion) return
    notice.value = t('workbench.workspace.retryBlockedDone', { n: result.retried })
    await load()
  } catch (cause) {
    if (version === scopeVersion) error.value = errorMessage(cause, t)
  } finally {
    if (version === scopeVersion) retrying.value = false
  }
}

watch(() => props.scope, () => {
  scopeVersion++
  retrying.value = false
  health.value = undefined
  notice.value = ''
  void load()
}, { immediate: true, flush: 'sync' })
</script>

<style scoped>
.governance-health { display: flex; flex-direction: column; gap: 16px; }
.health-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; flex-wrap: wrap; }
.health-heading h2 { margin: 0; font-size: var(--td-font-size-title-medium); color: var(--td-text-color-primary); }
.health-subtitle { margin: 4px 0 0; color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-small); }
.health-actions { display: flex; gap: 8px; flex-wrap: wrap; }
.health-loading { display: flex; align-items: center; gap: 8px; color: var(--td-text-color-secondary); }
.health-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: 16px; }
.health-tag-row { display: flex; flex-wrap: wrap; gap: 6px; }
.health-scope { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 8px 12px; background: var(--td-bg-color-secondarycontainer); border-radius: var(--td-radius-medium); }
.health-scope-label { font-size: var(--td-font-size-body-small); color: var(--td-text-color-secondary); }
.health-scope-hint { margin-left: auto; font-size: var(--td-font-size-body-small); color: var(--td-text-color-secondary); }
.health-inline-alert { margin-top: 8px; }
.health-hint { margin: 8px 0 0; color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-small); line-height: 1.6; }
.health-reason { margin: 8px 0 0; color: var(--td-text-color-primary); font-size: var(--td-font-size-body-small); overflow-wrap: anywhere; }
.health-metrics { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.health-metric { display: flex; flex-direction: column; gap: 4px; }
.health-metric-label { color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-small); }
.health-metric-value { font-size: var(--td-font-size-title-large); color: var(--td-text-color-primary); }
.health-metric-value--alert { color: var(--td-error-color); }
</style>

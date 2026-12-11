<template>
  <section class="revision-attachment-comparison">
    <t-button variant="outline" size="small" :loading="loading" :disabled="disabled || loading" :aria-expanded="open" :aria-controls="panel" @click="toggle">
      {{ $t('workbench.revisionAttachments.open') }}
    </t-button>
    <div :id="panel" v-show="open">
      <t-alert v-if="failed" theme="warning" role="status">{{ $t('workbench.revisionAttachments.unavailable') }}</t-alert>
      <template v-else-if="comparison">
        <t-alert :theme="comparison.complete ? 'info' : 'warning'" role="status">
          {{ $t(comparison.complete ? 'workbench.revisionAttachments.readOnly' : 'workbench.revisionAttachments.incomplete') }}
        </t-alert>
        <t-empty v-if="comparison.complete && !comparison.changes.length" :description="$t('workbench.revisionAttachments.empty')" />
        <ul v-if="comparison.changes.length">
          <li v-for="(change, index) in comparison.changes" :key="index">
            <t-tag size="small" variant="light" :theme="['review_removed', 'unverified', 'replacement_candidate'].includes(change.status) ? 'warning' : 'default'">
              {{ $t(labels[change.status]) }}
            </t-tag>
            <span>{{ [change.previous, change.next !== change.previous ? change.next : ''].filter(Boolean).join(' → ') }}</span>
          </li>
        </ul>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, useId } from 'vue'
import { revisionAttachmentComparison, type RevisionAttachmentComparison, type RevisionAttachmentStatus } from '@/api/business'

const props = defineProps<{ kb: string; revisionId: string; disabled?: boolean }>()
const panel = useId()
const open = ref(false), loading = ref(false), failed = ref(false)
const comparison = ref<RevisionAttachmentComparison>()
let disposed = false
const labels: Record<RevisionAttachmentStatus, string> = {
  retained: 'workbench.revisionAttachments.retained',
  replacement_candidate: 'workbench.revisionAttachments.replacement',
  added: 'workbench.revisionAttachments.added',
  review_removed: 'workbench.revisionAttachments.reviewRemoved',
  unverified: 'workbench.revisionAttachments.unverified',
  manual: 'workbench.revisionAttachments.manual',
  shared_template: 'workbench.revisionAttachments.template',
}
onBeforeUnmount(() => { disposed = true })
async function toggle() {
  if (props.disabled || loading.value) return
  open.value = !open.value
  if (!open.value) return
  loading.value = true
  failed.value = false
  comparison.value = undefined
  try {
    const result = await revisionAttachmentComparison(props.kb, props.revisionId)
    if (!disposed) comparison.value = result
  } catch {
    if (!disposed) failed.value = true
  } finally {
    if (!disposed) loading.value = false
  }
}
</script>

<style scoped>
.revision-attachment-comparison { display: grid; justify-items: start; gap: 8px; margin-block: 12px; }
.revision-attachment-comparison > div { min-width: 0; width: 100%; }
.revision-attachment-comparison ul { display: grid; gap: 8px; list-style: none; padding-inline-start: 0; }
.revision-attachment-comparison li { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; overflow-wrap: anywhere; }
</style>

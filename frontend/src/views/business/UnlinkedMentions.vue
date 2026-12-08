<template>
  <t-card :bordered="true" size="small" class="mentions">
    <t-button variant="text" :aria-expanded="expanded" :aria-controls="panelID" :disabled="disabled" @click="toggle">
      <template #icon><t-icon :name="expanded ? 'chevron-down' : 'chevron-right'" /></template>
      {{ t('workbench.unlinkedMentions.title') }}
    </t-button>
    <section v-if="expanded" :id="panelID" :aria-label="t('workbench.unlinkedMentions.title')" class="mention-body">
      <t-loading v-if="loading" size="small" :text="t('workbench.unlinkedMentions.loading')" />
      <t-alert v-else-if="failed" theme="warning">
        {{ t('workbench.unlinkedMentions.incomplete') }}
        <t-button variant="text" size="small" :disabled="disabled" @click="load(page)">{{ t('workbench.tasks.retry') }}</t-button>
      </t-alert>
      <template v-else-if="result">
        <t-alert v-if="result.coverage!=='complete'" :theme="result.coverage==='incomplete' ? 'warning' : 'info'">
          {{ t(`workbench.unlinkedMentions.${result.coverage}`) }}
        </t-alert>
        <template v-if="result.total!==undefined">
          <t-empty v-if="!result.items.length" :description="t('workbench.unlinkedMentions.empty')" />
          <ul v-else class="mention-items">
            <li v-for="item in result.items" :key="item.document_id" class="mention-item">
              <div class="mention-text">
                <strong>{{ item.title || item.document_id }}</strong>
                <small>{{ t(item.match==='title' ? 'workbench.unlinkedMentions.title_match' : 'workbench.unlinkedMentions.document_number') }}</small>
                <blockquote>{{ item.excerpt }}</blockquote>
              </div>
              <t-button size="small" variant="outline" :disabled="disabled || !!opening" :loading="opening===item.document_id" @click="openSource(item)">
                {{ t('workbench.unlinkedMentions.open') }}
              </t-button>
            </li>
          </ul>
          <div v-if="result.total>pageSize || page>1" class="mention-pager">
            <t-button size="small" variant="text" :disabled="disabled || page<=1" @click="load(page-1)">{{ t('workbench.tasks.prev') }}</t-button>
            <span>{{ t('workbench.tasks.page',{page}) }}</span>
            <t-button size="small" variant="text" :disabled="disabled || page*pageSize>=result.total" @click="load(page+1)">{{ t('workbench.tasks.next') }}</t-button>
          </div>
        </template>
      </template>
    </section>
  </t-card>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { unlinkedMentions, verifiedMentionLocation, type UnlinkedMention, type UnlinkedMentionPage } from '@/api/business'
import { useDocumentReaderStore, type WorkbenchReaderRequest } from '@/stores/documentReader'

const props = defineProps<{ kb: string; documentId: string; disabled?: boolean }>()
const emit = defineEmits<{ read: [request: WorkbenchReaderRequest] }>()
const { t } = useI18n()
const reader = useDocumentReaderStore()
const panelID = useId()
const pageSize = 20
const page = ref(1)
const expanded = ref(false)
const result = ref<UnlinkedMentionPage>()
const loading = ref(false)
const failed = ref(false)
const opening = ref('')
let request: AbortController | undefined

function clear() {
  request?.abort()
  request = undefined
  result.value = undefined
  loading.value = false
  opening.value = ''
  failed.value = false
  page.value = 1
}

async function load(next: number) {
  request?.abort()
  const controller = new AbortController()
  request = controller
  loading.value = true
  opening.value = ''
  failed.value = false
  result.value = undefined
  page.value = next
  try {
    const response = await unlinkedMentions(props.kb, props.documentId, next, controller.signal)
    if (!controller.signal.aborted) result.value = response
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

function toggle() {
  expanded.value = !expanded.value
  if (expanded.value) return load(1)
  clear()
}

async function openSource(item: UnlinkedMention) {
  if (props.disabled || opening.value || !result.value?.items.includes(item)) return
  const origin = request
  const left = { kb: props.kb, id: item.document_id }
  opening.value = item.document_id
  try {
    const locate = item.file_hash ? await verifiedMentionLocation(item).catch(() => undefined) : undefined
    if (origin !== request || props.disabled) return
    const citation = locate && item.file_hash ? reader.captureCitation(left, item.file_hash, locate) : undefined
    emit('read', { left, citation, source: { kind: 'business', section: 'associations', record: props.documentId, evidence: item.chunk_id } })
  } finally {
    if (origin === request) opening.value = ''
  }
}

watch(() => [props.kb, props.documentId], () => { expanded.value = false; clear() }, { flush: 'sync' })
onBeforeUnmount(clear)
</script>

<style scoped>
.mentions { margin-block: var(--td-comp-margin-s); }
.mention-body { display:grid; gap:var(--td-comp-margin-s); }
.mention-items { list-style:none; padding:0; margin:0; }
.mention-item { display:flex; align-items:start; justify-content:space-between; gap:var(--td-comp-margin-s); padding-block:var(--td-comp-paddingTB-s); }
.mention-item + .mention-item { border-top:1px solid var(--td-component-stroke); }
.mention-text { min-width:0; overflow-wrap:anywhere; }
.mention-text small { display:block; color:var(--td-text-color-secondary); font-size:var(--td-font-size-body-small); }
.mention-text blockquote { margin:var(--td-comp-margin-xs) 0 0; font-size:var(--td-font-size-body-medium); }
.mention-pager { display:flex; justify-content:flex-end; align-items:center; gap:var(--td-comp-margin-xs); }
</style>

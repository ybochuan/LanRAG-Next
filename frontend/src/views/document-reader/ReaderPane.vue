<template>
  <t-card :bordered="true" class="reader-pane" :class="{ 'reader-pane--compare': side, 'reader-pane--active': side && fullscreenOwner }"
    @pointerdown.capture="emit('activate')" @focusin="emit('activate')">
    <header class="reader-pane-header">
      <h3 :title="title">
        <template v-if="side">
          <span>{{ side }} · </span>
          <span v-for="(part, i) in readerTitleParts(title)" :key="i" class="reader-title-part">{{ part }}</span>
        </template>
        <template v-else>{{ title }}</template>
      </h3>
      <div ref="toolbar" class="reader-pane-tools" />
      <slot name="actions" :metadata="result?.metadata" />
    </header>
    <div v-if="pinned || (!doc.kind && result)" class="reader-governance">
      <t-tag v-if="pinned" size="small" variant="light">{{ $t('knowledgeBase.tagGovernanceHistorical') }}</t-tag>
      <template v-else>
        <t-tag size="small" variant="light" :class="{ 'reader-active-tag': governance?.state === 'active' }" :theme="governance?.state === 'active' ? 'success' : 'default'">
          {{ governance?.state ? $t('workbench.states.' + governance.state) : $t(governancePending ? 'common.loading' : 'knowledgeBase.tagGovernanceUnverified') }}
        </t-tag>
        <span v-if="governance?.state && governance.inherited">{{ $t('knowledgeBase.tagGovernanceFromParent') }}</span>
        <t-tag v-for="tag in ordinaryTags" :key="tag.id" size="small" variant="outline" :title="tag.name">{{ tag.name }}</t-tag>
      </template>
    </div>
    <t-alert v-if="citationStatus" :theme="citationRequest?.unavailable || located?.found === false ? 'warning' : 'info'">
      {{ t(citationStatus) }}
    </t-alert>
    <t-alert v-if="pinned" theme="info">{{ $t('reader.pinnedUnavailable') }}</t-alert>
    <div v-else-if="loading" class="reader-pane-status" role="status">
      <t-loading size="small" /> {{ $t('reader.loadingFile') }}
    </div>
    <t-alert v-else-if="error" :theme="error === 'unsupported' ? 'info' : 'warning'">
      {{ $t(`reader.error.${error}`) }}
      <t-button variant="text" size="small" @click="retry++">{{ $t('workbench.common.retry') }}</t-button>
    </t-alert>
    <template v-else-if="result && toolbar">
      <t-alert v-if="renderIssue === 'tooLarge' || renderIssue === 'encrypted'" theme="warning">
        {{ $t(`reader.docx.${renderIssue}`) }}
      </t-alert>
      <ZrimoReader v-else-if="useZrimo" :key="generation" :blob="result.blob"
        :file-name="result.metadata.file_name || title" :format="zrimoFormat(result.metadata)"
        :fullscreen-owner="fullscreenOwner" :reading-position="readingPosition" @issue="renderIssue = $event" @ask="askSelection" />
      <template v-else>
        <t-alert v-if="renderIssue === 'fallback'" theme="info">{{ $t('reader.docx.fallback') }}</t-alert>
        <DocumentPreview :key="generation" :source-blob="result.blob"
          :file-type="result.metadata.file_type || ''" :file-name="result.metadata.file_name || title"
          :toolbar-target="toolbar" :source-mode="sourceMode" :locate="paneLocate"
          :fullscreen-enabled="fullscreenOwner" :reading-position="readingPosition" fill-height active disable-auto-focus
          @located="onLocated" />
      </template>
    </template>
  </t-card>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { documentDetail } from '@/api/lifecycle'
import { detailLifecycleState } from '@/utils/governanceDisplay'
import { isGovernanceTag } from '@/utils/tagDisplay'
import { useDocumentReaderStore, type ReaderCitation } from '@/stores/documentReader'
import type { SourceLocateRequest } from '@/utils/sourceLocator'
import type { SourceLocateResult } from '@/components/document-preview.vue'
import { citationLocate, manualCitationFingerprint, readerKey, readerQuestion, type ReaderDocument, type ReaderQuestion } from './model'
import { useReaderQuickAnswer } from './useReaderQuickAnswer'
import { isZrimoReadable, readCorrectionFile, readCurrentFile, readerError, zrimoFormat, type NativeReaderDocument } from './readerApi'
import ZrimoReader from './ZrimoReader.vue'
import { readerTitleParts } from './readerLayout'
import type { ReaderPositionSession } from './readerResume'

const DocumentPreview = defineAsyncComponent(() => import('@/components/document-preview.vue'))
const props = defineProps<{ doc: ReaderDocument; side?: 'A' | 'B'; fullscreenOwner: boolean; sourceMode?: boolean; locate?: SourceLocateRequest; refresh?: number; citation?: ReaderCitation; questionOrigin?: ReaderQuestion }>()
const emit = defineEmits<{ ready: [document: ReaderDocument, metadata: NativeReaderDocument]; located: [result: SourceLocateResult]; settled: []; activate: [] }>()
const session = useDocumentReaderStore()
const { openQuestion } = useReaderQuickAnswer()
const { t } = useI18n()
const toolbar = ref<HTMLElement>()
const result = shallowRef<Awaited<ReturnType<typeof readCurrentFile>>>()
const positionSession = shallowRef<ReaderPositionSession>()
const readingPosition = computed(() => props.locate || props.citation ? undefined : positionSession.value)
const loading = ref(false)
const governance = shallowRef<ReturnType<typeof detailLifecycleState>>()
const governancePending = ref(false)
const ordinaryTags = computed(() => (result.value?.metadata.tags ?? []).filter(tag => !isGovernanceTag(tag.name)))
watch([result, () => readerKey(props.doc), () => session.scope], async ([file], _, onCleanup) => {
  governance.value = undefined
  governancePending.value = false
  const { kb, id, kind, version } = props.doc
  if (!file || kind || version || file.metadata.id !== id || file.metadata.knowledge_base_id !== kb) return
  let current = true
  onCleanup(() => { current = false })
  governancePending.value = true
  try {
    const detail = await documentDetail(kb, id, true)
    if (current) governance.value = detailLifecycleState(detail)
  } catch {
    // Reading the original is independent of the lifecycle read model.
  } finally {
    if (current) governancePending.value = false
  }
}, { flush: 'sync' })
const error = ref<ReturnType<typeof readerError>>()
const retry = ref(0)
const generation = ref(0)
const renderIssue = ref<'fallback' | 'tooLarge' | 'encrypted'>()
const pinned = computed(() => (!!props.doc.version && !props.doc.kind) || error.value === 'unverified')
const title = computed(() => props.doc.kind === 'correction' ? t('workbench.correction.title') : result.value?.metadata.title || result.value?.metadata.file_name || t('reader.original'))
const located = shallowRef<SourceLocateResult>()
const manualHash = ref<string>()
watch([result, () => props.citation], async ([file, citation], _, onCleanup) => {
  manualHash.value = undefined
  if (file?.metadata.type !== 'manual' || !citation?.fileHash.startsWith('manual:')) return
  let cancelled = false
  onCleanup(() => { cancelled = true })
  try {
    const bytes = await file.blob.arrayBuffer()
    if (!cancelled) manualHash.value = manualCitationFingerprint(bytes)
  } catch { if (!cancelled) manualHash.value = '' }
}, { flush: 'sync' })
const citationRequest = computed(() => {
  const file = result.value
  const citation = props.citation
  if (!file || !citation) return
  if (citation.fileHash.startsWith('manual:')) {
    if (file.metadata.type !== 'manual') return citationLocate(citation.locate, citation.fileHash)
    if (manualHash.value === undefined) return
    return citationLocate(citation.locate, citation.fileHash, manualHash.value)
  }
  return citationLocate(citation.locate, citation.fileHash, file.metadata.file_hash)
})
const paneLocate = computed(() => props.locate ?? (citationRequest.value?.unavailable ? undefined : citationRequest.value))
const citationStatus = computed(() => {
  if (!citationRequest.value) return ''
  if (citationRequest.value.unavailable) return 'chat.referenceSourceStale'
  if (!located.value) return 'chat.referenceSourceLocating'
  if (located.value.reason === 'ambiguous') return 'chat.referenceSourceAmbiguous'
  if (!located.value.found) return 'chat.referenceSourceNotFound'
  if (located.value.granularity === 'block') return 'chat.referenceSourceBlock'
  return located.value.precise ? 'chat.referenceSourceExact' : 'chat.referenceSourcePartial'
})
watch(citationRequest, () => { located.value = undefined }, { flush: 'sync' })
const useZrimo = computed(() => !renderIssue.value && !paneLocate.value && !props.doc.kind && !props.doc.version &&
  window.__RUNTIME_CONFIG__?.READER_DOCX_ENGINE !== 'native' && !!result.value && isZrimoReadable(result.value.metadata))

function askSelection(location: string) {
  if (!useZrimo.value) return
  const question = readerQuestion(props.doc)
  if (question) void openQuestion(t('reader.docx.selectionDraft', { title: title.value, location }), question, props.questionOrigin)
}

function onLocated(result: SourceLocateResult) {
  located.value = result
  emit('located', result)
}

watch(() => [readerKey(props.doc), session.scope, retry.value, props.sourceMode, props.refresh] as const, async (_, __, onCleanup) => {
  const doc = props.doc
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  result.value = undefined
  positionSession.value = undefined
  error.value = undefined
  renderIssue.value = undefined
  loading.value = false
  generation.value++
  if (doc.version && !doc.kind) return
  loading.value = true
  try {
    const file = await (doc.kind === 'correction' ? readCorrectionFile(doc, controller.signal) : readCurrentFile(doc, controller.signal))
    if (!controller.signal.aborted) {
      if ('file_hash' in file.metadata) {
        positionSession.value = session.openReadingPosition(doc, file.metadata.file_hash, controller.signal, !!(props.locate || props.citation))
      }
      result.value = file
      emit('ready', doc, file.metadata)
    }
  } catch (err) {
    if (!controller.signal.aborted && readerError(err) !== 'unverified') error.value = readerError(err)
  } finally {
    if (!controller.signal.aborted) { loading.value = false; emit('settled') }
  }
}, { immediate: true, flush: 'sync' })
</script>

<style scoped>
.reader-pane { min-width: 0; min-height: 0; }
.reader-pane--active { border-color: var(--td-brand-color); }
.reader-pane :deep(.t-card__body) { display: flex; box-sizing: border-box; flex-direction: column; gap: var(--td-comp-margin-s); height: 100%; min-height: 0; padding: var(--td-comp-paddingTB-s) var(--td-comp-paddingLR-m); }
.reader-governance { display: flex; flex-wrap: wrap; align-items: center; gap: var(--td-comp-margin-xs); color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-small); }
.reader-governance :deep(.t-tag) { max-width: 100%; }
.reader-pane-header { display: flex; align-items: flex-start; gap: var(--td-comp-margin-xs); }
.reader-pane-header h3 { flex: 1; min-width: 0; margin: 0; overflow: hidden; overflow-wrap: anywhere; font-size: var(--td-font-size-title-medium); display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; }
.reader-governance .reader-active-tag { color: var(--td-success-color-7); }
.reader-pane--compare .reader-pane-header h3 { display: flex; white-space: pre; align-items: center; }
.reader-title-part { overflow: hidden; text-overflow: ellipsis; }
.reader-title-part + .reader-title-part { flex: none; max-width: 60%; }
/* The inline native preview shows its 30px fullscreen button only in the active pane. */
.reader-pane--compare .reader-pane-tools:not(:empty) { min-width: 30px; min-height: 30px; }
.reader-pane-tools { display: flex; flex-wrap: wrap; align-items: center; }
.reader-pane-tools:empty { display: none; }
.reader-pane-status { display: flex; align-items: center; gap: var(--td-comp-margin-s); }
</style>

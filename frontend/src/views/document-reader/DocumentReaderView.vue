<template>
  <section ref="root" class="section reader-page" aria-labelledby="reader-title">
    <header class="section-header">
      <div class="section-header__top">
        <h2 id="reader-title">
          <BookOpenIcon class="page-icon" size="20px" aria-hidden="true" />
          {{ $t('reader.title') }}
        </h2>
        <t-button v-if="compactPicker" variant="text" class="reader-picker-toggle" aria-controls="reader-picker" :aria-expanded="pickerExpanded"
          @click="pickerExpanded = !pickerExpanded">
          <template #icon><t-icon :name="pickerExpanded ? 'chevron-up' : 'search'" /></template>
          {{ $t('reader.choose') }}
        </t-button>
        <t-button v-if="canReturnToSource" variant="outline" @click="router.back()">{{ $t('reader.returnSource') }}</t-button>
        <t-button v-else variant="outline" @click="returnToWorkbench">{{ $t('reader.returnWorkbench') }}</t-button>
      </div>
      <p class="section-description">{{ $t('reader.subtitle') }}</p>
    </header>

    <t-alert v-if="!intent" theme="warning">{{ $t('reader.invalidLink') }}</t-alert>
    <t-card v-show="!compactPicker || pickerExpanded" id="reader-picker" :bordered="true" class="reader-picker-card">
      <div class="reader-picker">
        <div class="reader-search" role="search" :aria-label="$t('reader.search')">
          <div class="reader-search__field reader-search__field--kb">
            <t-select v-model="pickerKB" :options="kbOptions" :loading="kbLoading" filterable
              :aria-label="$t('reader.knowledgeBase')" :placeholder="$t('reader.knowledgeBase')" />
          </div>
          <div class="reader-search__field reader-search__field--keyword">
            <t-input v-model="keyword" clearable :maxlength="160" :aria-label="$t('reader.search')"
              :placeholder="$t('reader.search')" :disabled="!pickerKB">
              <template #prefix-icon><t-icon name="search" size="16px" /></template>
            </t-input>
          </div>
          <div class="reader-search__field reader-search__field--document">
            <t-select v-model="selection" :options="fileOptions" :loading="filesLoading" clearable filterable
              :title="selectionLabel" :aria-label="selectionAria" :placeholder="$t('reader.choose')" :disabled="!pickerKB" />
          </div>
          <div class="reader-search__actions">
            <t-button v-if="hasMoreFiles && !filesError" variant="outline" :loading="filesLoading" @click="loadMoreFiles">{{ $t('common.loadMore') }}</t-button>
            <t-button theme="primary" :disabled="!selection" @click="openSelection(false)">{{ $t('reader.open') }}</t-button>
            <t-button v-if="left" variant="outline" :disabled="!selection || duplicateSelection" :aria-describedby="duplicateSelection ? 'reader-compare-hint' : undefined" @click="openSelection(true)">{{ $t('reader.compare') }}</t-button>
          </div>
        </div>
        <p id="reader-compare-hint" role="status" class="reader-compare-hint">{{ duplicateSelection ? $t('reader.compareSameDocument') : '' }}</p>
      </div>
    </t-card>
    <t-alert v-if="kbError || filesError" theme="warning">{{ $t('reader.pickerUnavailable') }}
      <t-button variant="text" size="small" @click="retryPicker">{{ $t('workbench.common.retry') }}</t-button>
    </t-alert>
    <div v-if="filesEmpty && (!compactPicker || pickerExpanded)" role="status"><t-empty :description="$t('reader.pickerEmpty')" /></div>

    <nav v-if="visibleTabs.length" class="reader-tabs" :aria-label="$t('reader.tabs')">
      <div v-for="tab in visibleTabs" :key="readerKey(tab.doc)" class="reader-tab">
        <t-button size="small" :variant="left && readerKey(left) === readerKey(tab.doc) ? 'outline' : 'text'" :title="tab.title || $t('reader.original')"
          :aria-current="left && readerKey(left) === readerKey(tab.doc) ? 'page' : undefined" @click="tab.doc.kind ? activeSide = 'B' : open(tab.doc)">
          <span class="reader-tab-title">
            <span v-for="(part, i) in readerTitleParts(tab.title || $t('reader.original'))" :key="i">{{ part }}</span>
            <span v-if="tab.doc.version" class="reader-tab-version"> · {{ tab.doc.version.slice(0, 8) }}</span>
          </span>
        </t-button>
        <t-button variant="text" shape="square" size="small" :aria-label="$t('reader.closeTab', { title: tab.title || $t('reader.original') })" @click="closeTab(tab.doc)">
          <t-icon name="close" />
        </t-button>
      </div>
    </nav>

    <template v-if="left">
      <div class="reader-actions">
        <div class="reader-context-actions">
          <t-button v-for="item in panelActions" :key="item.id" size="small"
            :variant="panel === item.id ? 'outline' : 'text'" :theme="panel === item.id ? 'primary' : 'default'"
            :data-reader-panel-trigger="item.id" :aria-expanded="panel === item.id" @click="togglePanel(item.id)">
            {{ right && activeSide === 'B' ? $t(item.id === 'relations' && relationSide === 'B' ? 'reader.panelOwnerB' : 'reader.panelOwner', { title: $t(item.label) }) : $t(item.label) }}
          </t-button>
          <t-dropdown v-if="currentQuestion || comparisonQuestion" :options="questionActions" :disabled="questionOpening"
            @click="onQuestionAction">
            <t-button size="small" variant="outline" :loading="questionOpening">
              <template #icon><t-icon name="chat" /></template>
              {{ $t('reader.qa.menu') }}
            </t-button>
          </t-dropdown>
        </div>
        <div v-if="right" class="reader-compare-actions">
          <t-button v-if="!right.kind" size="small" variant="text" @click="swap">{{ $t('reader.swap') }}</t-button>
          <t-button size="small" variant="text" @click="exitCompare">{{ $t('reader.exitCompare') }}</t-button>
          <t-radio-group v-model="activeSide" size="small" variant="primary-filled" :aria-label="$t('reader.pane')">
            <t-radio-button value="A" :title="leftTitle">A<span class="reader-sr-only"> · {{ leftTitle }}</span></t-radio-button>
            <t-radio-button value="B" :title="rightTitle">B<span class="reader-sr-only"> · {{ rightTitle }}</span></t-radio-button>
          </t-radio-group>
        </div>
      </div>
      <div class="reader-layout" :class="{ 'reader-layout--relations': panel, 'reader-layout--narrow': narrow }">
        <t-card v-if="panel" :bordered="true" class="reader-relations"
          :class="{ 'reader-relations--empty': panel === 'relations' && relationStatus === 'empty' }" role="region"
          :aria-label="$t(relationSide === 'B' ? 'reader.panelOwnerB' : 'reader.panelOwner', { title: panelOwnerTitle })">
          <div class="reader-panel-owner">
            <t-radio-group v-if="relationPairKey" v-model="relationSide" class="reader-panel-owner__choice"
              size="small" variant="outline" name="reader-relation-side" role="radiogroup" :aria-label="$t('reader.sidebar.documentSide')">
              <t-radio-button value="A" :title="leftTitle">A<span class="reader-sr-only"> · {{ leftTitle }}</span></t-radio-button>
              <t-radio-button value="B" :title="rightTitle">B<span class="reader-sr-only"> · {{ rightTitle }}</span></t-radio-button>
            </t-radio-group>
            <t-tag v-else size="small" theme="primary" variant="light" aria-hidden="true">A</t-tag>
            <span class="reader-panel-owner__title" :title="panelOwnerTitle">{{ panelOwnerTitle }}</span>
            <t-button class="reader-panel-owner__close" variant="text" size="small" shape="square"
              :aria-label="$t('reader.closePanel')" :title="$t('reader.closePanel')" @click="closePanel">
              <t-icon name="close" />
            </t-button>
          </div>
          <ReaderHistory v-if="panel === 'history' || panel === 'sources'" :doc="left" :mode="panel" @open="openHistoryRecord" @compare="open" />
          <ReaderAttachments v-else-if="panel === 'attachments'" :doc="left" :side="right ? 'A' : undefined" @open="open($event)" @compare="open(left, $event)" />
          <template v-else>
            <h3 class="reader-relation-heading">{{ $t('reader.relations') }}</h3>
            <t-alert v-if="relationDocument?.version" theme="info">{{ $t('reader.relationStatus.outsideScope') }}</t-alert>
            <div v-else-if="relationStatus === 'loading'" role="status">
              <t-loading size="small" :text="$t('reader.loadingRelations')" />
            </div>
            <t-alert v-else-if="relationStatus !== 'ready' && relationStatus !== 'empty'" theme="warning">
              {{ $t(`reader.relationStatus.${relationStatus}`) }}
              <t-button variant="text" size="small" @click="relationRetry++">{{ $t('workbench.common.retry') }}</t-button>
            </t-alert>
            <span v-else-if="relationStatus === 'empty'" class="section-description" role="status">{{ $t('reader.relationStatus.empty') }}</span>
            <div v-if="groupedRelations.length" class="reader-relation-groups">
              <details v-for="(group, index) in groupedRelations" :key="group.key" class="reader-relation-group" :open="index === 0">
                <summary class="reader-relation-group-toggle">
                  <t-icon class="reader-relation-chevron" name="chevron-right" aria-hidden="true" />
                  <span>{{ $t(`reader.sidebar.${group.hasOther ? 'companionOther' : group.key}`) }}</span>
                  <span class="reader-relation-count" :aria-label="$t('reader.sidebar.verifiedCount', { count: group.documents.length })">
                    {{ group.documents.length }}
                  </span>
                </summary>
                <ul class="reader-relation-list">
                  <li v-for="item in group.documents" :key="item.id" class="reader-relation-row">
                    <button type="button" class="reader-relation-title" :title="item.title" :disabled="relationOpening"
                      @click="openRelation(item.edges[0], false)"><span>{{ item.title }}</span></button>
                    <details name="reader-relation-actions" class="reader-relation-actions" @keydown.esc="closeRelationActions">
                      <summary class="reader-relation-more" :aria-label="$t('reader.sidebar.more', { title: item.title })">
                        <t-icon name="ellipsis" aria-hidden="true" />
                      </summary>
                      <div class="reader-relation-actions-body">
                        <t-button variant="text" size="small" :disabled="relationOpening"
                          @click="openRelation(item.edges[0], true)">{{ $t('reader.compare') }}</t-button>
                        <div v-for="edge in item.edges" :key="edge.key" class="reader-relation-record">
                          <span v-if="item.edges.length > 1 || group.key === 'companion'">{{ relationLabel(edge) }}</span>
                          <t-button v-if="readerID(edge.row.relation_id)" variant="text" size="small" :disabled="relationOpening"
                            @click="openRelation(edge, 'evidence')">{{ $t('reader.sidebar.evidence') }}</t-button>
                        </div>
                      </div>
                    </details>
                    <small v-if="group.key === 'history'" class="reader-relation-direction">
                      {{ [...new Set(item.edges.map(edge => relationLabel(edge, true)))].join(' · ') }}
                    </small>
                  </li>
                </ul>
              </details>
            </div>
            <div v-if="relationSourceTitle">
              <t-button variant="text" size="small" :disabled="relationOpening"
                @click="openRelationRecords">{{ $t('reader.sidebar.allRecords') }}</t-button>
            </div>
          </template>
        </t-card>
        <div ref="panes" class="reader-panes" :class="{ 'reader-panes--compare': right && !narrow }" :style="{ '--reader-split': split + 'fr', '--reader-rest': 100 - split + 'fr' }">
          <ReaderPane v-for="pane in readerPanes" :key="pane.key" v-show="!right || !narrow || activeSide === pane.side"
            :doc="pane.doc" :side="right ? pane.side : undefined" :fullscreen-owner="!right || activeSide === pane.side"
            :refresh="refresh" :citation="citationFor(pane.doc)" :question-origin="comparisonQuestion" source-mode
            @activate="activeSide = pane.side" @ready="onPaneReady">
            <template #actions="{ metadata }"><t-button v-if="metadata && !pane.doc.kind && canDownload(pane.doc.kb)" variant="text" size="small" :loading="downloading.includes(readerKey(pane.doc))" @click="download(pane.doc, metadata)">{{ $t('reader.download') }}</t-button></template>
          </ReaderPane>
          <PanelResizeHandle v-if="right && !narrow" edge="right" :label="$t('reader.split')"
            :value="split" :min="40" :max="60" @start="splitAtStart = split" @resize="resizeSplit" />
        </div>
      </div>
    </template>
    <t-card v-else :bordered="true"><t-empty :description="$t('reader.empty')" /></t-card>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { isPackagedDesktop } from '@/api/modelSupervisor'
import { useRoute, useRouter } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import { BookOpenIcon } from 'tdesign-icons-vue-next'
import PanelResizeHandle from '@/components/PanelResizeHandle.vue'
import { downKnowledgeDetails, listKnowledgeFiles } from '@/api/knowledge-base'
import { related } from '@/api/business'
import { useAuthStore } from '@/stores/auth'
import { useDocumentReaderStore } from '@/stores/documentReader'
import { saveBusinessDownload } from '@/utils/desktopDownload'
import { downloadResponseName, get } from '@/utils/request'
import { relationSentence } from '../business/model'
import ReaderPane from './ReaderPane.vue'
import ReaderHistory from './ReaderHistory.vue'
import ReaderAttachments from './ReaderAttachments.vue'
import { readerID, readerIntent, readerKey, readerQuestion, readerRoute, type ReaderDocument } from './model'
import { readerNarrow, readerTitleParts } from './readerLayout'
import { useReaderQuickAnswer } from './useReaderQuickAnswer'
import { ReaderError, readerError, readerMetadata, readerTitles, sameReaderFile, type NativeReaderDocument } from './readerApi'
import { useReaderPickerFiles } from './readerPicker'
import { groupReaderRelations, relationIdentity, sameKBRelations, verifyRelationTargets, type VerifiedRelation } from './readerRelations'

interface KnowledgeBase { id: string; name: string; permission?: string; effective_permission?: string }
type RelationFailure = 'forbidden' | 'conflict' | 'unavailable' | 'stale'
const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const session = useDocumentReaderStore()
const { openQuestion } = useReaderQuickAnswer()
const root = ref<HTMLElement>()
const panes = ref<HTMLElement>()
const narrow = ref(false)
const pageWidth = ref(0)
const activeSide = ref<'A' | 'B'>('A')
const split = ref(50)
let splitAtStart = split.value
const refresh = ref(0)
const intent = computed(() => readerIntent(route.query))
const left = computed(() => intent.value?.left)
const right = computed(() => intent.value?.right)
const pickerExpanded = ref(false)
const compactPicker = computed(() => !!left.value && pageWidth.value > 0 && pageWidth.value < 940)
type ReaderPaneEntry = { key: string; doc: ReaderDocument; side: 'A' | 'B' }
const readerPanes = computed<ReaderPaneEntry[]>((previous) => {
  // Keep both the mounted viewer and its document prop stable across a side change.
  const entries: ReaderPaneEntry[] = []
  function append(doc: ReaderDocument | undefined, side: ReaderPaneEntry['side']) {
    if (!doc) return
    const id = readerKey(doc)
    // Older links can compare the exact same pinned version on both sides.
    const key = side === 'B' && entries[0]?.key === id ? `${id}:B` : id
    entries.push({ key, doc: previous?.find(pane => pane.key === key)?.doc ?? doc, side })
  }
  append(left.value, 'A')
  append(right.value, 'B')
  return entries
})
const visibleTabs = computed(() => {
  const comparison = right.value
  const comparisonKey = comparison && readerKey(comparison)
  const tabs = session.tabs.filter(tab => !tab.doc.kind || readerKey(tab.doc) === comparisonKey)
  // B must be closable even while loading or when a pinned preview is unavailable.
  return comparison && !tabs.some(tab => readerKey(tab.doc) === comparisonKey) ? [...tabs, { doc: comparison, title: undefined }] : tabs
})
function docTitle(doc?: ReaderDocument) {
  if (!doc) return ''
  return session.tabs.find(tab => readerKey(tab.doc) === readerKey(doc))?.title || doc.id
}
const leftTitle = computed(() => docTitle(left.value))
const rightTitle = computed(() => docTitle(right.value))
const currentQuestion = computed(() => readerQuestion(activeSide.value === 'B' && right.value ? right.value : left.value))
const comparisonQuestion = computed(() => right.value ? readerQuestion(left.value, right.value) : undefined)
const questionOpening = ref(false)
const questionActions = computed(() => [
  { value: 'current', content: t('reader.qa.current'), disabled: !currentQuestion.value },
  ...(right.value ? [{ value: 'compare', content: t('reader.qa.compare'), disabled: !comparisonQuestion.value }] : []),
  { value: 'applicability', content: t('reader.qa.applicability'), disabled: !currentQuestion.value },
  { value: 'exception_to', content: t('reader.qa.exceptions'), disabled: !currentQuestion.value },
  { value: 'conflicts_with', content: t('reader.qa.conflicts'), disabled: !currentQuestion.value },
])

function citationFor(doc: ReaderDocument) {
  const citation = session.citation
  if (citation && citation.id === router.options.history.state.readerCitation && readerKey(citation.doc) === readerKey(doc)) return citation
}

const knowledgeBases = ref<KnowledgeBase[]>([])
const kbLoading = ref(false)
const kbError = ref(false)
const pickerKB = ref('')
const keyword = ref('')
const kbReload = ref(0)
const kbOptions = computed(() => knowledgeBases.value.map(kb => ({ label: kb.name, value: kb.id })))
const panel = ref<'relations' | 'history' | 'sources' | 'attachments' | ''>(right.value ? '' : 'relations')
const isLiteProduct = isPackagedDesktop()
const panelActions = computed(() => ([
  { id: 'relations', label: 'reader.relations' },
  { id: 'history', label: 'reader.groups.history' },
  { id: 'sources', label: 'workbench.lineage.modeProvenance' },
  { id: 'attachments', label: 'reader.groups.attachments' },
] as const).filter(item =>
  (!isLiteProduct || item.id !== 'sources') && (item.id !== 'attachments' || !left.value?.version)))
const relationPairKey = computed(() => {
  const a = left.value, b = right.value
  return auth.isLoggedIn && panel.value === 'relations' && !narrow.value && a && b
    ? JSON.stringify([readerKey(a), readerKey(b), session.scope, auth.effectiveTenantId]) : undefined
})
const relationBPair = ref<string>()
const relationSide = computed<'A' | 'B'>({
  get: () => relationPairKey.value && relationBPair.value === relationPairKey.value ? 'B' : 'A',
  set: side => { relationBPair.value = side === 'B' ? relationPairKey.value : undefined },
})
watch(relationPairKey, () => { relationBPair.value = undefined }, { flush: 'sync' })
const relationDocument = computed(() => relationSide.value === 'B' ? right.value : left.value)
const panelOwnerTitle = computed(() => relationSide.value === 'B' ? rightTitle.value : leftTitle.value)
const relationRetry = ref(0)
const relationStatus = ref<'loading' | 'ready' | 'empty' | 'partial' | RelationFailure>('unavailable')
const relationItems = ref<VerifiedRelation[]>([])
const relationSourceTitle = ref('')
const relationOpening = ref(false)
let relationRequest: AbortController | undefined
const downloading = ref<string[]>([])
const canReturnToSource = computed(() => {
  const back = router.options.history.state.back
  return !!route.fullPath && router.options.history.state.readerSource === true && typeof back === 'string' &&
    (back.startsWith('/platform/chat/') || back.startsWith('/platform/knowledge-bases/'))
})

let resize: ResizeObserver | undefined
let hiddenAt = 0
function revalidateOnReturn() {
  if (document.hidden) hiddenAt = Date.now()
  else if (hiddenAt && Date.now() - hiddenAt >= 30_000) {
    hiddenAt = 0
    refresh.value++
  }
}
function updateReaderLayout() {
  if (!pageWidth.value || !root.value) return
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize)
  const gap = parseFloat(getComputedStyle(root.value).getPropertyValue('--td-comp-margin-s'))
  const sidebarSpan = 24 * rem + gap
  narrow.value = readerNarrow(pageWidth.value, !!panel.value, narrow.value, sidebarSpan)
}

onMounted(() => {
  document.addEventListener('visibilitychange', revalidateOnReturn)
  if (!root.value) return
  resize = new ResizeObserver(([entry]) => {
    pageWidth.value = entry.contentRect.width
    updateReaderLayout()
  })
  resize.observe(root.value)
})
onBeforeUnmount(() => {
  resize?.disconnect()
  document.removeEventListener('visibilitychange', revalidateOnReturn)
})

watch([() => session.scope, () => auth.isLoggedIn, kbReload], async (_, __, onCleanup) => {
  const request = new AbortController()
  const { signal } = request
  onCleanup(() => { request.abort() })
  knowledgeBases.value = []
  pickerKB.value = ''
  kbLoading.value = false
  kbError.value = false
  if (!auth.isLoggedIn || !auth.effectiveTenantId) return

  kbLoading.value = true
  try {
    // The shared list cache is keyed by tenant. Resolve the current account's scope afresh.
    const response = await get<{ success?: boolean; data?: KnowledgeBase[] }>('/api/v1/knowledge-bases', { signal })
    if (signal.aborted) return
    if (!response.success || !Array.isArray(response.data)) throw new Error()
    knowledgeBases.value = response.data
    pickerKB.value = response.data.find(kb => kb.id === left.value?.kb)?.id ?? response.data[0]?.id ?? ''
  } catch { if (!signal.aborted) kbError.value = true }
  finally { if (!signal.aborted) kbLoading.value = false }
}, { immediate: true, flush: 'sync' })

const { selection, fileOptions, filesLoading, filesError, filesEmpty, hasMoreFiles, loadMoreFiles } =
  useReaderPickerFiles(pickerKB, keyword, () => session.scope, listKnowledgeFiles)
const selectionLabel = computed(() => fileOptions.value.find(option => option.value === selection.value)?.label || '')
const duplicateSelection = computed(() => !!left.value && !!selection.value &&
  readerKey({ kb: pickerKB.value, id: selection.value }) === readerKey(left.value))
const selectionAria = computed(() => selectionLabel.value ? `${t('reader.choose')}: ${selectionLabel.value}` : t('reader.choose'))

watch(() => left.value && readerKey(left.value), () => {
  activeSide.value = 'A'
  if (left.value) session.visit(left.value)
}, { immediate: true, flush: 'sync' })

watch(() => route.fullPath, () => {
  if (router.options.history.state.readerSide === 'B' && right.value) activeSide.value = 'B'
  else if (router.options.history.state.readerSide === 'A') activeSide.value = 'A'
}, { immediate: true })

watch(() => intent.value?.view, view => {
  if (view) panel.value = isLiteProduct && view === 'sources' ? 'history' : view
}, { immediate: true })
watch(panel, updateReaderLayout)

watch([
  () => relationDocument.value && readerKey(relationDocument.value),
  panel, relationRetry, refresh, () => session.scope, () => auth.isLoggedIn, () => auth.effectiveTenantId,
], async (_, __, onCleanup) => {
  const doc = relationDocument.value
  const request = new AbortController()
  const { signal } = request
  onCleanup(() => { request.abort() })
  relationRequest = request
  relationItems.value = []
  relationSourceTitle.value = ''
  relationOpening.value = false
  relationStatus.value = 'unavailable'
  if (panel.value !== 'relations' || !doc || doc.version || !auth.isLoggedIn || !auth.effectiveTenantId) return

  relationStatus.value = 'loading'
  try {
    const source = await readerMetadata(doc)
    if (signal.aborted) return
    relationSourceTitle.value = source.title || source.file_name || doc.id
    const rows = sameKBRelations(doc, await related(doc.kb, doc.id))
    if (signal.aborted) return
    const result = await verifyRelationTargets(doc.kb, rows, readerTitles, signal)
    if (signal.aborted) return
    relationItems.value = result.items
    relationStatus.value = result.status
  } catch (error) {
    if (!signal.aborted) relationStatus.value = relationFailure(error)
  }
}, { immediate: true, flush: 'sync' })

const groupedRelations = computed(() => groupReaderRelations(relationItems.value))

function relationLabel(item: VerifiedRelation, compact = false) {
  const { direction, edge_type: type } = item.row
  const incoming = direction === 'incoming'
  if (compact && (type === 'supersedes' || type === 'repeals')) {
    return t(`reader.sidebar.${type}${incoming ? 'In' : 'Out'}`)
  }
  const source = relationSourceTitle.value
  return relationSentence(type, incoming ? item.title : source, incoming ? source : item.title, t)
}

function closeRelationActions(event: KeyboardEvent) {
  const details = event.currentTarget as HTMLDetailsElement
  if (!details.open) return
  event.preventDefault()
  event.stopPropagation()
  details.open = false
  details.querySelector('summary')?.focus()
}

function relationFailure(error: unknown, onOpen = false): RelationFailure {
  const code = readerError(error)
  if (code === 'conflict' || code === 'forbidden' || code === 'stale') return code
  return onOpen && code === 'missing' ? 'stale' : 'unavailable'
}
function retryPicker() {
  if (kbError.value) kbReload.value++
  else void loadMoreFiles()
}
function togglePanel(value: typeof panel.value) { panel.value = panel.value === value ? '' : value }
function closePanel() {
  if (!panel.value) return
  // Restore synchronously, while this panel and its toggle still belong to this view.
  root.value?.querySelector<HTMLButtonElement>(`[data-reader-panel-trigger="${panel.value}"]`)?.focus({ preventScroll: true })
  panel.value = ''
}
function replaceReader(location: ReturnType<typeof readerRoute> | { name: 'document-reader' }) {
  const { readerOrigin, readerSource } = router.options.history.state
  void router.replace({ ...location, state: { readerOrigin, readerSource } })
}
function open(doc: ReaderDocument, compare?: ReaderDocument) {
  replaceReader(readerRoute(doc, compare))
}
function openHistoryRecord(doc: ReaderDocument) {
  replaceReader(readerRoute(doc, undefined, panel.value === 'sources' ? 'sources' : 'history'))
}
function openSelection(compare: boolean) {
  if (!pickerKB.value || !fileOptions.value.some(option => option.value === selection.value)) return
  if (compare && duplicateSelection.value) return
  pickerExpanded.value = false
  const doc = { kb: pickerKB.value, id: selection.value }
  if (!compare || !left.value) open(doc)
  else { open(left.value, doc); activeSide.value = 'B' }
}
function swap() { if (left.value && right.value) open(right.value, left.value) }
function finishCompare(keep: ReaderDocument) {
  activeSide.value = 'A'
  open(keep)
}
function exitCompare() {
  if (left.value && right.value)
    finishCompare(activeSide.value === 'B' && !right.value.kind ? right.value : left.value)
}
function closeTab(doc: ReaderDocument) {
  const key = readerKey(doc)
  const primary = left.value
  const comparison = right.value
  const closingPrimary = primary && readerKey(primary) === key
  if (primary && comparison && closingPrimary && comparison.kind) {
    // Correction material is only readable alongside its pinned original.
    finishCompare(primary)
    return
  }
  session.close(doc)
  if (primary && comparison && (closingPrimary || readerKey(comparison) === key)) {
    finishCompare(closingPrimary ? comparison : primary)
    return
  }
  if (!closingPrimary) return
  const next = session.tabs.filter(tab => !tab.doc.kind).at(-1)
  if (next) open(next.doc)
  else replaceReader({ name: 'document-reader' })
}
function resizeSplit(delta: number) {
  const width = panes.value?.clientWidth
  if (width) split.value = Math.round(Math.min(60, Math.max(40, splitAtStart + delta / width * 100)))
}
function onPaneReady(doc: ReaderDocument, metadata: NativeReaderDocument) {
  const title = metadata.title || metadata.file_name || doc.id
  session.name(doc, title)
}

async function onQuestionAction({ value }: { value?: string | number }) {
  if (questionOpening.value) return
  const origin = comparisonQuestion.value
  if (value === 'exception_to' || value === 'conflicts_with') {
    const doc = currentQuestion.value?.left
    if (doc) void router.push({ name: 'documents', query: { kb: doc.kb, view: 'associations', relationDocument: doc.id, relationType: value } })
    return
  }
  if (value !== 'current' && value !== 'compare' && value !== 'applicability') return
  const question = value === 'compare' ? origin : value === 'applicability' ? origin ?? currentQuestion.value : currentQuestion.value
  if (!question) return
  const path = route.fullPath
  const account = session.scope
  questionOpening.value = true
  try {
    const [first, second] = await Promise.all([readerMetadata(question.left), question.right && readerMetadata(question.right)])
    if (route.fullPath !== path || session.scope !== account) return
    const name = (doc: NativeReaderDocument) => doc.title || doc.file_name || doc.id
    const key = value === 'applicability' ? (second ? 'applicabilityPairDraft' : 'applicabilityDraft')
      : second ? 'compareDraft' : 'currentDraft'
    await openQuestion(t(`reader.qa.${key}`, { title: name(first), first: name(first), second: second ? name(second) : '' }), question, origin)
  } catch (error) {
    if (route.fullPath === path && session.scope === account) MessagePlugin.error(t(`reader.error.${readerError(error)}`))
  } finally { questionOpening.value = false }
}
async function openRelation(item: VerifiedRelation, action: boolean | 'evidence') {
  const doc = relationDocument.value
  const signal = relationRequest?.signal
  if (!doc || doc.version || !signal || signal.aborted || relationOpening.value ||
    !relationItems.value.some(row => row.key === item.key)) return

  const routeAtStart = route.fullPath
  const current = () => !signal.aborted && route.fullPath === routeAtStart
  relationOpening.value = true
  try {
    const rows = sameKBRelations(doc, await related(doc.kb, doc.id))
    if (!current()) return
    const row = rows.find(candidate => relationIdentity(candidate) === item.key)
    if (!row) throw new ReaderError('stale')
    const target = { kb: row.knowledge_base_id, id: row.document_id }
    await readerMetadata(target)
    if (!current()) return
    if (action === 'evidence') {
      const record = readerID(row.relation_id)
      if (!record) throw new ReaderError('stale')
      void router.push({ name: 'documents', query: { kb: doc.kb, view: 'associations', relationEndpoint: doc.id, record } })
    } else if (action) {
      const oppositeSide = relationSide.value === 'B' ? 'A' : 'B'
      const opposite = oppositeSide === 'A' ? left.value : right.value
      if (opposite && readerKey(opposite) === readerKey(target)) activeSide.value = oppositeSide
      else { open(doc, target); activeSide.value = 'B' }
    } else open(target)
  } catch (error) {
    if (current()) {
      relationItems.value = []
      relationSourceTitle.value = ''
      relationStatus.value = relationFailure(error, true)
    }
  } finally {
    if (!signal.aborted) relationOpening.value = false
  }
}
function openRelationRecords() {
  const doc = relationDocument.value
  if (!doc || doc.version || !relationSourceTitle.value || relationOpening.value) return
  void router.push({ name: 'documents', query: { kb: doc.kb, view: 'associations', relationEndpoint: doc.id } })
}
function returnToWorkbench() {
  const target = session.workbench
  if (target && router.options.history.state.readerOrigin === target.id) {
    if (router.options.history.state.back === target.path) router.back()
    else void router.push({ ...target.target, state: { readerReturn: target.id } })
  } else {
    const document = activeSide.value === 'B' ? right.value ?? left.value : left.value
    void router.push({ name: 'documents', query: { kb: document?.kb, document: document && !document.kind && !document.version ? document.id : undefined } })
  }
}
function canDownload(kb: string) {
  const base = knowledgeBases.value.find(item => item.id === kb)
  const role = base?.effective_permission || base?.permission
  return !!base && auth.hasRole('contributor') && (!role || ['owner', 'admin', 'editor'].includes(role))
}
async function download(doc: ReaderDocument, metadata: NativeReaderDocument) {
  const key = readerKey(doc)
  const scope = session.scope
  if (doc.version || downloading.value.includes(key)) return
  downloading.value = [...downloading.value, key]
  try {
    if (!sameReaderFile(metadata, await readerMetadata(doc)) || scope !== session.scope) throw new ReaderError('changed')
    const blob = await downKnowledgeDetails(encodeURIComponent(doc.id))
    if (!sameReaderFile(metadata, await readerMetadata(doc)) || scope !== session.scope) throw new ReaderError('changed')
    const fileName = downloadResponseName(blob, metadata.file_name || metadata.title || doc.id)
    await saveBusinessDownload(blob, { fileName, sourceType: 'knowledge_document', sourceId: doc.id, sourceTitle: metadata.title || fileName, link: router.resolve(readerRoute(doc)).fullPath })
  } catch (error) { if (scope === session.scope) MessagePlugin.error(t(`reader.error.${readerError(error)}`)) }
  finally { downloading.value = downloading.value.filter(value => value !== key) }
}
</script>

<style scoped>
.reader-page { box-sizing: border-box; height: 100%; min-height: 0; overflow: auto; display: flex; flex-direction: column; gap: var(--td-comp-margin-m); padding: 24px 32px; }
.section-header { display: flex; flex-direction: column; gap: var(--td-comp-margin-xxs); }
.section-header__top { display: flex; align-items: flex-start; justify-content: space-between; flex-wrap: wrap; gap: var(--td-comp-margin-s); }
h2, h3, p { margin: 0; }
.section-header h2 {
  font-size: var(--td-font-size-title-large);
  font-weight: 600;
  line-height: var(--td-line-height-title-large);
  margin: 0;
  color: var(--td-text-color-primary);
  display: flex;
  align-items: center;
  gap: 8px;
}
.page-icon { flex: none; }
h3 { font-size: var(--td-font-size-title-medium); }
.section-description { color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-medium); }
.reader-picker-toggle { margin-inline-start: auto; }
.reader-picker-card { flex: 0 0 auto; }
.reader-picker-card > :deep(.t-card__body) { padding: var(--td-comp-paddingTB-m) var(--td-comp-paddingLR-l); }
.reader-picker { container-type: inline-size; display: flex; flex-direction: column; gap: var(--td-comp-margin-s); min-width: 0; }
.reader-search { display: grid; grid-template-columns: minmax(10rem, 14rem) minmax(12rem, 1fr) minmax(16rem, 1.4fr) auto; grid-template-areas: 'kb keyword document actions'; align-items: center; gap: var(--td-comp-margin-s); min-width: 0; }
.reader-search__field { min-width: 0; }
.reader-search__field--kb { grid-area: kb; }
.reader-search__field--keyword { grid-area: keyword; }
.reader-search__field--document { grid-area: document; }
.reader-search__field :deep(.t-select__wrap), .reader-search__field :deep(.t-input__wrap) { width: 100%; }
.reader-search__actions { grid-area: actions; display: flex; flex-wrap: nowrap; align-items: center; justify-content: flex-end; gap: var(--td-comp-margin-s); }
.reader-compare-hint { margin: 0; color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-small); }
.reader-compare-hint:empty { position: absolute; }
.reader-panel-owner { display: flex; align-items: center; gap: var(--td-comp-margin-xs); min-width: 0; }
.reader-panel-owner__title { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--td-font-size-body-medium); font-weight: 600; }
.reader-panel-owner__close, .reader-panel-owner__choice { flex: 0 0 auto; }
.reader-sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; border: 0; }
.reader-search__actions :deep(.t-button) { margin-inline-start: 0; }
@container (max-width: 64rem) {
  .reader-search {
    grid-template-columns: minmax(10rem, 14rem) minmax(12rem, 1fr) auto;
    grid-template-areas:
      'kb keyword keyword'
      'document document actions';
  }
}
@container (max-width: 36rem) {
  .reader-search {
    grid-template-columns: minmax(0, 1fr);
    grid-template-areas: 'kb' 'keyword' 'document' 'actions';
  }
  .reader-search__actions { flex-wrap: wrap; justify-content: flex-start; }
}
.reader-tabs { flex: none; display: flex; align-items: center; gap: 2px; min-width: 0; overflow-x: auto; overflow-y: hidden; border-bottom: 1px solid var(--td-component-stroke); }
.reader-tab { display: flex; align-items: center; min-width: 0; flex: 0 0 auto; }
.reader-tab-title { max-width: 32em; display: flex; white-space: nowrap; }
.reader-tab-title > span:first-child { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.reader-tab-title > span + span { flex: none; }
.reader-tab-version { margin-inline-start: 4px; }
.reader-actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--td-comp-margin-s); min-width: 0; }
.reader-context-actions, .reader-compare-actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--td-comp-margin-xs); min-width: 0; }
.reader-compare-actions { margin-inline-start: auto; }
.reader-layout { flex: 1; min-height: 22rem; display: grid; grid-template: minmax(0, 1fr) / minmax(0, 1fr); gap: var(--td-comp-margin-s); }
.reader-layout--relations:not(.reader-layout--narrow) { grid-template-columns: minmax(18rem, 24rem) minmax(0, 1fr); }
.reader-layout--narrow.reader-layout--relations { min-height: 30rem; grid-template-rows: minmax(0, auto) minmax(0, 1fr); }
.reader-relations { min-width: 0; min-height: 0; overflow: auto; }
.reader-relations > :deep(.t-card__body) { display: grid; gap: var(--td-comp-margin-s); padding: var(--td-comp-paddingTB-m) var(--td-comp-paddingLR-m); }
.reader-layout--narrow .reader-relations { max-height: min(12rem, 24vh); }
.reader-layout--narrow .reader-relations--empty > :deep(.t-card__body) { display: flex; align-items: center; padding-block: 4px; }
.reader-layout--narrow .reader-relations--empty .reader-relation-heading { display: none; }
.reader-layout--narrow .reader-relations--empty .reader-panel-owner { flex: 1; }
.reader-relation-heading { margin: 0; font: var(--td-font-title-small); }
.reader-relation-groups { min-width: 0; }
.reader-relation-group + .reader-relation-group { border-top: 1px solid var(--td-component-stroke); }
.reader-relation-group-toggle, .reader-relation-more {
  display: flex;
  align-items: center;
  border-radius: var(--td-radius-default);
  cursor: pointer;
  list-style: none;
  transition: background-color var(--app-motion-fast) ease-out;
}
.reader-relation-group-toggle::-webkit-details-marker, .reader-relation-more::-webkit-details-marker { display: none; }
.reader-relation-group-toggle { min-height: 36px; gap: var(--td-comp-margin-xs); padding-inline: var(--td-comp-paddingLR-xs); font-weight: 600; }
.reader-relation-group-toggle:hover, .reader-relation-more:hover { background: var(--td-bg-color-container-hover); }
.reader-relation-group-toggle:focus-visible, .reader-relation-more:focus-visible, .reader-relation-title:focus-visible {
  outline: 2px solid var(--td-brand-color);
  outline-offset: -2px;
}
.reader-relation-count { margin-inline-start: auto; color: var(--td-text-color-secondary); font-weight: 400; font-variant-numeric: tabular-nums; }
.reader-relation-chevron { flex: none; transition: transform var(--app-motion-fast) ease-out; }
.reader-relation-group[open] > .reader-relation-group-toggle .reader-relation-chevron { transform: rotate(90deg); }
.reader-relation-list { list-style: none; padding: 0 0 var(--td-comp-paddingTB-xs); margin: 0; }
.reader-relation-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  gap: 0 var(--td-comp-margin-xs);
  padding-inline: var(--td-comp-paddingLR-xs);
}
.reader-relation-title {
  appearance: none;
  background: transparent;
  border: 0;
  border-radius: var(--td-radius-default);
  color: var(--td-brand-color-7);
  cursor: pointer;
  font: inherit;
  min-width: 0;
  min-height: 32px;
  overflow-wrap: anywhere;
  padding: 4px 6px;
  text-align: start;
}
.reader-relation-title > span { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; }
.reader-relation-title:not(:disabled):hover { text-decoration: underline; }
.reader-relation-title:disabled { color: var(--td-text-color-disabled); cursor: default; }
.reader-relation-actions { display: contents; }
.reader-relation-more { grid-column: 2; grid-row: 1; width: 32px; height: 32px; justify-content: center; }
.reader-relation-actions-body {
  grid-column: 1 / -1;
  grid-row: 3;
  display: grid;
  justify-items: start;
  gap: 4px;
  padding: var(--td-comp-paddingTB-xs) var(--td-comp-paddingLR-s);
  background: var(--td-bg-color-secondarycontainer);
  border-radius: var(--td-radius-default);
}
.reader-relation-actions-body :deep(.t-button) { max-width: 100%; min-height: 24px; height: auto; white-space: normal; text-align: start; }
.reader-relation-record:empty { display: none; }
.reader-relation-record { min-width: 0; overflow-wrap: anywhere; color: var(--td-text-color-secondary); }
.reader-relation-direction { grid-column: 1; grid-row: 2; color: var(--td-text-color-secondary); padding: 0 6px 4px; overflow-wrap: anywhere; }
@media (prefers-reduced-motion: reduce) {
  .reader-relation-group-toggle, .reader-relation-more, .reader-relation-chevron { transition: none; }
}
.reader-panes { display: grid; grid-template: minmax(0, 1fr) / minmax(0, 1fr); gap: var(--td-comp-margin-s); min-height: 0; }
.reader-panes--compare { position: relative; grid-template-columns: minmax(0, var(--reader-split)) minmax(0, var(--reader-rest)); }
.reader-panes--compare > :deep(.panel-resize-handle) { position: absolute; grid-column: 1; grid-row: 1; right: 0; }
@media (max-width: 760px) { .reader-page { padding: 16px 20px; } .reader-search__actions :deep(.t-button) { flex: 1 1 auto; } }
</style>

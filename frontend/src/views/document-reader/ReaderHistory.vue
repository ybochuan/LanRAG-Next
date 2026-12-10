<template>
  <div class="reader-history" :aria-busy="loading">
    <div class="reader-history__heading">
      <h3>{{ $t(mode === 'history' ? 'reader.groups.history' : 'workbench.lineage.modeProvenance') }}</h3>
      <t-radio-group v-if="mode === 'sources'" v-model="sourceMode" size="small" :aria-label="$t('workbench.lineage.viewTabsAria')">
        <t-radio-button value="provenance">{{ $t('workbench.lineage.modeProvenance') }}</t-radio-button>
        <t-radio-button value="renditions">{{ $t('workbench.lineage.modeRenditions') }}</t-radio-button>
      </t-radio-group>
    </div>
    <t-loading v-if="loading" size="small" :text="$t(isLiteProduct ? 'workbench.common.loading' : 'workbench.lineage.loading')" />
    <t-alert v-else-if="error" theme="warning">{{ $t(`reader.error.${error}`) }}
      <t-button variant="text" size="small" @click="retry++">{{ $t('workbench.common.retry') }}</t-button>
    </t-alert>
    <template v-else>
      <t-alert v-if="partial" theme="warning">
        {{ $t('reader.partialData') }}
        <span v-if="partialError">{{ $t(`reader.error.${partialError}`) }}</span>
        <t-button variant="text" size="small" @click="retry++">{{ $t('workbench.common.retry') }}</t-button>
      </t-alert>
      <section v-if="family" class="reader-history__section">
        <h4 v-if="doc.version || doc.kind">{{ $t('reader.currentFamilyContext') }}</h4>
        <div class="reader-history__family-row">
          <strong class="reader-history__family" :title="family.label">{{ family.label }}</strong>
          <t-tag v-if="publishedTitle" theme="success" variant="light" :title="publishedTitle">{{ $t('reader.currentPublished') }}</t-tag>
        </div>
        <t-alert v-if="!publishedTitle && (!family.published_document_id || family.published_head_availability === 'missing')" theme="info">{{ $t('reader.noPublished') }}</t-alert>
        <ol v-if="steps.length" class="reader-history__list" role="list">
          <li v-for="step in steps" :key="step.id" class="reader-history__step">
            <div class="reader-history__step-title" :title="replacementTitle(step)">{{ replacementTitle(step) }}</div>
            <div class="reader-history__meta">
              <span>{{ $t('workbench.familyUi.effectiveAt', { date: formatDate(step.effective_at) }) }}</span>
              <t-tag size="small" variant="light">{{ replacementStatus(step.status) }}</t-tag>
              <t-button v-if="step.status === 'applied' && readerID(step.old_document_id) && readerID(step.new_document_id)" size="small" variant="outline"
                @click="emit('compare', { kb: doc.kb, id: step.old_document_id }, { kb: doc.kb, id: step.new_document_id })">{{ $t('reader.compareCurrentFiles') }}</t-button>
            </div>
          </li>
        </ol>
        <t-alert v-if="replacementError" theme="warning">{{ $t(`reader.error.${replacementError}`) }}</t-alert>
        <div v-if="moreReplacements">
          <t-button variant="outline" size="small" :loading="loadingReplacements" :disabled="loadingReplacements"
            @click="loadMoreReplacements">{{ $t(replacementError ? 'workbench.common.retry' : 'common.loadMore') }}</t-button>
        </div>
      </section>
      <t-alert v-if="graphTruncated || graph?.truncated" theme="info">{{ $t('reader.truncatedData') }}</t-alert>
      <section v-if="nodes.length" class="reader-history__section">
        <h4>{{ $t(mode === 'history' ? 'workbench.lineage.modeVersion' : 'workbench.lineage.nodeListAria') }}</h4>
        <ul class="reader-history__list" role="list">
          <li v-for="node in nodes" :key="node.id" class="reader-history__node">
            <span class="reader-history__node-name" :title="nodeName(node)">{{ nodeName(node) }}</span>
            <span v-if="node.created_at" class="reader-history__meta">{{ formatDate(node.created_at) }}</span>
            <t-button v-if="node.type === 'document_version' && node.document_id" variant="text" size="small"
              @click="emit('open', { kb: doc.kb, id: node.document_id, version: node.id })">{{ $t('reader.versionRecord') }}</t-button>
          </li>
        </ul>
      </section>
      <t-collapse v-if="edges.length" class="reader-history__details">
        <t-collapse-panel :header="$t('reader.historyDetails')">
          <ul class="reader-history__list" role="list">
            <li v-for="edge in edges" :key="edge.id" class="reader-history__edge">{{ edgeText(edge) }}</li>
          </ul>
        </t-collapse-panel>
      </t-collapse>
      <t-empty v-if="!partial && !graphTruncated && !graph?.truncated && !nodes.length && !family" :description="$t('reader.noHistory')" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { documentDetail } from '@/api/lifecycle'
import { replacements, workspace, type BusinessFamily, type FamilyReplacement } from '@/api/families'
import { loadLineageGraph, type LineageEdge, type LineageGraph, type LineageNode } from '@/api/lineage'
import { isPackagedDesktop } from '@/api/modelSupervisor'
import { useDocumentReaderStore } from '@/stores/documentReader'
import { statusLabel } from '../business/model'
import { edgeLabelKeys, typeLabelKeys } from '../lineage/model'
import { readerID, readerKey, type ReaderDocument } from './model'
import { ReaderError, readerError, readerMetadata, readerTitles } from './readerApi'

type Replacement = FamilyReplacement & { new_version_node_id?: string }
// The existing timeline API returns a bare array with a fixed page size of 20.
const replacementPageSize = 20
const props = defineProps<{ doc: ReaderDocument; mode: 'history' | 'sources' }>()
const emit = defineEmits<{ open: [doc: ReaderDocument]; compare: [left: ReaderDocument, right: ReaderDocument] }>()
const { t, locale } = useI18n()
const session = useDocumentReaderStore()
const isLiteProduct = isPackagedDesktop()
const sourceMode = ref<'provenance' | 'renditions'>('provenance')
const retry = ref(0)
const loading = ref(false)
const error = ref<ReturnType<typeof readerError>>()
const partialError = ref<ReturnType<typeof readerError>>()
const graphTruncated = ref(false)
const graph = shallowRef<LineageGraph>()
const family = shallowRef<BusinessFamily>()
const rawSteps = shallowRef<Replacement[]>([])
const moreReplacements = ref(false)
const loadingReplacements = ref(false)
const replacementError = ref<ReturnType<typeof readerError>>()
const appendedSteps = shallowRef<Replacement[]>([])
const appendedLabels = shallowRef(new Map<string, string>())
let replacementPage = 1
let historySignal: AbortSignal | undefined
const partial = ref(false)
const titles = shallowRef(new Map<string, string>())
const title = (id: string) => titles.value.get(id) || t('reader.versionRecord')
const publishedID = computed(() => family.value?.published_head_availability !== 'missing' ? family.value?.published_document_id : undefined)
const publishedTitle = computed(() => publishedID.value ? titles.value.get(publishedID.value) : undefined)
const steps = computed(() => [
  ...rawSteps.value.filter(step => titles.value.has(step.old_document_id) && titles.value.has(step.new_document_id)),
  ...appendedSteps.value,
])
const nodes = computed(() => {
  const data = graph.value
  if (!data) return []
  const versions = data.nodes.filter(node => sameKB(node, props.doc.kb) && node.type === 'document_version' && titles.value.has(node.document_id))
  if (data.mode === 'provenance') return [...versions, ...data.nodes.filter(node => sameKB(node, props.doc.kb) && !!typeLabelKeys[node.type] && node.type !== 'document_version' && !node.document_id)]
  if (data.mode !== 'renditions') return versions
  const versionIDs = new Set(versions.map(node => node.id))
  const artifactIDs = new Set(data.edges.filter(edge => edge.type === 'rendition_of' && versionIDs.has(edge.to)).map(edge => edge.from))
  return [...versions, ...data.nodes.filter(node => sameKB(node, props.doc.kb) && node.type === 'parser_artifact' && artifactIDs.has(node.id))]
})
const nodeMap = computed(() => new Map(nodes.value.map(node => [node.id, node])))
const edges = computed(() => (graph.value?.edges || []).filter(edge => nodeMap.value.has(edge.from) && nodeMap.value.has(edge.to)))

function sameKB(node: LineageNode, kb: string) {
  return !node.knowledge_base_id || node.knowledge_base_id === kb
}

watch(() => [readerKey(props.doc), props.mode, sourceMode.value, session.scope, retry.value] as const, async (_, __, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  const { signal } = controller
  historySignal = signal
  const { doc, mode } = props
  const graphMode = mode === 'history' ? 'version-ancestry' : sourceMode.value
  graph.value = undefined
  graphTruncated.value = false
  family.value = undefined
  rawSteps.value = []
  moreReplacements.value = false
  loadingReplacements.value = false
  replacementError.value = undefined
  appendedSteps.value = []
  appendedLabels.value = new Map()
  replacementPage = 1
  titles.value = new Map()
  partial.value = false
  partialError.value = undefined
  error.value = undefined
  loading.value = true
  try {
    await readerMetadata(doc)
    signal.throwIfAborted()
    const [ancestry, governance] = await Promise.allSettled([
      isLiteProduct ? Promise.resolve({ graph: undefined, rootLookupTruncated: false }) : loadVersionGraph(doc, graphMode, signal),
      mode === 'history' ? documentDetail(doc.kb, doc.id, true) : Promise.resolve(undefined),
    ])
    signal.throwIfAborted()
    if (ancestry.status === 'fulfilled') {
      graph.value = ancestry.value.graph
      graphTruncated.value = ancestry.value.rootLookupTruncated
    } else if (mode === 'sources' || governance.status === 'rejected') {
      throw ancestry.reason
    } else {
      setPartial(ancestry.reason)
    }
    if (governance.status === 'rejected') setPartial(governance.reason)
    const familyID = governance.status === 'fulfilled' ? governance.value?.business_family?.id : undefined
    if (familyID) await loadFamily(doc.kb, familyID, signal)
    signal.throwIfAborted()
    const ids = [publishedID.value, ...rawSteps.value.flatMap(step => [step.old_document_id, step.new_document_id]),
      ...(graph.value?.nodes || []).filter(node => sameKB(node, doc.kb) && node.type === 'document_version').map(node => node.document_id)]
      .filter((id): id is string => !!id)
    if (ids.length) {
      const authorized = await readerTitles(doc.kb, ids)
      signal.throwIfAborted()
      titles.value = authorized
      if (ids.some(id => !authorized.has(id))) partial.value = true
    }
  } catch (reason) { if (!signal.aborted) error.value = readerError(reason) }
  finally { if (!signal.aborted) loading.value = false }
}, { immediate: true, flush: 'sync' })

async function loadVersionGraph(doc: ReaderDocument, mode: 'version-ancestry' | 'provenance' | 'renditions', signal: AbortSignal) {
  let root = doc.version
  if (!root && mode !== 'renditions') {
    // Ancestry and provenance are rooted at observation nodes. The scoped
    // relations view accepts a native document ID and returns its observations.
    const index = await loadLineageGraph(doc.kb, 'relations', doc.id)
    signal.throwIfAborted()
    root = index.nodes.find(node => node.type === 'document_version' && sameKB(node, doc.kb) && node.document_id === doc.id && node.current)?.id
    if (!root) return { rootLookupTruncated: index.truncated }
  }
  const result = await loadLineageGraph(doc.kb, mode, root || doc.id)
  signal.throwIfAborted()
  if (root && (mode !== 'renditions' || result.nodes.length > 0) && !result.nodes.some(node =>
    node.id === root && node.type === 'document_version' && node.document_id === doc.id && sameKB(node, doc.kb) &&
    (doc.version || node.current))) throw new ReaderError('stale')
  return { graph: result, rootLookupTruncated: false }
}

async function loadFamily(kb: string, id: string, signal: AbortSignal) {
  const [info, history] = await Promise.allSettled([workspace(kb, id, 'members', 1), replacements(kb, id, 1)])
  signal.throwIfAborted()
  if (info.status === 'rejected') return setPartial(info.reason)
  if (info.value.family.business_family_id !== id) return setPartial(new ReaderError('stale'))
  family.value = info.value.family
  if (history.status === 'rejected') return setPartial(history.reason)
  if (history.value.some(step => step.business_family_id !== id)) return setPartial(new ReaderError('stale'))
  rawSteps.value = history.value.map(normalizeReplacement)
  moreReplacements.value = history.value.length === replacementPageSize
}

function normalizeReplacement(step: Replacement): Replacement {
  return { ...step, old_version_node_id: readerID(step.old_version_node_id) || '', new_version_node_id: readerID(step.new_version_node_id) }
}

async function loadMoreReplacements() {
  const signal = historySignal
  const id = family.value?.business_family_id
  if (props.mode !== 'history' || !signal || signal.aborted || !id || loading.value || error.value ||
    !moreReplacements.value || loadingReplacements.value) return
  const { kb, id: documentId } = props.doc
  const page = replacementPage + 1
  loadingReplacements.value = true
  replacementError.value = undefined
  try {
    const detail = await documentDetail(kb, documentId, true)
    signal.throwIfAborted()
    if (detail?.business_family?.id !== id) throw new ReaderError('stale')
    const rows = await replacements(kb, id, page)
    signal.throwIfAborted()
    if (rows.some(step => step.business_family_id !== id)) throw new ReaderError('stale')

    const seen = new Set(steps.value.map(step => step.id))
    const fresh = rows.filter(step => {
      if (seen.has(step.id)) return false
      seen.add(step.id)
      return true
    })
    if (fresh.length) {
      const verified = await readerTitles(kb, fresh.flatMap(step => [step.old_document_id, step.new_document_id]))
      signal.throwIfAborted()
      // Do not fall back to cached titles for an endpoint omitted by this request.
      const readable: Replacement[] = []
      const labels = new Map(appendedLabels.value)
      for (const step of fresh) {
        const oldTitle = verified.get(step.old_document_id)
        const newTitle = verified.get(step.new_document_id)
        if (oldTitle === undefined || newTitle === undefined) continue
        labels.set(step.id, `${oldTitle} → ${newTitle}`)
        readable.push(normalizeReplacement(step))
      }
      appendedLabels.value = labels
      appendedSteps.value = [...appendedSteps.value, ...readable]
      if (readable.length !== fresh.length) partial.value = true
    }
    replacementPage = page
    moreReplacements.value = rows.length === replacementPageSize
  } catch (reason) { if (!signal.aborted) replacementError.value = readerError(reason) }
  finally { if (!signal.aborted) loadingReplacements.value = false }
}

function replacementTitle(step: Replacement) {
  return appendedLabels.value.get(step.id) ?? `${title(step.old_document_id)} → ${title(step.new_document_id)}`
}

function setPartial(reason: unknown) {
  partial.value = true
  const code = readerError(reason)
  if (code === 'forbidden' || code === 'stale') partialError.value = code
}

function formatDate(value: string) {
  const date = new Date(value)
  return Number.isFinite(date.getTime()) ? date.toLocaleDateString(locale.value, { year: 'numeric', month: 'numeric', day: 'numeric' }) : ''
}
function replacementStatus(state: string) {
  return state === 'applied' ? t('workbench.familyUi.statusApplied') : statusLabel(state, t)
}
function nodeName(node: LineageNode) {
  const type = typeLabelKeys[node.type]
  return [node.document_id ? title(node.document_id) : '', type ? t(type) : '', node.sequence || ''].filter(Boolean).join(' · ')
}
function edgeText(edge: LineageEdge) {
  const source = nodeMap.value.get(edge.from)
  const target = nodeMap.value.get(edge.to)
  if (!source || !target) return ''
  const label = edgeLabelKeys[edge.type]
  return [nodeName(source), label ? t(label) : '', nodeName(target)].filter(Boolean).join(' → ')
}
</script>

<style scoped>
.reader-history { display: grid; gap: var(--td-comp-margin-m); min-width: 0; overflow-wrap: anywhere; }
.reader-history__heading { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: var(--td-comp-margin-s); min-width: 0; }
h3, h4, p { margin: 0; }
h3 { font-size: var(--td-font-size-title-medium); }
h4 { color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-medium); }
.reader-history__section { display: grid; gap: var(--td-comp-margin-s); min-width: 0; }
.reader-history__family-row { display: flex; align-items: center; gap: var(--td-comp-margin-xs); min-width: 0; }
.reader-history__family { flex: 1 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--td-font-size-body-medium); }
.reader-history__list { display: grid; gap: var(--td-comp-margin-s); padding: 0; margin: 0; list-style: none; min-width: 0; }
.reader-history__step { display: grid; gap: 4px; min-width: 0; padding-block: var(--td-comp-paddingTB-xs); border-top: 1px solid var(--td-component-stroke); }
.reader-history__step:first-child { padding-block-start: 0; border-top: 0; }
.reader-history__step-title { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; overflow-wrap: anywhere; color: var(--td-text-color-primary); font-size: var(--td-font-size-body-medium); }
.reader-history__meta { display: flex; flex-wrap: wrap; align-items: center; gap: var(--td-comp-margin-xs); color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-small); }
.reader-history__node, .reader-history__edge { display: flex; flex-wrap: wrap; align-items: center; gap: var(--td-comp-margin-xs); min-width: 0; font-size: var(--td-font-size-body-medium); }
.reader-history__node-name { flex: 1 1 10rem; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>

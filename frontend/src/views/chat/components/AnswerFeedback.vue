<template>
  <div v-if="target" class="answer-feedback" :class="{ 'answer-feedback--inline': inline }">
    <t-button size="small" :variant="inline?'outline':'text'" :shape="inline?'round':'rectangle'" @click="open" :title="t('chat.answerFeedback.title')" :aria-label="t('chat.answerFeedback.title')">
      <template #icon><t-icon name="chat" /></template><template v-if="!inline">{{ t('chat.answerFeedback.title') }}</template>
    </t-button>
    <t-dialog v-model:visible="visible" :header="t('chat.answerFeedback.title')" :footer="false" attach="body"
      width="min(520px, calc(100vw - 32px))" :close-btn="!sending" :close-on-overlay-click="false"
      :close-on-esc-keydown="!sending" destroy-on-close>
      <form class="answer-feedback-form" @submit.prevent="submit">
        <div v-if="previewLoading" class="answer-feedback-loading" role="status">
          <t-loading size="small" :loading="true" /> {{ t('chat.answerFeedback.loadingPreview') }}
        </div>
        <template v-if="snapshot">
          <div v-if="snapshot.citation_choices_unavailable" role="status">{{ t('chat.answerFeedback.sourcesUnavailable') }} <t-button variant="text" size="small" :disabled="locked || previewLoading" @click="refreshChoices">{{ t('common.retry') }}</t-button></div>
          <fieldset class="feedback-ratings">
            <legend>{{ t('chat.answerFeedback.rating') }}</legend>
            <t-radio-group v-model="rating" @change="changeMode" variant="default-filled" :options="ratingOptions" :disabled="locked" />
          </fieldset>
          <template v-if="rating === 'correction'">
            <fieldset v-if="groups.size" class="feedback-ratings">
              <legend>{{ t('chat.answerFeedback.chooseSource') }}</legend>
              <t-radio-group :value="chosen" @change="choose(String($event))" :disabled="locked" class="citation-options">
                <div v-for="[lib, items] in groups" :key="lib" class="citation-group">
                  <span class="subtle">{{ lib }}</span>
                  <t-radio v-for="item in items" :key="item.selection_handle" :value="item.selection_handle">
                    <span class="citation-copy">
                      <span class="citation-title">[{{ item.reference_index }}] {{ item.document_title }}</span>
                      <small v-if="item.location_label || item.version_label" class="citation-meta">{{ [item.location_label, item.version_label].filter(Boolean).join(' · ') }}</small>
                    </span>
                  </t-radio>
                </div>
              </t-radio-group>
            </fieldset>
            <p v-if="noExact && !error && !snapshot.citation_choices_unavailable" role="status">{{ t('chat.answerFeedback.noExact') }}</p>
            <p v-if="sourceLoading" role="status">{{ t('chat.answerFeedback.loadingPreview') }}</p>
            <div v-if="receipt || alreadySent" role="status">
              {{ t('chat.answerFeedback.received') }}
              <router-link v-if="receipt?.review_knowledge_base_id && receipt.id"
                :to="{name:'documents', query:{kb:receipt.review_knowledge_base_id, view:'feedback-materials',feedbackTab:'review',record:receipt.id}}">{{ t('chat.answerFeedback.openReview') }}</router-link>
            </div>
            <div v-else-if="scoped?.selected_citation" class="answer-feedback-excerpt">
              <strong>{{ t('chat.answerFeedback.toReview', {kb: scoped.selected_citation.knowledge_base_name}) }}</strong>
              <p>{{ scoped.selected_citation.excerpt }}</p>
            </div>
          </template>
          <template v-else>
            <p v-if="!choices.length && !snapshot.citation_choices_unavailable" role="status">{{ t('chat.answerFeedback.noExact') }}</p>
            <p v-if="submitted" role="status">{{ t('chat.answerFeedback.sent') }}</p>
            <label v-if="rating === 'dislike' && !submitted" class="feedback-field">
              {{ t('chat.answerFeedback.reason') }}
              <t-select v-model="reason" :options="reasonOptions" :disabled="locked" clearable />
            </label>
            <t-alert v-if="snapshot.snapshot_restricted" theme="info" :message="t('chat.answerFeedback.restricted')" />
            <details v-else-if="!submitted" class="answer-feedback-excerpt">
              <summary>{{ t('chat.answerFeedback.sharedExcerpt') }}</summary>
              <p v-if="snapshot.question"><strong>{{ t('chat.answerFeedback.question') }}</strong> {{ snapshot.question }}</p>
              <p v-if="snapshot.answer_excerpt"><strong>{{ t('chat.answerFeedback.answer') }}</strong> {{ snapshot.answer_excerpt }}</p>
              <small v-if="snapshot.question_truncated || snapshot.answer_truncated">{{ t('chat.answerFeedback.truncated') }}</small>
              <small>{{ t('chat.answerFeedback.sharedHint') }}</small>
            </details>
          </template>
          <label v-if="rating === 'correction' ? scoped?.selected_citation && !alreadySent : !snapshot.snapshot_restricted && !submitted" class="feedback-field">
            {{ t(requiresText ? 'chat.answerFeedback.detailsRequired' : 'chat.answerFeedback.details') }}
            <t-textarea v-model="details" :autosize="{ minRows: 3, maxRows: 7 }" :maxlength="16000"
              :aria-required="requiresText" :aria-invalid="error === 'chat.answerFeedback.invalid'" :disabled="locked" @update:model-value="clearValidation" />
          </label>
        </template>
        <div v-if="error" ref="errorSummary" tabindex="-1" role="alert">
          <t-alert theme="warning" :message="t(error)" />
          <t-button v-if="error === 'chat.answerFeedback.previewFailed'" size="small" variant="text" @click="retryPreview">{{ t('common.retry') }}</t-button>
        </div>
        <div class="answer-feedback-actions">
          <t-button type="button" variant="outline" :disabled="sending" @click="visible = false">{{ t('common.close') }}</t-button>
          <t-button type="submit" theme="primary" :loading="sending" :disabled="sending || !snapshot || previewLoading || (rating==='correction' ? !scoped || alreadySent || sourceLoading : submitted)">
            {{ t(intent ? 'chat.answerFeedback.retryButton' : 'chat.answerFeedback.send') }}
          </t-button>
        </div>
      </form>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  captureAnswerFeedback, previewAnswerFeedback, type AnswerFeedbackPayload,
  type AnswerFeedbackRating, type AnswerFeedbackReason, type AnswerFeedbackSnapshot, type FeedbackCitationChoice, type BusinessResult,
} from '@/api/business'
import { persistedAssistantId, type ChatMessage } from '@/utils/steerStreamFork'

import type { ReferenceSourceTarget, KnowledgeReferenceLike } from '@/utils/referenceSources'
const props = defineProps<{ message?: ChatMessage; sessionId: string; inline?: boolean; source?: ReferenceSourceTarget | null }>()
const { t } = useI18n()
const target = computed(() => {
  const message = props.message
  if (!props.sessionId || !message?.is_completed || message.steerForked) return
  if (message.role && message.role !== 'assistant') return
  if (typeof message.content !== 'string' || !message.content.trim()) return
  const messageId = persistedAssistantId(message)
  if (messageId) return { sessionId: props.sessionId, messageId }
})

interface Submission {
  sessionId: string
  messageId: string
  payload: AnswerFeedbackPayload
}
const intent = shallowRef<Submission>()
const snapshot = shallowRef<AnswerFeedbackSnapshot>()
const visible = ref(false)
const previewLoading = ref(false)
const sending = ref(false)
const submitted = ref(false)
const rating = ref<AnswerFeedbackRating>('correction')
const reason = ref<AnswerFeedbackReason | ''>('')
const details = ref('')
const error = ref('')
const errorSummary = ref<HTMLElement>()
const choices = computed(() => snapshot.value?.citation_choices || [])
const groups = computed(() => {
  const result = new Map<string, FeedbackCitationChoice[]>()
  for (const row of choices.value) {
    const group = result.get(row.knowledge_base_name)
    if (group) group.push(row)
    else result.set(row.knowledge_base_name, [row])
  }
  return result
})
const chosen = ref('')
const scoped = shallowRef<AnswerFeedbackSnapshot>()
const receipt = shallowRef<BusinessResult>()
const noExact = ref(false)
const sourceLoading = ref(false)
const alreadySent = computed(() => !!receipt.value || scoped.value?.selected_citation?.submission_state === 'submitted' || choices.value.some(c => c.selection_handle === chosen.value && c.submission_state === 'submitted'))
let reopenHandle: string | undefined
let sourceRequest = 0
let previewRequest = 0
const encoder = new TextEncoder()
const locked = computed(() => sending.value || Boolean(intent.value))
const requiresText = computed(() => rating.value === 'correction' || rating.value === 'supplement')
const ratingOptions = computed(() => [
  { value: 'like', label: t('chat.answerFeedback.like') },
  { value: 'dislike', label: t('chat.answerFeedback.dislike') },
  ...(choices.value.length || props.source ? [
    { value: 'correction', label: t('chat.answerFeedback.fixCitation') },
  ] : []),
])
const reasonOptions = computed(() => [
  { value: 'inaccurate', label: t('chat.answerFeedback.inaccurate') },
  { value: 'incomplete', label: t('chat.answerFeedback.incomplete') },
  { value: 'missing_sources', label: t('chat.answerFeedback.missingSources') },
  { value: 'other', label: t('chat.answerFeedback.other') },
])

watch(() => [target.value?.sessionId, target.value?.messageId] as const, (current, previous) => {
  if (current.every((value, index) => value === previous[index])) return
  previewRequest++
  reopenHandle = undefined
  resetSource()
  intent.value = snapshot.value = undefined
  visible.value = previewLoading.value = sending.value = submitted.value = false
  rating.value = 'correction'
  reason.value = details.value = error.value = ''
}, { flush: 'sync' })

function clearValidation() {
  if (error.value === 'chat.answerFeedback.invalid') error.value = ''
}

function showError(key: string) {
  error.value = key
  void nextTick(() => errorSummary.value?.focus())
}

function responseStatus(failure: unknown) {
  const response = failure as { $httpStatus?: number; status?: number } | undefined
  return response?.$httpStatus ?? response?.status
}

async function loadPreview() {
  const answer = target.value
  if (!answer) return
  const request = ++previewRequest
  previewLoading.value = true
  error.value = ''
  try {
    const value = await previewAnswerFeedback(answer.sessionId, answer.messageId)
    if (request !== previewRequest) return
    if (!value.snapshot_digest || !/^[a-f0-9]{64}$/.test(value.snapshot_digest)) {
      showError('chat.answerFeedback.previewFailed')
      return
    }
    snapshot.value = value
    if (reopenHandle) {
      const handle = reopenHandle
      reopenHandle = undefined
      const pending = intent.value
      if (!pending || !choices.value.some(c=>c.selection_handle===handle)) {
        intent.value = undefined
        forgetSource(handle)
        return
      }
      await choose(handle, true)
      if (request !== previewRequest || intent.value !== pending) return
      if (alreadySent.value || scoped.value?.snapshot_digest !== pending.payload.snapshot_digest) {
        intent.value = undefined
        if (!alreadySent.value && scoped.value) showError('chat.answerFeedback.conflict')
      } else details.value = pending.payload.text || ''
    } else if (props.source) {
      rating.value = 'correction'
      const raw = props.message?.knowledge_references
      const refs: KnowledgeReferenceLike[] = Array.isArray(raw) ? raw : []
      const matches = choices.value.filter(c => {
        const r = refs[c.reference_index-1], s = props.source
        return !!r && !!s?.chunkId && r.id === s.chunkId && r.knowledge_id === s.knowledgeId &&
          !!s.knowledgeBaseId && r.knowledge_base_id === s.knowledgeBaseId
      })
      if (matches.length === 1) await choose(matches[0]!.selection_handle)
      else noExact.value = true
    } else if (choices.value.length && rating.value === 'correction') {
      if (choices.value.length === 1) await choose(choices.value[0]!.selection_handle)
    } else if (!choices.value.length && requiresText.value) rating.value = 'dislike'
  } catch (failure) {
    if (request !== previewRequest) return
    const status = responseStatus(failure)
    showError(status === 403 || status === 404 ? 'chat.answerFeedback.unavailable' : 'chat.answerFeedback.previewFailed')
  } finally {
    if (request === previewRequest) previewLoading.value = false
  }
}

function resetSource() {
  sourceRequest++
  scoped.value = receipt.value = undefined
  chosen.value = details.value = ''
  sourceLoading.value = noExact.value = false
}
function changeMode() {
  if (locked.value) return
  resetSource()
  reason.value = error.value = ''
  if (rating.value === 'correction' && !props.source && choices.value.length === 1) void choose(choices.value[0]!.selection_handle)
}
async function choose(handle: string, restoring = false) {
  const answer = target.value
  if (!answer || (locked.value && !restoring) || !choices.value.some(c=>c.selection_handle===handle)) return
  resetSource()
  chosen.value = handle
  error.value = ''
  const request = sourceRequest
  sourceLoading.value = true
  try {
    const value = await previewAnswerFeedback(answer.sessionId, answer.messageId, handle)
    if (request !== sourceRequest) return
    if (!value.snapshot_digest || !/^[a-f0-9]{64}$/.test(value.snapshot_digest) || value.selected_citation?.selection_handle !== handle || !value.selected_citation.excerpt) {
      showError('chat.answerFeedback.previewFailed')
      return
    }
    scoped.value = value
  } catch (failure) {
    if (request !== sourceRequest) return
    if ([403,404,409].includes(responseStatus(failure) || 0)) forgetSource(handle)
    else showError('chat.answerFeedback.previewFailed')
  } finally {
    if (request === sourceRequest) sourceLoading.value = false
  }
}
function forgetSource(handle: string) {
  resetSource()
  if (snapshot.value) snapshot.value = {snapshot_digest: snapshot.value.snapshot_digest, snapshot_restricted: true, citation_choices: choices.value.filter(c => c.selection_handle !== handle)}
  noExact.value = true
  showError('chat.answerFeedback.sourceLost')
}
function refreshChoices() {
  resetSource()
  snapshot.value = undefined
  void loadPreview()
}
function retryPreview() {
  if (reopenHandle) void loadPreview()
  else if (chosen.value && snapshot.value) void choose(chosen.value)
  else void loadPreview()
}
function open() {
  visible.value = true
  if (intent.value?.payload.selection_handle) {
    reopenHandle = intent.value.payload.selection_handle
    resetSource()
    snapshot.value = undefined
    void loadPreview()
  } else if (!intent.value) {
    resetSource()
    snapshot.value = undefined
    void loadPreview()
  }
}

async function submit() {
  const answer = target.value
  const isCitation = rating.value === 'correction'
  const preview = isCitation ? scoped.value : snapshot.value
  if (sending.value || (isCitation ? alreadySent.value || !chosen.value : submitted.value) || !answer || !preview?.snapshot_digest) return
  if (!intent.value) {
    const text = preview.snapshot_restricted ? '' : details.value.trim()
    if ((requiresText.value && !text) || encoder.encode(text).length > 16000) {
      showError('chat.answerFeedback.invalid')
      return
    }
    intent.value = {
      ...answer,
      payload: {
        operation_id: 'qa-feedback-' + crypto.getRandomValues(new Uint32Array(4)).join('-'),
        rating: rating.value,
        ...(isCitation ? {selection_handle: chosen.value} : {}),
        ...(text ? { text } : {}),
        ...(rating.value === 'dislike' && reason.value ? { reason: reason.value } : {}),
        snapshot_digest: preview.snapshot_digest,
      },
    }
  }

  const request = intent.value
  sending.value = true
  error.value = ''
  try {
    const result = await captureAnswerFeedback(request.sessionId, request.messageId, request.payload)
    if (intent.value !== request) return
    if (request.payload.selection_handle) {
      receipt.value = result
      details.value = ''
      if (snapshot.value) snapshot.value = {...snapshot.value, citation_choices: choices.value.map(c => c.selection_handle === request.payload.selection_handle ? {...c, submission_state:'submitted'} : c)}
    } else {
      submitted.value = true
      visible.value = false
    }
  } catch (failure) {
    if (intent.value !== request) return
    const status = responseStatus(failure)
    if (request.payload.selection_handle && (status===403 || status===404 || status===409)) {
      forgetSource(request.payload.selection_handle)
    } else if (status === 403 || status === 404) {
      showError('chat.answerFeedback.unavailable')
    } else if (status === 409) {
      showError('chat.answerFeedback.conflict')
      snapshot.value = undefined
    } else if (status === 400 || status === 413) {
      showError('chat.answerFeedback.invalid')
    } else {
      showError('chat.answerFeedback.retry')
      return
    }
  } finally {
    if (intent.value === request) {
      sending.value = false
      if (error.value !== 'chat.answerFeedback.retry') intent.value = undefined
    }
  }
}
</script>

<style scoped>
.answer-feedback { color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-small); }
.answer-feedback--inline { display: inline-flex; align-items: center; }
.answer-feedback__done { display: inline-flex; align-items: center; color: var(--td-success-color); }
.answer-feedback-form { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; }
.feedback-ratings { margin: 0; min-inline-size: 0; padding: 0; border: 0; }
.feedback-ratings legend { margin-block-end: 6px; padding: 0; }
.feedback-ratings :deep(.t-radio-group) { flex-wrap: wrap; }
.feedback-field { display: grid; gap: 6px; }
.answer-feedback-loading { display: flex; align-items: center; gap: 8px; }
.answer-feedback-excerpt {
  background: var(--td-bg-color-secondarycontainer);
  padding: 10px;
  border-radius: var(--td-radius-default);
  max-block-size: 180px;
  overflow: auto;
  overflow-wrap: anywhere;
}
.answer-feedback-excerpt summary { cursor: pointer; }
.answer-feedback-excerpt p { margin: 6px 0; white-space: pre-wrap; }
.answer-feedback-excerpt small { display: block; color: var(--td-text-color-secondary); }
.citation-options, .citation-group { display: grid; grid-template-columns: minmax(0, 1fr); gap: 6px; min-width: 0; }
.citation-group :deep(.t-radio) {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  align-items: start;
  column-gap: 8px;
  min-inline-size: 0;
  block-size: auto;
  margin: 0;
}
.citation-group :deep(.t-radio__input) { margin-block-start: 2px; }
.citation-group :deep(.t-radio__label) {
  min-inline-size: 0;
  margin: 0;
  white-space: normal;
  overflow-wrap: anywhere;
}
.citation-copy, .citation-title, .citation-meta { display: block; }
.citation-group .subtle { overflow-wrap: anywhere; }
.citation-meta, .citation-group .subtle { color: var(--td-text-color-secondary); }
.answer-feedback-actions { display: flex; gap: 8px; justify-content: flex-end; }
</style>

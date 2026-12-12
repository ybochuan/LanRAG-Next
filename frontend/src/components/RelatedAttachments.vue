<template>
  <section v-if="groups.length" class="related-attachments" :aria-label="t('chat.attachmentSection')">
    <h3 class="related-attachments__title">{{ t('chat.attachmentSection') }} · {{ total }}</h3>
    <div class="related-attachments__subtitle">{{ t('chat.attachmentScopeNote') }}</div>
    <component :is="group.folded ? 'details' : 'div'" v-for="group in groups" :key="group.folded ? 'more' : 'cited'">
      <summary v-if="group.folded" class="related-attachments__disclosure">{{ group.label }}</summary>
      <div v-else class="related-attachments__subtitle">{{ group.label }}</div>
      <ul class="related-attachments__list">
        <li v-for="item in group.items" :key="attachmentKey(item)" class="related-attachments__row">
          <t-icon name="file-attachment" class="related-attachments__icon" aria-hidden="true" />
          <div class="related-attachments__body">
            <div class="related-attachments__name" :title="item.original_filename || undefined">{{ displayName(item) }}</div>
            <div v-if="originalName(item)" class="related-attachments__meta">{{ t('chat.attachmentOriginalFile', { name: originalName(item) }) }}</div>
            <div v-if="item.parent_title" class="related-attachments__meta">{{ t('chat.attachmentParentTitle', { title: item.parent_title }) }}</div>
            <div class="related-attachments__meta">
              {{ item.sourceVersion ? t('chat.attachmentVersion', { version: item.sourceVersion }) : t('chat.attachmentVersionUnknown') }}
            </div>
            <div class="related-attachments__detail">
              <span v-if="referenceText(item)" class="related-attachments__meta">{{ referenceText(item) }}</span>
              <t-tag v-if="item.kind === 'supplement'" size="small" variant="light">{{ t('chat.supplementNotice') }}</t-tag>
              <t-tag v-else-if="item.mapping_status === 'candidate'" size="small" variant="light" theme="warning">{{ t('chat.attachmentCandidate') }}</t-tag>
              <t-tag v-else-if="item.mapping_status === 'manual' || item.mapping_status === 'confirmed'"
                size="small" variant="light" theme="default">{{ t('chat.attachmentBound') }}</t-tag>
              <t-tag v-else-if="item.mapping_status === 'template'" size="small" variant="light">{{ t('chat.attachmentTemplate') }}</t-tag>
              <span v-else class="related-attachments__meta">{{ t('chat.attachmentUnclear') }}</span>
            </div>
          </div>
          <t-button size="small" variant="outline" theme="primary" :aria-label="t('chat.attachmentDownload', { name: displayName(item) })"
            :loading="!!loading[attachmentKey(item)]" @click="download(item)">
            <template #icon><t-icon name="download" /></template>
            {{ downloadLabel(item) }}
          </t-button>
        </li>
      </ul>
    </component>
  </section>
</template>
<script setup lang="ts">
import { computed, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { answerAttachmentCards, attachmentKey, type RelatedAttachment } from '@/utils/relatedAttachments'
import { attachmentDownloadErrorKey, downloadRelatedAttachment } from '@/api/relatedAttachments'
const props = defineProps<{ session: any; answer?: string }>()
const { t } = useI18n()
const cards = computed(() => answerAttachmentCards(props.session, props.answer ?? props.session?.content ?? '', true))
const total = computed(() => cards.value.direct.length + cards.value.related.length)
const groups = computed(() => {
  const { direct, related } = cards.value
  const cited = direct.filter(item =>
    (item.mapping_status === 'manual' || item.mapping_status === 'confirmed') &&
    (item.reference_location?.trim() || item.reference_excerpt?.trim()))
  const rest = [...direct.filter(item => !cited.includes(item)), ...related]
  return [
    { folded: false, label: t('chat.attachmentCited'), items: cited },
    { folded: true, label: cited.length ? t('chat.otherAttachments', { count: rest.length }) : t('chat.browseAttachments', { count: rest.length }), items: rest },
  ].filter(group => group.items.length)
})
const loading = reactive<Record<string, boolean>>({})
function displayName(item: RelatedAttachment) {
  return item.display_name?.trim() || item.file_name
}
function originalName(item: RelatedAttachment) {
  const name = item.original_filename?.trim() || item.file_name.trim()
  return name === displayName(item) ? '' : name
}
function referenceText(item: RelatedAttachment) {
  const referenceTitle = item.reference_title?.trim()
  const location = item.reference_location?.trim()
  const title = referenceTitle === displayName(item) || referenceTitle === location ? '' : referenceTitle
  return [title, location || item.reference_excerpt?.trim()].filter(Boolean).join(' · ')
}
function downloadLabel(item: RelatedAttachment) {
  const extension = (item.original_filename || item.file_name).match(/\.([a-z0-9]{2,8})$/i)?.[1]
  return t('chat.attachmentDownload', { name: extension?.toUpperCase() || '' }).trim()
}
async function download(item: RelatedAttachment) {
  if (loading[attachmentKey(item)]) return
  loading[attachmentKey(item)] = true
  try { await downloadRelatedAttachment(item) }
  catch (error) { MessagePlugin.error(t(attachmentDownloadErrorKey(error))) }
  finally { loading[attachmentKey(item)] = false }
}
</script>
<style scoped>
.related-attachments { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; margin-top: 12px; min-width: 0; container-type: inline-size; }
.related-attachments__disclosure { color: var(--td-brand-color); cursor: pointer; padding-block: 4px; }
.related-attachments__title {
  color: var(--td-text-color-primary);
  margin: 0;
  font-size: var(--td-font-size-title-medium);
  font-weight: 600;
}
.related-attachments__subtitle, .related-attachments__meta {
  color: var(--td-text-color-secondary);
  font-size: var(--td-font-size-body-small);
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.related-attachments__list {
  min-width: 0;
  margin: 0;
  padding: 0;
  list-style: none;
  background: var(--td-bg-color-container);
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--td-radius-medium);
}
.related-attachments__row {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: start;
  column-gap: 10px;
  padding: 10px 12px;
}
.related-attachments__row + .related-attachments__row { border-top: 1px solid var(--td-component-stroke); }
.related-attachments__icon { margin-top: 3px; color: var(--td-text-color-secondary); font-size: 16px; }
.related-attachments__body { min-width: 0; }
.related-attachments__name {
  color: var(--td-text-color-primary);
  font-size: var(--td-font-size-body-medium);
  font-weight: 500;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.related-attachments__detail { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; margin-top: 2px; }
.related-attachments__detail .t-tag { max-width: 100%; }
.related-attachments__disclosure:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
.related-attachments__subtitle + .related-attachments__list { margin-top: 6px; }
@container (max-width: 420px) {
  .related-attachments__row { grid-template-columns: auto minmax(0, 1fr); row-gap: 8px; }
  .related-attachments__row > :last-child { grid-column: 2; justify-self: start; max-width: 100%; }
}
</style>

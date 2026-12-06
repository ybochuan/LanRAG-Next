<template>
  <div class="tag-filters" role="group" :aria-label="$t('workbench.list.tagFilterLabel')">
    <t-select v-model="ordinary" class="tag-filter-select" multiple filterable clearable
      :placeholder="$t('workbench.list.tagFilterOrdinary')" :aria-label="$t('workbench.list.tagFilterOrdinary')"
      :options="options.ordinary" :loading="loading" :disabled="loading || failed || busy" />
    <t-select v-model="state" class="tag-filter-select" multiple filterable clearable
      :placeholder="$t('workbench.list.tagFilterState')" :aria-label="$t('workbench.list.tagFilterState')"
      :options="options.state" :loading="loading" :disabled="loading || failed || busy" />
    <t-button theme="primary" :disabled="loading || failed || busy || !changed || selectionCount === 0 || selectionCount > 50"
      @click="apply">{{ $t('workbench.list.tagFilterApply') }}</t-button>
    <t-button variant="text" :disabled="busy || (!value && selectionCount === 0)"
      @click="clear">{{ $t('workbench.list.tagFilterClear') }}</t-button>
    <t-alert v-if="failed" theme="warning">
      {{ $t('workbench.list.tagFilterCatalogError') }}
      <t-button variant="text" size="small" @click="loadTags">{{ $t('workbench.common.retry') }}</t-button>
    </t-alert>
    <p v-else class="tag-filter-hint">{{ $t(selectionCount > 50 ? 'workbench.list.tagFilterLimit' : 'workbench.list.tagFilterHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listKnowledgeTags } from '@/api/knowledge-base'
import type { WorkbenchTagGroups } from '@/api/lifecycle'
import { describeTag } from '@/utils/tagDisplay'

const props = defineProps<{ scope: string; value?: WorkbenchTagGroups; busy: boolean }>()
const emit = defineEmits<{ apply: [groups?: WorkbenchTagGroups] }>()
const { t } = useI18n()
const ordinary = ref<string[]>([...(props.value?.ordinary ?? [])])
const state = ref<string[]>([...(props.value?.state ?? [])])
const selectionCount = computed(() => ordinary.value.length + state.value.length)
function sameTags(draft: string[], applied: readonly string[] = []) {
  return draft.length === applied.length && draft.every(id => applied.includes(id))
}
const changed = computed(() => !sameTags(ordinary.value, props.value?.ordinary) || !sameTags(state.value, props.value?.state))
const loading = ref(true)
const failed = ref(false)
const tags = ref<{ id: string; name: string }[]>([])
const options = computed(() => {
  const result: Record<'ordinary' | 'state', { label: string; value: string }[]> = { ordinary: [], state: [] }
  for (const tag of tags.value) {
    const display = describeTag(tag.name, t)
    const option = { label: display.label, value: tag.id }
    if (!display.governance) result.ordinary.push(option)
    else if (display.mapped && display.kind === 'lifecycle') result.state.push(option)
  }
  return result
})

async function loadTags() {
  loading.value = true
  failed.value = false
  const pageSize = 1000
  const found = new Map<string, { id: string; name: string }>()
  try {
    for (let page = 1; ; page++) {
      const response = await listKnowledgeTags(props.scope, { page, page_size: pageSize })
      const batch = response.data?.data
      if (!response.success || !Array.isArray(batch) || !Number.isInteger(response.data.total)) throw new Error()
      const before = found.size
      for (const tag of batch) found.set(String(tag.id), { id: String(tag.id), name: String(tag.name) })
      if (page * pageSize >= response.data.total) break
      if (found.size === before) throw new Error()
    }
    tags.value = [...found.values()]
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

function apply() {
  const groups: WorkbenchTagGroups = {}
  if (ordinary.value.length) groups.ordinary = [...ordinary.value]
  if (state.value.length) groups.state = [...state.value]
  emit('apply', groups)
}

function clear() {
  ordinary.value = []
  state.value = []
  if (props.value) emit('apply')
}

onMounted(loadTags)
</script>

<style scoped>
.tag-filters { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-bottom: 12px; }
.tag-filter-select { width: min(240px, 100%); }
.tag-filter-hint { flex-basis: 100%; margin: 0; color: var(--td-text-color-secondary); font-size: var(--td-font-size-body-small); }
</style>

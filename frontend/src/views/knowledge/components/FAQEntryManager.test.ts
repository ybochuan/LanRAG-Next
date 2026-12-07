import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import ts from 'typescript'

const component = readFileSync(new URL('./FAQEntryManager.vue', import.meta.url), 'utf8')
const start = component.indexOf('const loadEntries = ')
const end = component.indexOf('const handleCardSelect = ', start)
assert.ok(start >= 0 && end > start, 'FAQ pagination functions must be present')
const { outputText } = ts.transpileModule(component.slice(start, end), {
  compilerOptions: { target: ts.ScriptTarget.ES2022 },
})

const setup = (responses: Array<Error | { total: number; data?: Array<{ id: number }> }>) => {
  const ref = <T,>(value: T) => ({ value })
  const queries: Array<{ page: number; page_size: number }> = []
  const errors: string[] = []
  const timers: Array<() => Promise<void> | void> = []
  const bindings = {
    props: { kbId: 'faq' },
    loading: ref(false),
    loadingMore: ref(false),
    entries: ref<Array<{ id: number }>>([]),
    selectedRowKeys: ref([]),
    entryStatusLoading: {},
    overallFAQTotal: ref(0),
    selectedTagIds: ref([]),
    entrySearchKeyword: ref(''),
    hasMore: ref(true),
    scrollContainer: ref({ scrollTop: 0, scrollHeight: 600, clientHeight: 600 }),
    MessagePlugin: { error: (message: string) => errors.push(message) },
    t: (key: string) => key,
    nextTick: async () => {},
    arrangeCards: () => {},
    setTimeout: (fn: () => void) => timers.push(fn),
    listFAQEntries: async (_kb: string, query: (typeof queries)[number]) => {
      queries.push(query)
      const response = responses.shift()
      if (!response) throw new Error('unexpected extra request')
      if (response instanceof Error) throw response
      return { data: response }
    },
  }
  const { loadEntries } = new Function(...Object.keys(bindings), `
    let currentPage = 1
    const pageSize = 20
    ${outputText}
    return { loadEntries }
  `)(...Object.values(bindings)) as { loadEntries: (append?: boolean) => Promise<void> }
  return { loadEntries, bindings, queries, errors, timers }
}

test('failed initial FAQ request clears loading and does not schedule another request', async () => {
  const { loadEntries, bindings, queries, errors, timers } = setup([new Error('offline')])
  await loadEntries()
  assert.deepEqual(queries, [{ page: 1, page_size: 1 }])
  assert.deepEqual(errors, ['offline'])
  assert.equal(bindings.loading.value, false)
  assert.equal(bindings.loadingMore.value, false)
  assert.equal(timers.length, 0)
})

test('successful FAQ load still fills the viewport; failed append can be retried explicitly', async () => {
  const { loadEntries, bindings, queries, errors, timers } = setup([
    { total: 2 },
    { total: 2, data: [{ id: 1 }] },
    new Error('next page unavailable'),
    { total: 2, data: [{ id: 2 }] },
  ])
  await loadEntries()
  assert.equal(timers.length, 1)
  timers.shift()!()
  await new Promise<void>((resolve) => setImmediate(resolve))
  assert.deepEqual(queries.map((query) => query.page), [1, 1, 2])
  assert.deepEqual(errors, ['next page unavailable'])
  assert.equal(bindings.loadingMore.value, false)
  assert.deepEqual(bindings.entries.value.map((entry) => entry.id), [1])
  assert.equal(timers.length, 0)
  await loadEntries(true)
  assert.deepEqual(queries.map((query) => query.page), [1, 1, 2, 2])
  assert.deepEqual(bindings.entries.value.map((entry) => entry.id), [1, 2])
  assert.equal(bindings.hasMore.value, false)
})

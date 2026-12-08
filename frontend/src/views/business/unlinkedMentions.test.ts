import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import { translate } from '../../test-utils/i18n'

const row = { document_id: 'source-a', title: 'A', excerpt: '依照安规〔2026〕17号办理。', match: 'document_number',
  chunk_id: 'chunk-a', content_hash: 'chunk-hash', file_hash: 'file-hash' }

function mount(api: Record<string, unknown>) {
  const path = new URL('./UnlinkedMentions.vue', import.meta.url)
  const source = parse(readFileSync(path, 'utf8')).descriptor.scriptSetup!.content
  const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText
  const props = vue.reactive({ kb: 'kb', documentId: 'target', disabled: false })
  const emitted: unknown[][] = []
  const captures: unknown[][] = []
  const modules: Record<string, unknown> = {
    vue: { ...vue, useId: () => 'mentions', onBeforeUnmount() {} },
    'vue-i18n': { useI18n: () => ({ t: translate }) },
    '@/api/business': api,
    '@/stores/documentReader': { useDocumentReaderStore: () => ({ captureCitation: (...args: unknown[]) => { captures.push(args); return 'citation' } }) },
  }
  const scope = vue.effectScope()
  const state = scope.run(() => new Function('require', 'defineProps', 'defineEmits', 'exports',
    `${code}\nreturn {expanded,result,toggle,load,openSource};`)((id: string) => modules[id], () => props,
    () => (...args: unknown[]) => emitted.push(args), {}))
  return { state, props, emitted, captures, stop: () => scope.stop() }
}

test('unlinked mentions load on expansion, page at the server, and discard a previous target', async () => {
  const calls: unknown[][] = []
  let finish: (value: unknown) => void = () => {}
  const view = mount({ unlinkedMentions: async (kb: string, doc: string, page: number, signal: AbortSignal) => {
    calls.push([kb, doc, page, signal])
    if (page === 2) return new Promise(resolve => { finish = resolve })
    return { items: [row], total: 21, coverage: 'available_only' }
  } })
  try {
    assert.equal(view.state.expanded.value, false)
    assert.equal(calls.length, 0)
    await view.state.toggle()
    assert.deepEqual(calls[0]?.slice(0, 3), ['kb', 'target', 1])
    assert.equal(view.state.result.value.coverage, 'available_only')
    assert.equal(view.state.result.value.total, 21)
    const next = view.state.load(2)
    assert.deepEqual(calls[1]?.slice(0, 3), ['kb', 'target', 2])
    view.props.documentId = 'next-target'
    assert.equal((calls[1]?.[3] as AbortSignal).aborted, true)
    finish({ items: [row], total: 21, coverage: 'complete' })
    await next
    assert.equal(view.state.result.value, undefined)
    assert.equal(view.state.expanded.value, false)
    assert.equal(calls.length, 2)
  } finally { view.stop() }
})

test('unlinked mentions reuse a verified reader location and fall back to a plain source', async () => {
  const locate = { locators: [{ type: 'text', start: 5 }], quotes: [row.excerpt], token: 1 }
  let verified = true
  const view = mount({
    unlinkedMentions: async () => ({ items: [row], total: 1, coverage: 'complete' }),
    verifiedMentionLocation: async () => verified ? locate : undefined,
  })
  try {
    await view.state.toggle()
    await view.state.openSource(row)
    assert.deepEqual(view.captures, [[{ kb: 'kb', id: 'source-a' }, 'file-hash', locate]])
    assert.equal((view.emitted[0]?.[1] as { citation?: string }).citation, 'citation')
    verified = false
    await view.state.openSource(row)
    assert.equal(view.captures.length, 1)
    assert.deepEqual((view.emitted[1]?.[1] as { left: unknown; citation?: string }).left, { kb: 'kb', id: 'source-a' })
    assert.equal((view.emitted[1]?.[1] as { citation?: string }).citation, undefined)
  } finally { view.stop() }
})

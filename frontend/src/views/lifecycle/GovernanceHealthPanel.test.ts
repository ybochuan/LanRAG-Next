import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import test from 'node:test'
import ts from 'typescript'
import { compileScript, parse } from '@vue/compiler-sfc'
import * as vue from 'vue'
import * as tagDisplay from '../../utils/tagDisplay.ts'

const source = readFileSync(new URL('./GovernanceHealthPanel.vue', import.meta.url), 'utf8')
const { descriptor } = parse(source)
const compiled = ts.transpileModule(compileScript(descriptor, { id: 'governance-health-test', inlineTemplate: true }).content, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText
const translate = (key: string) => key
type Host = { type: string; props: Record<string, any>; children: Host[]; text: string; parent?: Host }
const node = (type: string): Host => ({ type, props: {}, children: [], text: '' })
const renderer = vue.createRenderer<Host, Host>({
  createElement: node,
  createText: text => ({ ...node('#text'), text }),
  createComment: text => ({ ...node('#comment'), text }),
  patchProp: (el, key, _old, value) => { el.props[key] = value },
  setText: (el, text) => { el.text = text },
  setElementText: (el, text) => { el.children = []; el.text = text },
  parentNode: el => el.parent || null,
  nextSibling: el => el.parent?.children[el.parent.children.indexOf(el) + 1] || null,
  insert(el, parent, anchor) {
    if (el.parent) el.parent.children.splice(el.parent.children.indexOf(el), 1)
    el.parent = parent
    const index = anchor ? parent.children.indexOf(anchor) : -1
    parent.children.splice(index < 0 ? parent.children.length : index, 0, el)
  },
  remove(el) {
    el.parent?.children.splice(el.parent.children.indexOf(el), 1)
    el.parent = undefined
  },
})
const textOf = (el: Host): string => el.type === '#comment' ? '' : el.text + el.children.map(textOf).join('')
const all = (el: Host, predicate: (node: Host) => boolean): Host[] => [
  ...(predicate(el) ? [el] : []), ...el.children.flatMap(child => all(child, predicate)),
]

async function fixture(options: { ready?: boolean; blocked?: number; returnedKB?: string; scope?: string; reconciliation?: { state: string; phase?: string; last_success_at?: string; next_retry_at?: string } } = {}) {
  const health = vue.reactive({
    knowledge_base_id: options.returnedKB ?? 'kb-1',
    tags: { ready: options.ready ?? true, missing: [] as string[], error: '' },
    outbox: { pending: 1, processing: 0, blocked: options.blocked ?? 2, blocked_documents: 2, dead: 0, oldest_pending_seconds: 90 },
    reconciliation: options.reconciliation,
    tag_failures: { total: 0, last_reason: '', last_occurred_at: '' },
  })
  const reads: string[] = []
  const snapshots: Array<[string, unknown]> = []
  const retried: string[] = []
  let confirms = 0
  const exports: { default?: vue.Component } = {}
  runInNewContext(compiled, { exports, require(name: string) {
    if (name === 'vue') return vue
    if (name === 'vue-i18n') return { useI18n: () => ({ t: translate, locale: vue.ref('zh-CN') }) }
    if (name === '@/api/lifecycle') return {
      governanceHealth: async (scope: string) => { reads.push(scope); return health },
      retryBlocked: async (scope: string) => { retried.push(scope); return { retried: 3 } },
    }
    if (name === '@/utils/confirm') return { confirmAction: async () => { confirms++; return true } }
    if (name === '@/utils/tagDisplay') return tagDisplay
    if (name === './model') return { errorMessage: (error: any) => String(error?.message ?? error) }
    throw new Error(name)
  } })
  const root = node('root')
  const app = renderer.createApp({ setup: () => () => vue.h(exports.default!, { scope: options.scope ?? 'kb-1', canWrite: true, onSnapshot: (scope: string, result?: unknown) => snapshots.push([scope, result]) }) })
  app.config.globalProperties.$t = translate as typeof app.config.globalProperties.$t
  app.component('t-card', vue.defineComponent({ props: ['bordered', 'title'], setup: (props, { slots }) => () => vue.h('card', { title: props.title }, slots.default?.()) }))
  app.component('t-tag', vue.defineComponent({ props: ['theme', 'variant', 'title'], setup: (props, { slots }) => () => vue.h('tag', { theme: props.theme, title: props.title }, slots.default?.()) }))
  app.component('t-button', vue.defineComponent({ props: ['variant', 'theme', 'loading', 'disabled', 'size'], setup: (props, { slots }) => () => vue.h('button', { disabled: props.disabled }, slots.default?.()) }))
  app.component('t-alert', vue.defineComponent({ props: ['theme'], setup: (props, { slots }) => () => vue.h('alert', { theme: props.theme }, slots.default?.()) }))
  app.component('t-empty', vue.defineComponent({ props: ['description'], setup: (props) => () => vue.h('empty', { description: props.description }) }))
  app.component('t-loading', vue.defineComponent({ setup: () => () => vue.h('loading', {}) }))
  app.mount(root)
  const settle = async () => { for (let i = 0; i < 5; i++) await vue.nextTick() }
  const find = (predicate: (el: Host) => boolean) => { const el = all(root, predicate)[0]; assert.ok(el); return el }
  const fire = async (el: Host, event = 'onClick', value?: unknown) => { await el.props[event](value); await settle() }
  await settle()
  return { health, reads, snapshots, root, find, fire, settle, confirms: () => confirms, retried, close: () => app.unmount() }
}

test('the health panel states the confirmed scope and blocked count before the detail cards', async t => {
  const f = await fixture({ ready: true, blocked: 4 }); t.after(f.close)
  const scope = f.find(el => el.props.role === 'group')
  const text = textOf(scope)
  assert.equal(scope.props['aria-label'], 'workbench.workspace.healthScope')
  assert.match(text, /workbench\.workspace\.healthScope/)
  assert.match(text, /kb-1/)
  assert.match(text, /workbench\.workspace\.outboxBlocked/)
  assert.match(text, /4/)
  assert.match(text, /workbench\.workspace\.healthScopeHint/)
  assert.match(textOf(f.root), /workbench\.workspace\.outboxBlockedDocuments/, 'the outbox card must state how many documents the blocked backlog touches')
  assert.equal(f.find(el => el.type === 'tag' && textOf(el) === 'kb-1').props.theme, undefined)
  assert.equal(f.find(el => el.type === 'tag' && textOf(el).startsWith('workbench.workspace.outboxBlocked')).props.theme, 'warning')
  const order = all(f.root, el => el === scope || el.type === 'card').map(el => el === scope ? 'scope' : 'card')
  assert.deepEqual(order, ['scope', 'card', 'card', 'card'], 'the scope strip must precede the three detail cards')
})

test('blocked retries stay disabled until the catalog is ready, then confirm the scope before retrying', async t => {
  const f = await fixture({ ready: false, blocked: 2 }); t.after(f.close)
  const retry = () => f.find(el => el.type === 'button' && textOf(el) === 'workbench.workspace.retryBlocked')
  assert.equal(retry().props.disabled, true, 'retry must wait for the tag catalog')
  assert.match(textOf(f.root), /knowledgeBase\.tagGovernanceRetryAfterReady/)
  f.health.tags.ready = true
  await f.settle()
  assert.equal(retry().props.disabled, false)
  await f.fire(retry())
  assert.equal(f.confirms(), 1, 'the retry must be confirmed before it runs')
  assert.deepEqual(f.retried, ['kb-1'], 'the retry must target the confirmed scope only')
  assert.match(textOf(f.root), /workbench\.workspace\.retryBlockedDone/)
})

test('health signals report only this library and never fetch an empty scope', async t => {
  const wrong = await fixture({ returnedKB: 'other' }); t.after(wrong.close)
  assert.deepEqual(wrong.reads, ['kb-1'])
  assert.deepEqual(wrong.snapshots, [['kb-1', undefined]])
  assert.doesNotMatch(textOf(wrong.root), /other/)
  const empty = await fixture({ scope: '' }); t.after(empty.close)
  assert.deepEqual(empty.reads, [])
  const valid = await fixture(); t.after(valid.close)
  assert.deepEqual(valid.reads, ['kb-1'])
  assert.equal(valid.snapshots.length, 2)
  assert.equal(valid.snapshots[1][0], 'kb-1')
  assert.equal(valid.snapshots[1][1], valid.health)
})

test('health separates native observation failure from a ready tag catalog', async t => {
  const f = await fixture({ ready: true, reconciliation: {
    state: 'retrying', phase: 'listing', last_success_at: '2026-12-11T05:00:00Z', next_retry_at: '2026-12-11T05:01:00Z',
  } }); t.after(f.close)
  assert.match(textOf(f.root), /workbench\.workspace\.tagsReady/)
  assert.match(textOf(f.root), /workbench\.workspace\.reconcileRetrying/)
  assert.match(textOf(f.root), /workbench\.workspace\.reconcileListing/)
  assert.match(textOf(f.root), /workbench\.workspace\.reconcileLastSuccess/)
  assert.match(textOf(f.root), /workbench\.workspace\.reconcileNextRetry/)
  assert.doesNotMatch(textOf(f.root), /workbench\.workspace\.reconcileObserved/)
})

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import { compileScript, parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import type { ReferenceSourceTarget } from '../../../utils/referenceSources'
import * as messageIdentity from '../../../utils/steerStreamFork'

const { descriptor } = parse(readFileSync(new URL('./AnswerFeedback.vue', import.meta.url), 'utf8'))
const script = ts.transpileModule(compileScript(descriptor, { id: 'answer-feedback-test' }).content, {
  compilerOptions: { module: ts.ModuleKind.CommonJS },
}).outputText

const answer = { id: 'client-segment', assistant_message_id: 'real-answer', is_completed: true, content: 'Visible answer', role: 'assistant' }
const choices = ['A','B'].map((handle,index) => ({selection_handle: handle, reference_index: index+1, knowledge_base_name: 'kb-'+handle, document_title:'Same title'}))
const snapshot = { question: 'Persisted question', answer_excerpt: 'Persisted answer', answer_truncated: true, snapshot_digest: 'a'.repeat(64) }

function setup(
  message: Record<string, unknown>,
  write: (...args: unknown[]) => Promise<unknown>,
  preview: (...args: unknown[]) => Promise<unknown> = async () => snapshot,
  source?: ReferenceSourceTarget,
) {
  const exports: { default?: { setup: (props: object, context: object) => any } } = {}
  let counter = 0
  runInNewContext(script, {
    exports,
    TextEncoder,
    crypto: { getRandomValues: (value: Uint32Array) => value.fill(++counter) },
    require: (name: string) => ({
      vue,
      'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
      '@/api/business': { captureAnswerFeedback: write, previewAnswerFeedback: preview },
      '@/utils/steerStreamFork': messageIdentity,
    } as Record<string, unknown>)[name],
  })
  const props = vue.reactive({ message, source, sessionId: 'session-one' })
  return { props, state: exports.default!.setup(props, { expose() {} }) }
}

test('quick, agent, fallback and multiple-source answers can all offer feedback', async () => {
  const write = async () => assert.fail('should not submit an ineligible answer')
  for (const message of [
    { ...answer, isRagMode: true },
    { ...answer, isAgentMode: true },
    { ...answer, is_fallback: true },
    { ...answer, knowledge_references: [{ knowledge_base_id: 'one' }, { knowledge_base_id: 'two' }] },
  ]) {
    assert.equal(setup(message, write).state.target.value.messageId, 'real-answer')
  }
  for (const message of [
    { ...answer, is_completed: false },
    { ...answer, steerForked: true },
    { ...answer, role: 'user' },
    { ...answer, assistant_message_id: '', id: '' },
    { ...answer, content: '' },
  ]) {
    const { state } = setup(message, write)
    assert.equal(state.target.value, undefined)
    await state.submit()
  }
})

test('an uncertain submission retries the same operation and only sends user feedback', async () => {
  const calls: string[] = []
  const previews: unknown[][] = []
  const { state } = setup(answer, async (...args) => {
    calls.push(JSON.stringify(args))
    if (calls.length === 1) throw { $httpStatus: 503 }
  }, async (...args) => { previews.push(args); return snapshot })
  await state.submit()
  assert.equal(calls.length, 0)
  await state.loadPreview()
  assert.deepEqual(previews, [['session-one', 'real-answer']])
  assert.deepEqual(state.snapshot.value, snapshot)
  state.rating.value = 'dislike'
  state.details.value = ' The answer used the older revision. '
  await state.submit()
  assert.equal(state.error.value, 'chat.answerFeedback.retry')
  assert.equal(state.submitted.value, false)
  const [session, message, payload] = JSON.parse(calls[0]!)
  assert.equal(session, 'session-one')
  assert.equal(message, 'real-answer')
  assert.match(payload.operation_id, /^qa-feedback-/)
  assert.deepEqual(payload, { operation_id: payload.operation_id, rating: 'dislike', text: 'The answer used the older revision.', snapshot_digest: snapshot.snapshot_digest })
  state.details.value = 'An unsent edit must not change the retried payload.'
  await state.submit()
  await state.submit()
  assert.deepEqual(calls, [calls[0], calls[0]])
  assert.equal(state.submitted.value, true)
})

test('restricted previews accept a rating and reason without sharing draft text', async () => {
  const calls: unknown[][] = []
  const { state } = setup(answer, async (...args) => { calls.push(args) }, async () => ({ snapshot_restricted: true, snapshot_digest: snapshot.snapshot_digest }))
  state.details.value = 'Unshared details'
  await state.loadPreview()
  assert.equal(state.rating.value, 'dislike')
  state.reason.value = 'missing_sources'
  await state.submit()
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0]?.[2])), {
    operation_id: 'qa-feedback-1-1-1-1', rating: 'dislike', reason: 'missing_sources', snapshot_digest: snapshot.snapshot_digest,
  })
})

test('choosing B submits only B without A draft and keeps another correction available', async () => {
  const calls: any[] = []
  const { state } = setup(answer, async (...args) => { calls.push(args[2]); return { id: 'receipt', status:'pending_review' } }, async (...args) =>
    args[2] ? {snapshot_digest: 'b'.repeat(64), selected_citation: {...choices.find(c => c.selection_handle === args[2]), excerpt:'excerpt-'+args[2]}} : {...snapshot, citation_choices: choices})
  await state.loadPreview()
  assert.equal(state.chosen.value, '')
  await state.choose('A')
  state.details.value = 'secret from A'
  await state.choose('B')
  assert.equal(state.details.value, '')
  assert.equal(state.scoped.value.selected_citation.excerpt, 'excerpt-B')
  state.details.value = 'fix B'
  await state.submit()
  assert.equal(calls.length,1)
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0])), { operation_id: calls[0].operation_id, rating:'correction', selection_handle:'B', snapshot_digest:'b'.repeat(64), text:'fix B' })
  assert.equal(state.submitted.value, false)
  assert.equal(state.receipt.value.id,'receipt')
  await state.choose('A')
  assert.equal(state.receipt.value, undefined)
})

test('late scoped read cannot replace B or disclose an unavailable original', async () => {
  let finish: (arg:unknown)=>void = () => {}
  const {state} = setup(answer, async()=>assert.fail(), async (...args) => {
    if (!args[2]) return {...snapshot, citation_choices:choices}
    if (args[2] === 'A') return new Promise(resolve=>{finish=resolve})
    throw {$httpStatus:403}
  })
  await state.loadPreview()
  const pending = state.choose('A')
  await state.choose('B')
  finish({snapshot_digest:'a'.repeat(64), selected_citation:{...choices[0],excerpt:'secret A'}})
  await pending
  assert.equal(state.scoped.value,undefined)
  assert.equal(state.choices.value.some((c:any)=>c.selection_handle==='B'),false)
  assert.equal(state.chosen.value,'')
  await state.submit()
})

test('the source card selects its exact persisted citation only; no substitute on revocation',async()=>{
  const refs = [{id:'c-a',knowledge_id:'doc',knowledge_base_id:'A'},{id:'c-b',knowledge_id:'doc',knowledge_base_id:'B'}]
  const forSource = (src:typeof refs[number], available=choices) => {
    const requests:unknown[]=[]
    const {state}=setup({...answer,knowledge_references:refs},async()=>assert.fail(),async(...args)=>{
      requests.push(args[2])
      if (!args[2]) return {...snapshot,citation_choices:available}
      return {snapshot_digest:snapshot.snapshot_digest,selected_citation:{...available.find(c=>c.selection_handle===args[2]),excerpt:'B-only'}}
    },{knowledgeId:src.knowledge_id,knowledgeBaseId:src.knowledge_base_id,chunkId:src.id})
    return {state,requests}
  }
  const good=forSource(refs[1]!)
  await good.state.loadPreview()
  assert.equal(good.state.chosen.value,'B')
  assert.deepEqual(good.requests,[undefined,'B'])
  const gone=forSource(refs[1]!,choices.slice(0,1))
  await gone.state.loadPreview()
  assert.equal(gone.state.noExact.value,true)
  assert.equal(gone.state.chosen.value,'')
  assert.deepEqual(gone.requests,[undefined])
})

test('reopening restores per-citation receipt, not review permissions or an answer-wide lock',async()=>{
  const sent = [...choices.slice(0,1),{...choices[1],submission_state:'submitted'}]
  const {state}=setup(answer,async()=>assert.fail(),async(...args)=>args[2]?
    {snapshot_digest:snapshot.snapshot_digest,selected_citation:{...choices.find(c=>c.selection_handle===args[2]),excerpt:'checked'}}:
    {...snapshot,citation_choices:sent})
  await state.loadPreview()
  await state.choose('B')
  assert.equal(state.alreadySent.value,true)
  assert.equal(state.receipt.value,undefined)
  await state.choose('A')
  assert.equal(state.alreadySent.value,false)
  state.rating.value='like'
  state.changeMode()
  assert.equal(state.submitted.value,false)
})

test('an old preview arriving after a message change cannot be submitted', async () => {
  let finish: (value: typeof snapshot) => void = () => {}
  const pending = new Promise<typeof snapshot>(resolve => { finish = resolve })
  const { props, state } = setup(answer, async () => assert.fail('should not submit old snapshot'), async () => pending)
  const loading = state.loadPreview()
  props.message = { ...answer, assistant_message_id: 'new-answer' }
  finish(snapshot)
  await loading
  assert.equal(state.snapshot.value, undefined)
  assert.equal(state.previewLoading.value, false)
  await state.submit()
})

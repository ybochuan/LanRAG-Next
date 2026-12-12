import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import { translate } from '../../test-utils/i18n'
import * as businessModel from '../business/model'
import * as lifecycleModel from '../lifecycle/model'
import type { BusinessBody } from '@/api/business'

function setup(workspace: (kb:string,id:string) => Promise<unknown>, loseFirstResponse=false, props: Record<string, unknown> = {}, lite = false) {
  const script = parse(readFileSync(new URL('./FamilyWorkspaceView.vue',import.meta.url),'utf8')).descriptor.scriptSetup!.content
  const code = ts.transpileModule(script,{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText
  const scope = vue.effectScope()
  const calls: {kb:string;action:string;body:BusinessBody}[] = []
  let approved = false
  let overviewCalls = 0
  const prompts: string[] = []
  const warnings: string[] = []
  const events: unknown[][] = []
  const routes: {path?:string;query?:Record<string,unknown>}[] = []
  const modules: Record<string,unknown> = {
    vue: {...vue,onMounted(){},onBeforeUnmount(){}},
    'tdesign-vue-next': {MessagePlugin: {warning: (message: string) => warnings.push(message)}},
    'vue-router': {useRoute:()=>({query:{}}),useRouter:()=>({push(route:{path?:string;query?:Record<string,unknown>}){routes.push(route)}}),onBeforeRouteLeave(){}},
    '@/api/modelSupervisor': { isPackagedDesktop: () => lite },
    '@/stores/auth': {useAuthStore:()=>({effectiveTenantId:7})},
    'vue-i18n': {useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => translate(key, params), locale: { value: 'zh-CN' } })},
    '@/api/families': {workspace,listFamilies:async()=>[]},
    '@/api/knowledge-base': {},
    '@/api/lifecycle': {overview:async()=>{overviewCalls++;return {can_write:true}}},
    '@/api/business': {documentTitles:async()=>({}),write:async(kb:string,action:string,body:BusinessBody)=>{
      calls.push({kb,action,body})
      if (loseFirstResponse && calls.length===1) throw new Error('fixture response lost')
      return {id:'operation',status:'scheduled'}
    }},
    '../business/model':businessModel,'../lifecycle/model':lifecycleModel,
    '@/utils/confirm': {confirmAction: async(options:{body:string})=>{prompts.push(options.body);return approved}},
    '../business/CreateForm.vue':{},'../business/DocumentPicker.vue':{},'./FamilyDocumentPanel.vue':{},'../business/business.css':{},
  }
  const window = {confirm(message:string){prompts.push(message);return approved}}
  const state = scope.run(()=>new Function('require','exports','window','defineProps','defineEmits','defineExpose',`${code}
    return {isLiteProduct,kb,familyId,family,canWrite,members,recoverDocument,recoverReason,loadFamilies,loadView,recoverHead,approve,confirmSuggestions,perform,pending,compareReplacement,readRelation,readHistory,openVersionHistory,relations,openRelationRecord,readerState,restoreReaderFocus,workspace,tab};
  `)((id:string)=>modules[id],{},window,()=>props,()=>(...args:unknown[])=>events.push(args),()=>{}))
  return {state,calls,prompts,warnings,events,routes,allow:()=>{approved=true},overviewCalls:()=>overviewCalls,stop:()=>scope.stop()}
}

test('Lite version families keep reader history and suppress the graph shortcut', async () => {
  const template = parse(readFileSync(new URL('./FamilyWorkspaceView.vue', import.meta.url), 'utf8')).descriptor.template!.content
  assert.match(template, /v-if="!isLiteProduct && family.published_version_node_id"[^>]*@click="openVersionHistory"/)
  const view = setup(async (_, id) => snapshot(id), false, { scope: 'kb-family' }, true)
  try {
    view.state.kb.value = 'kb-family'
    view.state.family.value = { business_family_id: 'family', published_document_id: 'policy', published_version_node_id: 'version' }
    assert.equal(view.state.isLiteProduct, true)
    view.state.openVersionHistory()
    assert.deepEqual(view.routes, [])
    view.state.readHistory()
    const request = view.events.at(-1)?.[1] as { left: { kb: string; id: string; version: string } }
    assert.deepEqual(request.left, { kb: 'kb-family', id: 'policy', version: 'version' })
  } finally { view.stop() }
})

test('both replacement entry points compare the exact two recorded version nodes', async () => {
  const view = setup(async (_, id) => snapshot(id))
  try {
    view.state.kb.value = 'kb-family'; await vue.nextTick()
    const row = { id:'replacement', business_family_id:'family', old_document_id:'old',
      old_version_node_id:'version-old', new_document_id:'new', new_version_node_id:'version-new' }
    for (const historyPreview of [false,true]) {
      view.state.compareReplacement(row, historyPreview)
      assert.deepEqual(view.events.at(-1), ['read', {
        left:{kb:'kb-family',id:'old',version:'version-old'},
        right:{kb:'kb-family',id:'new',version:'version-new'},
        source:{kind:'family',family:'family',record:'replacement',historyPreview},
      }])
    }
    const count=view.events.length
    view.state.compareReplacement({...row,new_version_node_id:''}, true)
    view.state.compareReplacement({...row,old_version_node_id:' '})
    assert.equal(view.events.length,count)
  } finally { view.stop() }
})

test('family relation comparison keeps source and target pins in their own knowledge bases', async () => {
  const view=setup(async (_, id) => snapshot(id))
  try {
    view.state.kb.value='local'; await vue.nextTick()
    const row={id:'relation',revision:3,document_id:'source',knowledge_base_id:'outside',
      target_document_id:'target',target_knowledge_base_id:'local',
      source_version_id:'source-old',target_version_id:'target-old',current:false}
    view.state.readRelation(row)
    const request=view.events.at(-1)?.[1]
    assert.deepEqual(request,{
      left:{kb:'outside',id:'source',version:'source-old'},
      right:{kb:'local',id:'target',version:'target-old'},
      source:{kind:'family',family:view.state.familyId.value,record:'relation',revision:3},
    })
    const count=view.events.length
    view.state.readRelation({...row,target_version_id:''})
    assert.equal(view.events.length,count)
    view.state.readRelation({...row,current:true,source_version_id:undefined,target_version_id:undefined})
    const current=view.events.at(-1)?.[1] as {left:{version?:string};right:{version?:string}}
    assert.equal(current.left.version,undefined)
    assert.equal(current.right.version,undefined)
  } finally { view.stop() }
})

const snapshot = (id: string) => ({family:{business_family_id:id,revision:2},can_write:true,members:[{document_id:id}],has_next:false})

test('an older workbench response cannot reveal previous-knowledge-base members',async()=>{
  const delayed: Array<(value: unknown)=>void> = []
  const view=setup((kb,id)=>kb==='old' ? new Promise(resolve=>delayed.push(resolve)) : Promise.resolve(snapshot(id)))
  try {
    view.state.kb.value='old'
    await vue.nextTick()
    view.state.familyId.value='previous-family'
    const older=view.state.loadView()
    view.state.kb.value='new'
    await vue.nextTick()
    view.state.familyId.value='current-family'
    await vue.nextTick()
    await view.state.loadView()
    delayed.forEach(release=>release(snapshot('previous-family')))
    await older
    assert.equal(view.state.family.value.business_family_id,'current-family')
    assert.deepEqual(view.state.members.value,[{document_id:'current-family'}])
  } finally { view.stop() }
})

test('batch retries only its unresolved operation and keeps the original receipt key',async()=>{
  const view=setup(async(_,id)=>snapshot(id),true)
  try {
    view.state.kb.value='kb'
    await vue.nextTick()
    view.state.canWrite.value=true
    view.allow()
    await view.state.confirmSuggestions([
      {id:'first',kind:'membership',revision:3},
      {id:'second',kind:'relationship',edge_type:'related_to',revision:4},
    ])
    assert.equal(view.calls.length,1)
    assert.equal(view.state.pending.value.length,2)
    await view.state.perform()
    assert.deepEqual(view.calls.map(call=>call.body.business.id),['first','first','second'])
    assert.equal(view.calls[0]?.body.operation_id,view.calls[1]?.body.operation_id)
    assert.notEqual(view.calls[1]?.body.operation_id,view.calls[2]?.body.operation_id)
    assert.equal(view.state.pending.value,undefined)
  } finally { view.stop() }
})

test('approving replacement requires confirmation and a write grant',async()=>{
  const view=setup(async(_,id)=>snapshot(id))
  try {
    view.state.kb.value='kb'
    await vue.nextTick()
    view.state.family.value={business_family_id:'family',revision:2}
    const row={id:'proposal',business_family_id:'family',family_revision:2,status:'pending_review',
      old_document_id:'old-policy',effective_at:'2099-11-15T00:00:00Z',revision:3}
    view.state.canWrite.value=true
    await view.state.approve(row)
    assert.equal(view.calls.length,0)
    assert.match(view.prompts[0]!, /old-policy.*退出普通检索/)
    view.allow()
    view.state.canWrite.value=false
    await view.state.approve(row)
    assert.equal(view.calls.length,0)
    view.state.canWrite.value=true
    await view.state.approve(row)
    assert.equal(view.calls.length,1)
    assert.equal(view.calls[0]?.action,'family_replace_approve')
    assert.equal(view.calls[0]?.body.expected_revision,3)
    assert.equal(view.calls[0]?.body.business.payload.second_confirmation,true)
  } finally { view.stop() }
})

test('a stale replacement or a replacement ahead of its predecessor cannot prompt for approval', async () => {
  const view=setup(async(_,id)=>snapshot(id))
  try {
    view.state.kb.value='kb'
    await vue.nextTick()
    view.state.canWrite.value=true
    view.state.family.value={business_family_id:'family',revision:7,published_document_id:'2018',published_version_node_id:'v2018'}
    view.allow()
    const row={id:'proposal',business_family_id:'family',status:'pending_review',family_revision:6,
      old_document_id:'2018',old_version_node_id:'v2018',new_document_id:'2020',effective_at:'2020-01-01T00:00:00Z',revision:1}
    await view.state.approve(row)
    await view.state.approve({...row,family_revision:7,old_document_id:'2020',old_version_node_id:'v2020'})
    assert.equal(view.prompts.length,0)
    assert.equal(view.calls.length,0)
  } finally { view.stop() }
})

test('missing published head can be recovered through an explicit member selection', async () => {
  const view=setup(async()=>[])
  try {
    view.state.kb.value='kb'
    await vue.nextTick()
    view.state.canWrite.value=true
    view.state.family.value={business_family_id:'family',revision:4,published_document_id:'old',published_head_availability:'missing'}
    view.state.members.value=[{document_id:'new',availability:'active'}]
    view.state.recoverDocument.value='new'
    view.state.recoverReason.value='old source deleted'
    view.allow()
    await view.state.recoverHead()
    assert.equal(view.calls.length,1)
    assert.equal(view.calls[0]?.action,'family_head_recover')
    assert.equal(view.calls[0]?.body.expected_revision,4)
    assert.deepEqual(view.calls[0]?.body.business.payload,{document_id:'new',reason:'old source deleted',second_confirmation:true})
  } finally { view.stop() }
})

test('embedded workspace reuses the authority supplied by LifecycleView without loading overview', async () => {
  const view=setup(async()=>[], false, {scope:'kb', canWrite:true})
  try {
    view.state.kb.value='kb'
    await vue.nextTick()
    await view.state.loadFamilies()
    assert.equal(view.state.canWrite.value,true)
    assert.equal(view.overviewCalls(),0)
  } finally { view.stop() }
})

test('published history opens the pinned original and keeps family reader context', async () => {
  const view=setup(async()=>[])
  try {
    view.state.kb.value='kb-family'
    await vue.nextTick()
    view.state.family.value={business_family_id:'family',revision:3,published_document_id:'doc-3',published_version_node_id:'version-3'}
    view.state.readHistory()
    assert.deepEqual(view.events.at(-1), ['read', {
      left:{kb:'kb-family',id:'doc-3',version:'version-3'},
      view:'history',source:{kind:'family',family:'family'},
    }])
  } finally { view.stop() }
})

test('version history opens ancestry at the published version node', async () => {
  const view=setup(async()=>[])
  try {
    view.state.kb.value='kb-family'
    await vue.nextTick()
    view.state.family.value={business_family_id:'family',revision:3,published_document_id:'doc-3',published_version_node_id:'version-3'}
    view.state.openVersionHistory()
    assert.deepEqual(view.routes.at(-1), {path:'/platform/lineage',query:{kb:'kb-family',mode:'version-ancestry',id:'version-3'}})
  } finally { view.stop() }
})

test('family reader context restores scroll and source focus after returning', async () => {
  const focus: string[]=[]
  const scroller={scrollTop:0}
  const button={dataset:{readerFamily:'history'},focus(){focus.push('history')}}
  const view=setup(async()=>[],false,{readerReturn:{family:'family',tab:'members',familyPage:1,page:1,memberPage:1,scroll:71},readerSource:{kind:'family',family:'family'}})
  try {
    view.state.kb.value='kb'
    await vue.nextTick()
    view.state.familyId.value='family'
    view.state.tab.value='members'
    view.state.workspace.value={querySelector:(selector:string)=>selector==='.family-list-scroll'?scroller:null,querySelectorAll:()=>[button]} as unknown as HTMLElement
    await view.state.restoreReaderFocus()
    assert.equal(scroller.scrollTop,71)
    assert.deepEqual(focus,['history'])
  } finally { view.stop() }
})
test('family tabs render through the native workbench list skeleton', () => {
  const file = readFileSync(new URL('./FamilyWorkspaceView.vue', import.meta.url), 'utf8')
  const template = parse(file).descriptor.template?.content ?? ''
  assert.ok(template.includes('class="workspace-list-panel family-list-panel"'), 'the family tab body must be a transparent native list panel')
  assert.ok(template.includes('class="workspace-list-head"'), 'family lists need a sticky column header')
  assert.ok(template.includes('class="workspace-list-row family-row"'), 'family members, relations, plans and activity use grid rows')
  assert.ok(template.includes('class="workspace-list-scroll family-list-scroll"'), 'only the family list should scroll')
  assert.ok(!template.includes('<ul v-if="members.length" class="family-items">'), 'members must not use the old plain list')
})

test('family relation entries reopen the original record through the local endpoint, including incoming edges', async () => {
  const view = setup(async (_, id) => snapshot(id), false, {scope:'kb-a'})
  try {
    view.state.kb.value='kb-a'; await vue.nextTick()
    const row={id:'e-17',document_id:'original-old',target_document_id:'b-old',knowledge_base_id:'kb-a',target_knowledge_base_id:'kb-b'}
    view.state.relations.value=[row]
    view.state.openRelationRecord(view.state.relations.value[0])
    assert.deepEqual(view.routes.at(-1),{name:'documents',query:{kb:'kb-a',view:'associations',relationEndpoint:'original-old',record:'e-17'}})
    view.state.relations.value=[{...row,knowledge_base_id:'kb-b',target_knowledge_base_id:'kb-a'}]
    view.state.openRelationRecord(view.state.relations.value[0])
    assert.equal(view.routes.at(-1)?.query?.relationEndpoint,'b-old')
    const stale=view.state.relations.value[0]
    view.state.relations.value=[{...row,knowledge_base_id:'kb-b',target_knowledge_base_id:'kb-c'}]
    view.state.openRelationRecord(stale);view.state.openRelationRecord(view.state.relations.value[0])
    assert.equal(view.routes.length,2)
    assert.equal(view.calls.length,0)
  } finally {view.stop()}
})

test('opening the original relation keeps an unsaved family recovery draft in place', async () => {
  const view = setup(async (_, id) => snapshot(id), false, {scope:'kb-a'})
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    view.state.relations.value = [{
      id:'e-17', document_id:'old-notice', target_document_id:'b-old',
      knowledge_base_id:'kb-b', target_knowledge_base_id:'kb-a',
    }]
    const row = view.state.relations.value[0]
    view.state.recoverDocument.value = 'b-old'
    view.state.recoverReason.value = 'unsaved recovery reason'
    view.state.openRelationRecord(row)
    assert.deepEqual(view.routes, [])
    assert.deepEqual(view.warnings, [translate('common.unsavedChanges.title')])
    assert.equal(view.state.recoverDocument.value, 'b-old')
    assert.equal(view.state.recoverReason.value, 'unsaved recovery reason')
    view.state.recoverDocument.value = ''; view.state.recoverReason.value = ''
    view.state.openRelationRecord(row)
    assert.deepEqual(view.routes, [{
      name:'documents', query:{kb:'kb-a',view:'associations',relationEndpoint:'b-old',record:'e-17'},
    }])
    assert.equal(view.calls.length, 0)
  } finally { view.stop() }
})

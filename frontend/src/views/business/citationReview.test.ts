import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { compileScript, parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import { createI18n } from 'vue-i18n'
import { LOCALE_BUNDLES } from '../../i18n/localeKeyAudit'
import * as model from './model'

const file = readFileSync(new URL('./FeedbackDetail.vue', import.meta.url), 'utf8')
const code = ts.transpileModule(compileScript(parse(file).descriptor,{id:'review-test'}).content, {compilerOptions:{module:ts.ModuleKind.CommonJS}}).outputText
const chunk = {document_id:'doc',version_id:'v1',chunk_id:'part',content_hash:'hash',chunk_index:2}
function setup(scoped:boolean, read:()=>Promise<string|undefined>, citations=[chunk]) {
  const exports:any = {}
  const props=vue.reactive({record:{id:'feedback',revision:1,status:'pending_review',feedback_context:{rating:'correction',citation_scoped:scoped},citation_chunks:citations},
    kb:'B',canWrite:true,locked:false,documentName:()=> 'title'})
  runInNewContext(code,{exports,TextEncoder,require:(name:string)=>({
    vue:{...vue,onBeforeUnmount(){}},'vue-i18n':{ useI18n:()=>({t:(v:string)=>v}) },'./model':model,
    '@/api/business':{clauseEvidence:read,correctionDocument:async()=>({items:[]})}
  } as Record<string,unknown>)[name]})
  return {state:exports.default.setup(props,{expose(){},emit(){}}),props}
}
const settled=()=>new Promise(resolve=>setTimeout(resolve,0))
test('only a bound, independently verified exact citation becomes the review anchor automatically',async()=>{
  let reads=0
  const read=async()=>{reads++;return 'verified snippet'}
  const {state}=setup(true,read)
  await settled()
  assert.equal(state.selected.value?.chunk_id,'part')
  assert.equal(reads,1)
  assert.equal(setup(false,read).state.selected.value,undefined)
  const missing=setup(true,async()=>undefined).state
  const multiple=setup(true,read,[chunk,{...chunk,chunk_id:'other'}]).state
  await settled()
  assert.equal(missing.selected.value,undefined)
  assert.equal(multiple.selected.value,undefined)
  assert.equal(reads,1)
})

test('feedback ratings and reasons resolve through the production i18n path in every locale', () => {
  for (const [locale, labels] of Object.entries(LOCALE_BUNDLES)) {
    const { global } = createI18n({
      legacy: false, locale, fallbackLocale: false, missingWarn: false, messages: { [locale]: labels },
    })
    for (const key of [...Object.values(model.feedbackRatingKeys), ...Object.values(model.feedbackReasonKeys)]) {
      const text = global.t(key)
      assert.ok(text.trim() && text !== key, locale + ': ' + key)
    }
  }
})

test('the approval modal is stacked above the record drawer', () => {
  const drawer = readFileSync(new URL('../../components/settings/SettingDrawer.vue', import.meta.url), 'utf8')
  const drawerZ = Number(drawer.match(/zIndex:\s*(\d+)/)?.[1])
  const view = readFileSync(new URL('./BusinessView.vue', import.meta.url), 'utf8')
  const dialog = view.match(/<t-dialog [^>]*v-model:visible="confirmationOpen"[^>]*>/)?.[0] || ''
  assert.ok(Number(dialog.match(/:z-index="(\d+)"/)?.[1]) > drawerZ)
})

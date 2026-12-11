import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { compileScript, parse } from '@vue/compiler-sfc'
import { renderToString } from '@vue/server-renderer'
import * as vue from 'vue'
import ts from 'typescript'
import * as attachmentUtils from '../utils/relatedAttachments'

test('actual card component keeps ambiguous files in closed disclosure; rendering never downloads', async () => {
  const { descriptor } = parse(readFileSync(new URL('./RelatedAttachments.vue', import.meta.url), 'utf8'))
  const source = compileScript(descriptor, { id: 'related-attachment-test', inlineTemplate: true }).content
  const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText
  let downloads = 0
  const exports: { default?: vue.Component } = {}
  const imports: Record<string, unknown> = { vue, 'tdesign-vue-next': {},
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    '@/utils/relatedAttachments': attachmentUtils, '@/api/relatedAttachments': { downloadRelatedAttachment: () => downloads++ },
  }
  runInNewContext(compiled, { exports, require: (name: string) => { if (!(name in imports)) throw Error(name); return imports[name] } })
  const item = { knowledge_id: 'file', knowledge_base_id: 'kb', parent_document_id: 'parent', file_name: 'claim.docx',
    download_url: '/api/v1/knowledge/file/download', attachment_sequence: 1 }
  async function render(status: string, names: Partial<typeof item> & { display_name?: string; original_filename?: string; parent_title?: string } = {}) {
    const session = { knowledge_references: [{ knowledge_id: 'parent', related_attachments: [{ ...item, ...names, mapping_status: status }] }] }
    const app = vue.createSSRApp(exports.default!, { session, answer: names.display_name || '请填写附件1' })
    for (const name of ['t-tag', 't-button', 't-icon']) app.component(name, vue.defineComponent({ setup: (_, { slots }) => () => vue.h('span', slots.default?.()) }))
    return renderToString(app)
  }
  const uncertain = await render('candidate')
  assert.match(uncertain, /<details(?:\s[^>]*)?>[\s\S]*?<summary[^>]*>chat.viewRelatedFiles<\/summary>[\s\S]*?claim\.docx/)
  assert.doesNotMatch(uncertain, /<details[^>]*\bopen\b/)
  const confirmed = await render('manual')
  assert.doesNotMatch(confirmed, /<details/)
  assert.match(confirmed, /claim\.docx/)
  const labeled = await render('manual', { display_name: 'Expense form', original_filename: 'original.docx', parent_title: 'Travel policy' })
  assert.match(labeled, /Expense form/)
  assert.match(labeled, /chat\.attachmentOriginalFile/)
  assert.match(labeled, /chat\.attachmentParentTitle/)
  assert.doesNotMatch(confirmed, /chat\.attachmentOriginalFile/)
  assert.equal(downloads, 0)
})

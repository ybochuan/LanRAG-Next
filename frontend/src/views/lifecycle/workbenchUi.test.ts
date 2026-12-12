import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8')
const view = read('./LifecycleView.vue')
const attachment = read('./AttachmentWorkbench.vue')
const drawer = read('../../components/settings/SettingDrawer.vue')

test('long names give up width before the tree toggle or attachment count wraps', () => {
  assert.ok(/\.document-title-row\s*\{[^}]*flex-wrap:nowrap/.test(view))
  assert.ok(/\.document-title-row \.document-link\s*\{[^}]*flex:1 1 0/.test(view))
  assert.ok(view.includes(':title="group.parent.title || group.parent.document_id"'))
  assert.ok(view.includes(':title="child.title || child.annex_original || child.document_id"'))
})

test('small workbench leaves room for rows and still mounts its tag controls', () => {
  assert.ok(/#panel-documents\s*\{[^}]*min-height:2\d\dpx/.test(view))
  const filters = read('./WorkbenchTagFilters.vue')
  assert.ok(filters.includes(':aria-expanded=') && filters.includes('aria-controls='))
  assert.ok(filters.includes('tag-filter-pending'))
})

test('attachment dialogs sit above resize handle and keep keyboard access inside', () => {
  const handleZ = Number(drawer.match(/\.setting-drawer-resize-handle\s*\{[^}]*z-index:\s*(\d+)/)?.[1])
  const dialogs = attachment.match(/<t-dialog\b[\s\S]*?<\/t-dialog>/g)!
  assert.equal(dialogs.length, 6)
  for (const dialog of dialogs) {
    assert.ok(Number(dialog.match(/:z-index="(\d+)"/)?.[1]) > handleZ)
    assert.ok(dialog.includes('@opened=') && dialog.includes('@closed='))
  }
  assert.ok(view.includes(':resizable="!attachmentWorkspace?.readerDirty()"'))
  assert.ok(view.includes('containTabFocus(') && attachment.includes('containTabFocus('))
})

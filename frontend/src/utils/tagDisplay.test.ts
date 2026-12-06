import assert from 'node:assert/strict'
import test from 'node:test'
import { describeTag, isGovernanceTag, tagDisplayName, tagDisplayTitle } from './tagDisplay'

const messages: Record<string, string> = {
  'workbench.states.active': '生效中',
  'knowledgeBase.tagDisplay.family': '版本族',
  'knowledgeBase.tagDisplay.relationPrefix': '关系',
  'knowledgeBase.tagDisplay.domain': '领域',
  'knowledgeBase.tagDisplay.parse': '解析范围',
  'knowledgeBase.tagDisplay.relation.amends': '修订',
  'knowledgeBase.tagDisplay.unmapped': '未配置映射',
  'knowledgeBase.tagDisplay.familyValue.attachment': '附件',
}
const t = (key: string) => messages[key] ?? key

test('business tags keep their stored names', () => {
  assert.equal(tagDisplayName('附件', t), '附件')
  assert.equal(tagDisplayTitle('附件', t), '附件')
  assert.equal(isGovernanceTag('附件'), false)
})

test('lifecycle governance tags use the existing state dictionary', () => {
  const display = describeTag('gov:state:active', t)
  assert.equal(display.label, '生效中')
  assert.equal(display.raw, 'gov:state:active')
  assert.equal(display.mapped, true)
  assert.equal(display.kind, 'lifecycle')
})

test('unknown lifecycle states stay recognizable and are marked unmapped', () => {
  assert.equal(tagDisplayName('gov:state:unknown-state', t), 'gov:state:unknown-state')
  assert.equal(tagDisplayTitle('gov:state:unknown-state', t), 'gov:state:unknown-state · 未配置映射')
})

test('relation governance tags use the relation dictionary', () => {
  assert.equal(tagDisplayName('gov:relation:amends', t), '关系 · 修订')
  assert.equal(tagDisplayName('gov:relation:unknown-edge', t), 'gov:relation:unknown-edge')
  assert.equal(tagDisplayTitle('gov:relation:unknown-edge', t), 'gov:relation:unknown-edge · 未配置映射')
})

test('family governance tags keep a short identifier', () => {
  assert.equal(tagDisplayName('gov:family:59b8396eed05eafef936e3caeef68bd1', t), '版本族 · 59b8396e…')
})

test('builtin attachment family tag shows its localized name', () => {
  const display = describeTag('gov:family:attachment', t)
  assert.equal(display.label, '附件')
  assert.equal(display.governance, true)
  assert.equal(display.kind, 'family')
})

test('unknown governance namespaces are never silently rewritten', () => {
  const display = describeTag('gov:custom:value', t)
  assert.equal(display.label, 'gov:custom:value')
  assert.equal(display.mapped, false)
  assert.equal(display.kind, 'unknown')
})

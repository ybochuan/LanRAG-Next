import assert from 'node:assert/strict'
import test from 'node:test'
import { answerAttachments, answerAttachmentCards, relatedAttachments, attachmentAtTarget } from './relatedAttachments'

const child = { knowledge_id: 'child', knowledge_base_id: 'kb-a', parent_document_id: 'parent', file_name: '附件表格.docx', download_url: '/api/v1/knowledge/child/download' }
test('parent and direct attachment hits produce one download card in RAG and Agent', () => {
  const metadata = { related_attachments: JSON.stringify([child]) }
  const session = { knowledge_references: [{ knowledge_id: 'parent', metadata }, { knowledge_id: 'child', metadata }], agentEventStream: [{ tool_data: { results: [{ metadata }] } }] }
  assert.deepEqual(relatedAttachments(session), [child])
  assert.deepEqual(relatedAttachments({ agentEventStream: session.agentEventStream }), [child])
})
test('invalid metadata, foreign URLs and mismatched document paths cannot become download cards', () => {
  const bad = [undefined, '{', [{ ...child, download_url: 'https://outside.invalid/download' }], [{ ...child, download_url: '/api/v1/knowledge/other/download' }]]
  for (const value of bad) assert.deepEqual(relatedAttachments({ knowledge_references: [{ metadata: { related_attachments: value } }] }), [])
})
test('Markdown download interception only matches a currently listed attachment', () => {
  const session = { knowledge_references: [{ metadata: { related_attachments: JSON.stringify([child]) } }] }
  const target = { closest: () => ({ getAttribute: () => child.download_url }) }
  assert.deepEqual(attachmentAtTarget(target, session), child)
  assert.equal(attachmentAtTarget(target, {}), undefined)
})
test('trusted MCP structured results reuse the related-file cards', () => {
  assert.deepEqual(relatedAttachments({ agentEventStream: [{ tool_data: { structured_content: { related_attachments: [child] } } }] }), [child])
})

test('cards group by parent and sort by attachment sequence', () => {
  const attachment = (id: string, parent: string, sequence: number) => ({
    ...child,
    knowledge_id: id,
    parent_document_id: parent,
    file_name: `annex-0${sequence}.docx`,
    download_url: `/api/v1/knowledge/${id}/download`,
    attachment_sequence: sequence,
  })
  const session = {
    knowledge_references: [{
      metadata: { related_attachments: [attachment('a4', 'parent-a', 4), attachment('b2', 'parent-b', 2), attachment('a2', 'parent-a', 2), attachment('b1', 'parent-b', 1)] },
    }],
  }
  assert.deepEqual(relatedAttachments(session).map(item => item.knowledge_id), ['a2', 'a4', 'b1', 'b2'])
})

test('answer attachments stay limited to files the answer names or links', () => {
  const other = { ...child, knowledge_id: 'other', file_name: 'annex-04.docx', download_url: '/api/v1/knowledge/other/download' }
  const session = { knowledge_references: [{ metadata: { related_attachments: [child, other] } }] }
  assert.deepEqual(answerAttachments(session, '请参考附件表格.docx 的说明').map(item => item.knowledge_id), ['child'])
  assert.deepEqual(answerAttachments(session, '详见 /api/v1/knowledge/other/download').map(item => item.knowledge_id), ['other'])
  assert.deepEqual(answerAttachments(session, '这里没有提到附件'), [])
})

test('answer attachments do not expand through the shared parent title', () => {
  const linked = { ...child, reference_title: '上门服务管理办法', parent_title: '上门服务管理办法' }
  const session = { knowledge_references: [{ metadata: { related_attachments: [linked] } }] }
  assert.deepEqual(answerAttachments(session, '《上门服务管理办法》适用于本次业务'), [])
})

test('answer attachments match a file stem without matching a longer annex number', () => {
  const annex = { ...child, knowledge_id: 'annex', file_name: 'annex-03.docx', download_url: '/api/v1/knowledge/annex/download' }
  const session = { knowledge_references: [{ metadata: { related_attachments: [annex] } }] }
  assert.deepEqual(answerAttachments(session, 'annex-03 的表格').map(item => item.knowledge_id), ['annex'])
  assert.deepEqual(answerAttachments(session, 'annex-030 的表格'), [])
})

const numbered = { ...child, mapping_status: 'confirmed', reference_title: '费用申请表', reference_excerpt: '附件1：《费用申请表》', attachment_sequence: 7 }
const parentHit = (...items: any[]) => ({ knowledge_id: child.parent_document_id, metadata: { related_attachments: items } })
const answer = '请填写附件１。'
const selection = (rows: any[], text = answer) => answerAttachmentCards({ knowledge_references: rows }, text)

test('number uses verified reference tied to the title, not extractor order', () => {
  assert.deepEqual(selection([parentHit(numbered)]).direct, [numbered])
  for (const ref of ['另见附件1；本表为《费用申请表》', '附件1：《费用申请表》；附件2：另一张表']) {
    assert.deepEqual(selection([parentHit({ ...numbered, reference_excerpt: ref })]).direct, [])
  }
  assert.equal(selection([parentHit(numbered)], '请填写附件7').direct.length, 0)
  assert.equal(selection([parentHit({ ...numbered, mapping_status: 'manual', attachment_sequence: 1, reference_excerpt: '' })]).direct.length, 1)
})

test('duplicate, disputed, partial and unrelated parent hits never infer the intended file', () => {
  const second = { ...numbered, knowledge_id: 'other', download_url: '/api/v1/knowledge/other/download' }
  for (const rows of [
    [parentHit(numbered, second)],
    [parentHit(numbered, { ...second, mapping_status: 'candidate' })],
    [parentHit(numbered), { knowledge_id: 'unrelated' }],
    [{ ...parentHit(numbered), knowledge_id: 'child' }],
    [parentHit(numbered), { knowledge_id: 'other-parent', metadata: { related_attachments: [{ ...second, parent_document_id: 'other-parent' }] } }],
    [parentHit(...Array(32).fill(numbered))],
  ]) {
    const { direct, related } = selection(rows)
    assert.deepEqual(direct, [])
    assert.ok(related.length >= 1)
    assert.equal(new Set(related.map(item => item.knowledge_id)).size, related.length)
  }
})

test('a numeric-only filename stem must not bypass scope and mapping checks', () => {
  const item = { ...numbered, file_name: '附件1.docx', mapping_status: 'candidate' }
  assert.deepEqual(selection([parentHit(item)], '请填写附件1').direct, [])
  assert.deepEqual(selection([parentHit(item)], '请下载附件1.docx').direct, [item])
  for (const text of ['附件11', '附件1A', '附件1.2', '附件1-2']) assert.deepEqual(selection([parentHit(numbered)], text).direct, [])
})

test('fallback is opt-in for unresolved numbers, contains no forged link or duplicate direct card', () => {
  const bad = { ...numbered, download_url: 'https://invalid.example/file' }
  assert.deepEqual(selection([parentHit(bad)]), { direct: [], related: [] })
  assert.deepEqual(selection([parentHit(numbered)], '一般事项'), { direct: [], related: [] })
  assert.deepEqual(selection([parentHit(numbered)], '请填写附件1、另见附件9'), { direct: [numbered], related: [] })
})

test('only typed MCP supplements retain their role; supplements never resolve an ordinal', () => {
  const row = { document_id: 'parent', supplements: [numbered], related_attachments: [numbered] }
  const s = { agentEventStream: [{ tool_data: { structured_content: row } }] }
  const cards = answerAttachmentCards(s, answer)
  assert.deepEqual(cards.direct, [])
  assert.equal(cards.related[0].kind, 'supplement')
  assert.equal(relatedAttachments({ knowledge_references: [parentHit({ ...numbered, kind: 'supplement' })] })[0].kind, undefined)
})

test('foreign or extended URLs cannot vouch for a native card or numbered mention', () => {
  for (const text of ['https://foreign.example' + child.download_url, child.download_url + '?sig=1', 'https://foreign.example/附件1']) {
    assert.deepEqual(selection([parentHit(numbered)], text), { direct: [], related: [] })
  }
})

test('ambiguous literal filename is not a definite citation; trusted explicit link still wins', () => {
  const other = { ...numbered, knowledge_id: 'another', download_url: '/api/v1/knowledge/another/download' }
  const rows = [parentHit(numbered, other)]
  assert.deepEqual(selection(rows, numbered.file_name).direct, [])
  assert.equal(selection(rows, numbered.file_name).related.length, 2)
  assert.deepEqual(selection(rows, numbered.download_url).direct, [numbered])
})

test('card identity includes the parent and its pinned source version, never title years', () => {
  const hit = (v: string) => ({ knowledge_id: 'parent', knowledge_base_id: 'kb-a',
    metadata: { source_version_id: v, related_attachments: JSON.stringify([{ ...numbered, parent_title: 'Policy 2024' }]) } })
  const session = { knowledge_references: [hit('v1'), hit('v1'), hit('v2')], agentEventStream: [{ tool_data: { results: [hit('v2')] } }] }
  assert.deepEqual(relatedAttachments(session).map(file => file.sourceVersion), ['v1', 'v2'])
  assert.equal(answerAttachmentCards(session, answer).direct.length, 0)
  assert.equal(relatedAttachments({ knowledge_references: [parentHit(numbered), parentHit({ ...numbered, parent_document_id: 'p2' })] }).length, 2)
  assert.equal(answerAttachmentCards(session, numbered.download_url).related.length, 2)
  const wrong = { ...hit('v1'), knowledge_id: 'child' }
  assert.equal(relatedAttachments({ knowledge_references: [wrong] })[0].sourceVersion, undefined)
})

test('pinned parent download request surfaces only confirmed browse cards, without claiming citations', () => {
  const item = { ...child, mapping_status: 'manual' }
  const row = {
    knowledge_id: 'parent', knowledge_base_id: 'kb-a',
    metadata: { source_version_id: 'vp', selected_attachment_download: 'vp', related_attachments: JSON.stringify([item]) },
  }
  const answer = '请看这份制度的原文。'
  const session = { knowledge_references: [row] }
  assert.deepEqual(answerAttachmentCards(session, answer, true), { direct: [], related: [{ ...item, sourceVersion: 'vp' }] })
  assert.deepEqual(answerAttachments(session, answer), [])
  assert.deepEqual(answerAttachmentCards(session, answer), { direct: [], related: [] })
  for (const invalid of [
    { ...row, knowledge_id: 'foreign' },
    { ...row, knowledge_base_id: 'other' },
    { ...row, metadata: { ...row.metadata, selected_attachment_download: '' } },
    { ...row, metadata: { ...row.metadata, source_version_id: '' } },
    { ...row, metadata: { ...row.metadata, source_version_id: 'new' } },
    { ...row, metadata: { ...row.metadata, related_attachments: JSON.stringify([item, item]) } },
    ...['template', 'candidate', 'unmatched'].map(mapping_status => ({
      ...row, metadata: { ...row.metadata, related_attachments: JSON.stringify([{ ...item, mapping_status }]) },
    })),
  ]) assert.deepEqual(answerAttachmentCards({ knowledge_references: [invalid] }, answer, true).related, [])
  assert.deepEqual(answerAttachmentCards({ agentEventStream: [{ tool_data: { results: [row] } }] }, answer, true).related, [])
  assert.deepEqual(answerAttachmentCards({ knowledge_references: [row, row] }, answer, true).related, [])
})

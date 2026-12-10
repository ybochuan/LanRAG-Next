import assert from 'node:assert/strict'
import test from 'node:test'
import { type VerifiedRelation } from './readerRelations'
import * as relations from './readerRelations'
const groupReaderRelations = relations.groupReaderRelations

const edge = (document_id: string, edge_type: string, direction = 'outgoing', relation_id = document_id): VerifiedRelation => ({
  key: relation_id,
  title: 'Document ' + document_id,
  row: { knowledge_base_id: 'kb', document_id, edge_type, direction, relation_id, confidence: 1 },
})

test('separates citation directions and counts distinct verified documents within each group', () => {
  const first = edge('policy', 'cites')
  const second = edge('policy', 'cites', 'outgoing', 'different-record')
  const groups = groupReaderRelations([edge('other', 'cites', 'incoming'), second, first, edge('policy', 'cites', 'incoming', 'incoming-record')])
  assert.deepEqual(groups.map(group => [group.key, group.documents.length]), [['citesOut', 1], ['citesIn', 2]])
  assert.deepEqual(groups[0].documents[0].edges, [second, first])
})

test('keeps lifecycle directions, attachments and other readable edges without a graph or empty groups', () => {
  const outgoing = edge('old', 'supersedes')
  const incoming = edge('new', 'repeals', 'incoming')
  const attached = edge('template', 'template_for')
  assert.deepEqual(groupReaderRelations([]), [])
  const groups = groupReaderRelations([attached, incoming, outgoing])
  assert.deepEqual(groups.map(group => group.key), ['history', 'companion'])
  assert.deepEqual(groups[0].documents.map(doc => doc.edges[0].row.direction), ['incoming', 'outgoing'])
  assert.equal(groups[1].hasOther, false)
  const supplementary = groupReaderRelations([attached, edge('note', 'reading_note'), edge('misc', 'related_to')])
  assert.equal(supplementary[0].hasOther, true)
  assert.deepEqual(supplementary[0].documents.map(doc => doc.id), ['template', 'note', 'misc'])
})

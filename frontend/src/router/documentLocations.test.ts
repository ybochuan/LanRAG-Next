import assert from 'node:assert/strict'
import test from 'node:test'
import { resolveLiteLineageLink } from './documentLocations'

test('a readable graph bookmark opens the associations of the same document and library', async () => {
  for (const root of [{ node: 'policy' }, { id: 'policy' }]) {
    const reads: string[] = []
    const target = await resolveLiteLineageLink({ kb: 'library', ...root, associationFrom: 'other' }, async id => {
      reads.push(id)
      return { success: true, data: { id, knowledge_base_id: 'library' } }
    })
    assert.deepEqual(reads, ['policy'])
    assert.deepEqual(target, { name: 'documents', query: { kb: 'library', view: 'associations', relationEndpoint: 'policy', relationDocument: 'policy' }, replace: true })
  }
})

test('missing, forbidden and mismatched graph bookmarks fall back within the linked library', async () => {
  for (const status of [404, 403, 200]) {
    const target = await resolveLiteLineageLink({ kb: 'library', node: 'policy', associationFrom: 'other' }, async id => {
      if (status !== 200) throw { $httpStatus: status }
      return { success: true, data: { id, knowledge_base_id: 'other' } }
    })
    assert.deepEqual(target, { name: 'documents', query: { kb: 'library' }, replace: true })
  }
})

test('unscoped, unrooted or ambiguous graph bookmarks do not probe for a document', async () => {
  for (const query of [{ node: 'policy' }, { kb: 'library', relationEndpoint: 'policy' }, { kb: 'library', node: ['a', 'b'], id: 'policy' }]) {
    let reads = 0
    const target = await resolveLiteLineageLink(query, async () => { reads++ })
    assert.equal(reads, 0)
    assert.deepEqual(target, { name: 'documents', query: { kb: query.kb || '' }, replace: true })
  }
})

test('a bookmark without a library stays inside the library the workbench already shows', async () => {
  const reads: string[] = []
  const same = await resolveLiteLineageLink({ node: 'policy' }, async id => {
    reads.push(id)
    return { success: true, data: { id, knowledge_base_id: 'library' } }
  }, 'library')
  assert.deepEqual(reads, ['policy'])
  assert.deepEqual(same, { name: 'documents', query: { kb: 'library', view: 'associations', relationEndpoint: 'policy', relationDocument: 'policy' }, replace: true })

  const foreign = await resolveLiteLineageLink({ node: 'policy' }, async id => ({ success: true, data: { id, knowledge_base_id: 'other' } }), 'library')
  assert.deepEqual(foreign, { name: 'documents', query: { kb: 'library' }, replace: true })

  const denied = await resolveLiteLineageLink({ node: 'policy' }, async () => { throw { $httpStatus: 403 } }, 'library')
  assert.deepEqual(denied, { name: 'documents', query: { kb: 'library' }, replace: true })
})

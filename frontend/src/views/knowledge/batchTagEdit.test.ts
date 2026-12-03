import assert from 'node:assert/strict';
import test from 'node:test';
import { saveBatchTagEdit } from './batchTagEdit';

const tag = (id: string, name = id) => ({ id, name, knowledge_base_id: 'kb', tenant_id: 7 });
const document = (id: string, tags: ReturnType<typeof tag>[]) => ({
  success: true,
  data: { knowledge_id: id, knowledge_base_id: 'kb', tenant_id: 7, tags_verified: true, tags },
});

test('batch tag edits preserve per-document manual and governance tags', async () => {
  const documents = {
    a: document('a', [tag('a-only'), tag('old-shared'), tag('active', 'gov:state:active')]),
    b: document('b', [tag('b-only'), tag('old-shared'), tag('stale', 'gov:state:stale')]),
  };
  const writes: unknown[] = [];
  await saveBatchTagEdit('kb', ['a', 'b'], ['old-shared'], ['new-shared'],
    async id => documents[id as keyof typeof documents], async data => writes.push(data));
  assert.deepEqual(writes, [{
    kb_id: 'kb', batch_edit_version: 1, updates: { a: ['a-only', 'active', 'new-shared'], b: ['b-only', 'stale', 'new-shared'] },
  }]);
});

test('a stale, mismatched or unavailable Core read stops the entire batch', async () => {
  const old = document('b', []);
  const { tags_verified: _, ...legacyData } = old.data;
  const reads = [
    async () => ({ ...old, data: legacyData }) as typeof old,
    async () => document('different-document', []),
    async () => { throw new Error('404'); },
  ];
  for (const read of reads) {
    await assert.rejects(saveBatchTagEdit('kb', ['a', 'b'], [], ['new-shared'],
      async id => id === 'a' ? document('a', [tag('manual')]) : read(),
      async () => assert.fail('unverified batch sent a write')));
  }
});

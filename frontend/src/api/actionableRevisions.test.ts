import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { fixture } from '../test-utils/vueFixture.ts'

test('revision task requests require the queue response; history and record retain the original array contract', async t => {
  const calls: string[] = []
  let data: unknown = []
  const business = fixture(t).evaluate(`import { URLSearchParams } from 'node:url'\n${readFileSync(new URL('./business.ts', import.meta.url), 'utf8')}`, {
    'node:url': { URLSearchParams },
    '@/utils/request': { get: async (url: string) => { calls.push(url); return {success:true, data} } },
    '@/api/knowledge-base': {}, './requestCache': {},
  })
  for (const legacy of [[], [{id:'r',status:'approved'}]]) {
    data = legacy
    await assert.rejects(business.list('kb','revision',2,'','workbench-actionable'), /business_actionable_unavailable/)
  }
  const row = {id:'r', status:'approved', revision:2, workbench_reason:'revision_publish'}
  data = {state:'workbench-actionable',items:[row]}
  assert.deepEqual(await business.list('kb','revision',2,'','workbench-actionable'), [row])
  assert.match(calls.at(-1)!, /revision_list\?page=2.*state=workbench-actionable/)
  data = [row]
  assert.deepEqual(await business.list('kb','revision',1,'r'), [row])
  assert.doesNotMatch(calls.at(-1)!, /state=/)
})

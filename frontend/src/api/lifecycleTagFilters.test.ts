import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import ts from 'typescript'

const source = readFileSync(new URL('./lifecycle.ts', import.meta.url), 'utf8')
const compiled = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText

function fixture(core: boolean, host: boolean, applied?: boolean) {
  const urls: string[] = []
  const signals: (AbortSignal | undefined)[] = []
  const exports: Record<string, typeof import('./lifecycle').overview> = {}
  new Function('require', 'exports', compiled)((path: string) => {
    if (path === '@/utils/request') {
      return { get: async (url: string, options?: { signal?: AbortSignal }) => {
        urls.push(url)
        signals.push(options?.signal)
        return {
          success: true,
          workbench_tag_filter_version: core ? 2 : undefined,
          data: {
            list_mode: 'main', documents: [], total: 0,
            tag_filter_version: host ? 2 : undefined, tag_filter_applied: applied,
          },
        }
      } }
    }
    if (path === './requestCache') return {}
    throw new Error(path)
  }, exports)
  return { overview: exports.overview!, urls, signals }
}

const sort = { by: 'title', order: 'asc' } as const
const groups = { ordinary: ['purchase', 'control'], state: ['active'] }

test('apply carries v2 groups on the requested page and clear omits the filter', async () => {
  const { overview, urls, signals } = fixture(true, true, true)
  const { signal } = new AbortController()
  const selected = await overview('kb', 2, '', '', 20, sort, groups, signal)
  assert.equal(signals[0], signal)
  assert.equal(selected.tag_filter_version, 2)
  const request = new URL(urls[0]!, 'http://localhost')
  assert.equal(request.searchParams.get('page'), '2')
  assert.deepEqual(JSON.parse(request.searchParams.get('tag_filter')!), { version: 2, groups })
  await overview('kb', 1, '', '', 20, sort)
  assert.equal(new URL(urls[1]!, 'http://localhost').searchParams.has('tag_filter'), false)
})

test('a filtered page requires acknowledgements from Core and Host', async () => {
  for (const [core, host, applied] of [[false, true, true], [true, false, undefined], [true, true, false]] as const) {
    const { overview } = fixture(core, host, applied)
    if (!core || !host) assert.equal((await overview('kb', 1, '', '', 20, sort)).tag_filter_version, undefined)
    await assert.rejects(overview('kb', 1, '', '', 20, sort, groups), /tag_filter_unavailable/)
  }
})

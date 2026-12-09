import test from 'node:test'
import assert from 'node:assert/strict'
import type { Instance, Probe } from '../../api/modelSupervisor'
import { useProbeState } from './probeState'

const item = (change: Partial<Instance> = {}): Instance => ({
  id: 'local', model: 'test', port: 8081, gpu_layers: 0, task_type: 'embedding',
  status: 'running', pid: 5, started_at: 't1', endpoint: { url: 'http://localhost:8081' }, ...change
})
const result: Probe = { reachability: 'loopback', embedding_dim: 768, health_latency_ms: 20 }
test('status reads are latest-issued-wins; unchanged polls preserve measurements', () => {
  const p = useProbeState(), old = p.issue(), current = p.issue()
  assert.ok(p.accept(current, [item()]))
  assert.equal(p.accept(old, []), false)
  assert.equal(p.state.get('local')?.phase, 'untested')
  const req = p.begin('local')!
  assert.equal(p.state.get('local')?.phase, 'probing')
  assert.equal(p.begin('local'), undefined)
  assert.ok(p.finish(req, result))
  p.accept(p.issue(), [item()])
  assert.deepEqual(p.state.get('local')?.result, result)
})
test('same ID replacement, stop, removal and re-add never inherit an old response', () => {
  for (const next of [item({ pid: 6 }), item({ started_at: 't2' }), item({ status: 'stopped' }), undefined]) {
    const p = useProbeState()
    p.accept(p.issue(), [item()])
    const first = p.begin('local')!
    p.accept(p.issue(), next ? [next] : [])
    if (!next || next.status !== 'running') {
      assert.equal(p.begin('local'), undefined)
      p.accept(p.issue(), [item()])
    }
    const fresh = p.begin('local')!
    assert.equal(p.finish(first, result), false)
    assert.equal(p.state.get('local')?.phase, 'probing')
    assert.ok(p.finish(fresh, { reachability: 'unverified' }))
    assert.equal(p.state.get('local')?.result?.reachability, 'unverified')
  }
})
test('stop invalidates displayed success; transport errors never imply measured failure', () => {
  const p = useProbeState()
  p.accept(p.issue(), [item()])
  p.finish(p.begin('local')!, result)
  p.accept(p.issue(), [item({ status: 'stopped' })])
  assert.equal(p.state.get('local')?.phase, 'stale')
  assert.equal(p.state.get('local')?.result, undefined)
  p.accept(p.issue(), [item()])
  assert.ok(p.finish(p.begin('local')!))
  assert.equal(p.state.get('local')?.phase, 'untested')
})

test('page polls only status/catalog; manual probes are scoped and cards use current evidence', async () => {
  const { readFile } = await import('node:fs/promises')
  const source = await readFile(new URL('./ModelSupervisorView.vue', import.meta.url), 'utf8')
  const poll = source.split('async function refreshStatuses()')[1]!.split('onBeforeUnmount')[0]!
  assert.match(poll, /probeState\.accept\(ticket, listed\.instances\)/)
  assert.doesNotMatch(poll, /api\.probe\(|probeOne\(|await reload\(/)
  assert.match(source, /probeState\.begin\(id\)/)
  assert.match(source, /probeState\.finish\(request, result\.probe\)/)
  assert.match(source, /v-if="probe" class="reach"/)
  assert.match(source, /@click="probeOne\(item\.id\)"/)
})

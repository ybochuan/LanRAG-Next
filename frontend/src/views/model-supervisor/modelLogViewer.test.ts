import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { fixture, flush } from '../../test-utils/vueFixture'

function setup(t: TestContext) {
  const calls: { id: string, cursor: number, done: (seq: number, count?: number) => void, reject: (cause: unknown) => void }[] = []
  const { vm, close } = fixture(t).component(new URL('./ModelSupervisorView.vue', import.meta.url), {
    '@/utils/confirm': {},
    '@/api/modelSupervisor': {
      isPackagedDesktop: () => false, token: () => '', isAuthFailure: () => false, SupervisorError: class extends Error {},
      logs(id: string, cursor: number) {
        return new Promise((resolve, reject) => calls.push({ id, cursor, reject, done(seq, count = 1) {
          resolve({ next: seq, lines: Array.from({ length: count }, (_, i) => ({ seq: seq - count + i + 1, content: id })) })
        } }))
      },
    },
  })
  return { calls, vm, close }
}

test('late A logs cannot append to B or overwrite its cursor', async t => {
  const { vm, calls } = setup(t)
  vm.toggleLogs('A')
  vm.toggleLogs('B')
  calls[1].done(45)
  await flush()
  calls[0].done(72)
  await flush()
  assert.equal(vm.logLines.map((x: { content: string }) => x.content).join(','), 'B')
  void vm.pullLogs()
  assert.equal(calls[2].id, 'B')
  assert.equal(calls[2].cursor, 45)
})

test('duplicate ticks coalesce; closing/reopening the same id invalidates the old failure', async t => {
  const { vm, calls } = setup(t)
  vm.toggleLogs('A')
  void vm.pullLogs()
  assert.equal(calls.length, 1)
  vm.toggleLogs('A')
  vm.toggleLogs('A')
  calls[0].reject('obsolete')
  await flush()
  assert.equal(vm.logError, '')
  void vm.pullLogs()
  assert.equal(calls.length, 2)
  calls[1].done(601, 601)
  await flush()
  assert.equal(vm.logLines.length, 500)
  void vm.pullLogs()
  assert.equal(calls[2].cursor, 601)
  calls[2].reject('read failed')
  await flush()
  assert.equal(vm.logError, 'common.operationFailed')
  assert.equal(vm.error, '')
})

test('unmount invalidates pending reads without changing displayed logs', async t => {
  const { vm, close, calls } = setup(t)
  vm.toggleLogs('A')
  close()
  calls[0].done(9)
  await flush()
  assert.equal(vm.logLines.length, 0)
})

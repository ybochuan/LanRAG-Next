import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import type { Instance, InstanceStatus, SpecInput } from '../../api/modelSupervisor'
import { fixture, flush } from '../../test-utils/vueFixture'

function model(id: string, status: InstanceStatus): Instance {
  return { id, status, port: id === 'A' ? 8081 : 8082, model: id + '.gguf',
    task_type: 'embedding', gpu_layers: 1, endpoint: { url: 'http://127.0.0.1' } }
}

function setup(t: TestContext, initial: Instance[], reloadFrom = initial) {
  const calls: { action: 'start' | 'stop', id: string, force?: boolean,
    done: (instance: Instance) => void, reject: (cause: unknown) => void }[] = []
  const confirms: { title: string, decide: (proceed: boolean) => void }[] = []
  const list = { current: reloadFrom, read: () => Promise.resolve({ instances: list.current }) }
  function request(action: 'start' | 'stop', id: string, force?: boolean) {
    return new Promise((resolve, reject) => calls.push({ action, id, force, reject,
      done: instance => resolve({ instance }),
    }))
  }
  const { vm, close } = fixture(t).component(new URL('./ModelSupervisorView.vue', import.meta.url), {
    '@/utils/confirm': {
      confirmAction: ({ title }: { title: string }) => new Promise<boolean>(decide => confirms.push({ title, decide })),
    },
    '@/api/modelSupervisor': {
      isPackagedDesktop: () => false, token: () => '', isAuthFailure: () => false, SupervisorError: class extends Error {},
      isCapacityRefusal: (cause: unknown) => cause === 'capacity',
      start: (spec: SpecInput, force: boolean) => request('start', spec.id, force),
      stop: (id: string) => request('stop', id),
      list: () => list.read(),
      resources: async () => undefined, catalog: async () => undefined, probe: async () => ({}),
    },
  })
  vm.hasToken = true
  vm.instances = initial
  return { vm, close, calls, confirms, list }
}

function card(vm: any, id: string) {
  return vm.cards.find((entry: { item: Instance }) => entry.item.id === id)
}

test('two cards keep their own action while the faster card finishes; the same card cannot send a duplicate', async t => {
  const a = model('A', 'stopped'), b = model('B', 'running')
  const { vm, calls, list } = setup(t, [a, b])
  const start = vm.doStart(a)
  const duplicate = vm.doStart(a)
  const stop = vm.doStop(b)
  assert.deepEqual(calls.map(x => [x.action, x.id]), [['start', 'A'], ['stop', 'B']])
  assert.equal(card(vm, 'A').action, 'start')
  assert.equal(card(vm, 'B').action, 'stop')
  list.current = [model('A', 'starting'), model('B', 'stopped')]
  calls[1].done(list.current[1])
  await stop; await flush()
  assert.equal(card(vm, 'A').item.status, 'starting')
  assert.equal(card(vm, 'A').action, 'start', 'a refresh must not change the action label')
  assert.equal(card(vm, 'B').action, undefined)
  assert.equal(card(vm, 'B').item.status, 'stopped')
  await vm.doStop(a)
  assert.equal(calls.length, 2, 'cannot stop while this card is still starting')
  list.current = [model('A', 'running'), list.current[1]]
  calls[0].done(list.current[0])
  await start; await duplicate; await flush()
  assert.equal(card(vm, 'A').action, undefined)
  assert.equal(card(vm, 'A').item.status, 'running')
})

test('an operation error stays on its card after a different card succeeds and refreshes', async t => {
  const a = model('A', 'stopped'), b = model('B', 'running')
  const { vm, calls, list } = setup(t, [a, b])
  const start = vm.doStart(a), stop = vm.doStop(b)
  calls[0].reject('A failed')
  await start
  assert.equal(card(vm, 'A').actionError, 'A failed')
  assert.equal(card(vm, 'B').actionError, undefined)
  list.current = [a, model('B', 'stopped')]
  calls[1].done(list.current[1])
  await stop; await flush()
  assert.equal(card(vm, 'A').actionError, 'A failed')
  assert.equal(vm.error, '')
  const retry = vm.doStart(a)
  assert.equal(card(vm, 'A').actionError, undefined)
  list.current = [model('A', 'running'), list.current[1]]
  calls[2].done(list.current[0])
  await retry; await flush()
})

test('capacity confirmation stays with its own card and never forces a cancelled start', async t => {
  const a = model('A', 'stopped'), b = model('B', 'stopped')
  const { vm, calls, confirms } = setup(t, [a, b])
  const startA = vm.doStart(a), startB = vm.doStart(b)
  calls[0].reject('capacity'); calls[1].reject('capacity')
  await flush()
  assert.equal(card(vm, 'A').action, 'start')
  assert.equal(card(vm, 'B').action, 'start')
  assert.match(confirms[0].title, / · A$/)
  assert.match(confirms[1].title, / · B$/)
  confirms[0].decide(false); confirms[1].decide(true)
  await startA; await flush()
  assert.equal(card(vm, 'A').action, undefined)
  assert.equal(card(vm, 'B').action, 'start')
  assert.deepEqual(calls.filter(x => x.force).map(x => x.id), ['B'])
  calls[2].reject('forced B failed')
  await startB
  assert.equal(card(vm, 'B').actionError, 'forced B failed')
  assert.equal(card(vm, 'A').actionError, undefined)
})

test('a list response started before an action cannot revert the returned instance', async t => {
  const a = model('A', 'stopped')
  const { vm, calls, list } = setup(t, [a])
  let finishOlder!: (value: { instances: Instance[] }) => void
  let finishNewer!: (value: { instances: Instance[] }) => void
  list.read = () => new Promise(resolve => {
    if (!finishOlder) finishOlder = resolve
    else finishNewer = resolve
  })
  const older = vm.refreshStatuses()
  const start = vm.doStart(a)
  const running = model('A', 'running')
  calls[0].done(running)
  await start
  finishOlder({ instances: [a] })
  await older
  assert.equal(card(vm, 'A').item.status, 'running')
  await vm.doStart(a)
  assert.equal(calls.length, 1, 'the old stopped card cannot start the current process again')
  finishNewer({ instances: [running] })
  await flush()
})

test('leaving the page during confirmation cannot trigger a forced start', async t => {
  const a = model('A', 'stopped')
  const { vm, calls, confirms, close } = setup(t, [a])
  const start = vm.doStart(a)
  calls[0].reject('capacity')
  await flush()
  close()
  confirms[0].decide(true)
  await flush()
  assert.equal(calls.length, 1)
  await start
})

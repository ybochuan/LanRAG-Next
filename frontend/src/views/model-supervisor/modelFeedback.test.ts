import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { fixture, flush } from '../../test-utils/vueFixture'

function setup(t: TestContext) {
  const state = { offline: false, hostDown: false, starts: 0,
    resources: { state: 'ok', free_gb: 2, total_gb: 8, reserve_gb: 1.5 } }
  const { vm } = fixture(t).component(new URL('./ModelSupervisorView.vue', import.meta.url), {
    'vue-i18n': { useI18n: () => ({ locale: { value: 'zh-CN' }, t: (key: string) => key }) },
    '@/utils/confirm': {},
    '@/api/modelSupervisor': {
      isPackagedDesktop: () => false, token: () => '', isAuthFailure: () => false, SupervisorError: class extends Error {},
      list: async () => {
        if (state.offline) throw new Error('offline')
        return { instances: [] }
      },
      resources: async () => {
        if (state.hostDown) throw new Error('host down')
        return { ...state.resources }
      },
      catalog: async () => undefined,
      start: async () => { state.starts++ },
      logs: async (_id: string, cursor: number) => ({ lines: [{ seq: cursor + 1 }], next: cursor + 1 }),
    },
  })
  vm.hasToken = true
  return { vm, state }
}

test('free VRAM matches the number, including zero; unknown or failed samples discard the old measurement', async t => {
  const { vm, state } = setup(t)
  for (const free of [2, 0, 8]) {
    state.resources.free_gb = free
    await vm.reload()
    assert.equal(vm.freePercent, free / 8 * 100)
  }
  state.resources.state = 'unverified'
  await vm.reload()
  assert.equal(vm.freePercent, null)
  state.resources.state = 'ok'
  await vm.reload()
  state.hostDown = true
  await vm.reload()
  assert.equal(vm.freePercent, null)
})

test('failed lists are not empty lists; a later successful poll clears only the list error', async t => {
  const { vm, state } = setup(t)
  assert.equal(vm.showEmpty, false)
  state.offline = true
  await vm.reload()
  assert.match(vm.listError, /offline/)
  assert.equal(vm.showEmpty, false)
  state.offline = false
  vm.error = 'clipboard'
  await vm.refreshStatuses()
  assert.equal(vm.showEmpty, true)
  assert.equal(vm.listError, '')
  assert.equal(vm.error, 'clipboard')
  state.offline = true
  await vm.refreshStatuses()
  assert.equal(vm.showEmpty, false)
  assert.equal(vm.freePercent, null)
})

test('scrolling back pauses only following; resume catches up and switching cards resets it', async t => {
  const { vm } = setup(t)
  const box = { scrollTop: 0, scrollHeight: 1000, clientHeight: 100 }
  vm.logBox = [box]
  vm.toggleLogs('one')
  await flush()
  box.scrollTop = 40
  vm.onLogScroll({ currentTarget: vm.logBox[0] })
  await vm.pullLogs()
  assert.equal(box.scrollTop, 40)
  assert.equal(vm.logLines.length, 2)
  assert.equal(vm.logCursor, 2)
  vm.resumeLogs()
  assert.equal(box.scrollTop, 1000)
  box.scrollTop = 0
  vm.onLogScroll({ currentTarget: vm.logBox[0] })
  vm.toggleLogs('two')
  await flush()
  assert.equal(vm.logPaused, false)
  assert.equal(vm.logLines.length, 1)
})

test('invalid IDs and reserved ports never reach start, valid custom ports do', async t => {
  const { vm, state } = setup(t)
  vm.catalogData = { models: [{ name: 'local.gguf' }] }
  vm.form.model = 'local.gguf'
  for (const [id, port] of [['', 8081], ['-x', 8081], ['ok', 80], ['ok', 8090], ['ok', 8081.5]]) {
    Object.assign(vm.form, { id, port })
    await vm.doAdd()
    assert.equal(state.starts, 0)
  }
  Object.assign(vm.form, { id: 'model-1', port: 12345 })
  await vm.doAdd()
  assert.equal(state.starts, 1)
})

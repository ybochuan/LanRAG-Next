import assert from 'node:assert/strict'
import test from 'node:test'
import { connectTrayDialog, type TrayPrompt, type TrayRuntime } from './trayDialog'

function fixture() {
  let callback: ((...args: unknown[]) => void) | undefined
  const sent: unknown[][] = []
  const visible: Array<TrayPrompt | null> = []
  const runtime: TrayRuntime = {
    EventsOn: (name, cb) => {
      assert.equal(name, 'lanrag:close:request')
      callback = cb
      return () => { callback = undefined }
    },
    EventsEmit: (...args) => { sent.push(args) },
  }
  const link = connectTrayDialog(runtime, p => visible.push(p))
  return { link, sent, visible, receive: (...args: unknown[]) => callback?.(...args) }
}

test('web users without runtime do not see a tray dialog', () => {
  const link = connectTrayDialog(undefined, () => assert.fail('unexpected UI'))
  link.dispose()
})

test('opening waits for a rendered dialog, one answer per request and explicit opt-in only', () => {
  const { link, sent, visible, receive } = fixture()
  receive('r1', 'choose')
  assert.equal(visible.at(-1)?.kind, 'choose')
  assert.equal(sent.length, 0)
  link.opened('r1')
  link.resolve('background', false)
  link.resolve('exit', true)
  assert.deepEqual(sent, [['lanrag:close:reply', 'r1', 'opened', false], ['lanrag:close:reply', 'r1', 'background', false]])
  assert.equal(visible.at(-1), null)
  receive('r2', 'choose')
  link.resolve('exit', true)
  assert.deepEqual(sent.at(-1), ['lanrag:close:reply', 'r2', 'exit', true])
})

test('a stale close or delayed acknowledgement cannot answer a new prompt', () => {
  const { link, sent, visible, receive } = fixture()
  receive({}, 'quit')
  receive('', 'choose')
  receive('abc', 'made-up')
  assert.equal(visible.length, 0)
  receive('r1', 'choose')
  receive('r2', 'quit')
  receive('r1', 'dismiss')
  link.opened('r1')
  link.resolve('background', true)
  assert.equal(visible.at(-1)?.id, 'r2')
  assert.equal(sent.length, 0)
  link.resolve('cancel', true)
  assert.deepEqual(sent, [['lanrag:close:reply', 'r2', 'cancel', false]])
  receive('r3', 'unavailable')
  link.resolve('exit', true)
  assert.deepEqual(sent.at(-1), ['lanrag:close:reply', 'r3', 'exit', false])
})

test('fallback dismissal and teardown cannot close the app, listeners are removed', () => {
  const { link, sent, visible, receive } = fixture()
  receive('r1', 'choose')
  receive('r1', 'dismiss')
  link.resolve('exit', true)
  assert.equal(sent.length, 0)
  receive('r2', 'choose')
  link.dispose()
  receive('r3', 'choose')
  assert.deepEqual(sent, [['lanrag:close:reply', 'r2', 'cancel', false]])
  assert.equal(visible.at(-1), null)
})

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import ts from 'typescript'
import { computed, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import english from '../../../i18n/locales/en-US'

const component = readFileSync(new URL('./FAQEntryManager.vue', import.meta.url), 'utf8')

const compile = (start: string, end: string) => {
  const first = component.indexOf(start)
  const last = component.indexOf(end, first)
  assert.ok(first >= 0 && last > first, 'FAQ import result logic must be present')
  return ts.transpileModule(component.slice(first, last), {
    compilerOptions: { target: ts.ScriptTarget.ES2022 },
  }).outputText
}

const resultCode = compile('const importResultBadge = ', 'const importProgressTitle = ')
const toastCode = compile('const allEntriesFailed = ', '// 清除筛选条件')

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: { 'en-US': { faqManager: english.faqManager } },
})

type Result = {
  total_entries: number
  success_count: number
  failed_count: number
  partial_failed_count: number
  skipped_count: number
  merged_count: number
  added_count: number
  message: string
}

const setup = (counts: Pick<Result, 'success_count' | 'failed_count' | 'partial_failed_count'>) => {
  const result = {
    total_entries: 50,
    skipped_count: 0,
    merged_count: 0,
    added_count: 0,
    message: '导入完成 / 上传 50 条',
    ...counts,
  }
  const t = i18n.global.t
  const badgeAndSummary = new Function('computed', 'importResult', 't', `
    ${resultCode}
    return [importResultBadge.value.icon, importResultSummary.value]
  `)(computed, ref(result), t) as [string, string]

  const notifications: Array<[string, string]> = []
  const messagePlugin = Object.fromEntries(
    ['error', 'warning', 'success'].map((severity) => [
      severity, (message: string) => notifications.push([severity, message]),
    ]),
  )
  new Function('progressData', 'MessagePlugin', 't', toastCode)(
    { ...result, total: result.total_entries }, messagePlugin, t,
  )
  return { badgeAndSummary, notifications }
}

test('all failed: localizes the result badge and emits an error rather than success', () => {
  assert.deepEqual(setup({ success_count: 0, failed_count: 50, partial_failed_count: 0 }), {
    badgeAndSummary: ['close-circle-filled', 'Import Complete · Total Data 50 · Successful 0 · Failed 50'],
    notifications: [['error', 'Import Complete / Total Data: 50 / Successful: 0 / Failed: 50']],
  })
})

test('partially failed: shows the warning badge and includes the partial count', () => {
  assert.deepEqual(setup({ success_count: 49, failed_count: 0, partial_failed_count: 1 }), {
    badgeAndSummary: ['error-circle-filled', 'Import Complete · Total Data 50 · Successful 49 · Partially Failed 1'],
    notifications: [['warning', 'Import Complete / Total Data: 50 / Successful: 49 / Failed: 0 / Partially Failed: 1']],
  })
})

test('all successful: keeps the success badge and notification', () => {
  assert.deepEqual(setup({ success_count: 50, failed_count: 0, partial_failed_count: 0 }), {
    badgeAndSummary: ['check-circle-filled', 'Import Complete · Total Data 50 · Successful 50'],
    notifications: [['success', 'Import Complete / Total Data: 50 / Successful: 50 / Failed: 0']],
  })
})

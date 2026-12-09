import assert from 'node:assert/strict'
import test from 'node:test'
import { createI18n } from 'vue-i18n'
import enUS from '../../i18n/locales/en-US'
import zhCN from '../../i18n/locales/zh-CN'
import zhTW from '../../i18n/locales/zh-TW'
import jaJP from '../../i18n/locales/ja-JP'
import koKR from '../../i18n/locales/ko-KR'
import ruRU from '../../i18n/locales/ru-RU'
import { navigationKeys, navigationItemLabel } from './zrimoNavigationLabels'

test('the toolbar uses file-specific labels for arrows, single positions and slide spreads', () => {
  const { t } = createI18n({ legacy: false, locale: 'zh', messages: { zh: zhCN } }).global
  for (const [unit, previous, next, position] of [
    ['page', '上一页', '下一页', '第 2 / 3 页'],
    ['sheet', '上一张工作表', '下一张工作表', '第 2 / 3 张工作表'],
    ['slide', '上一张幻灯片', '下一张幻灯片', '第 2 / 3 张幻灯片'],
    ['image', '上一张图片', '下一张图片', '第 2 / 3 张图片'],
  ] as const) {
    const keys = navigationKeys(unit)
    assert.deepEqual([t(keys.previous), t(keys.next), t(keys.position, { page: 2, total: 3 })], [previous, next, position])
  }
  assert.equal(t(navigationKeys('slide').spreadPosition, { start: 1, end: 2, total: 3 }), '第 1–2 / 3 张幻灯片')
  assert.equal(t(navigationKeys('page').spreadPosition, { start: 2, end: 3, total: 5 }), '第 2–3 / 5 页')
  assert.deepEqual(navigationKeys(undefined), navigationKeys('page'))
})

test('thumbnail and search labels keep real sheet names with a numbered sheet fallback', () => {
  const { t } = createI18n({ legacy: false, locale: 'en', messages: { en: enUS } }).global
  assert.equal(navigationItemLabel({ unit: 'sheet', sheetNames: ['Budget'] }, 0, t), 'Budget')
  assert.equal(navigationItemLabel({ unit: 'sheet' }, 1, t), 'Sheet 2')
  assert.equal(navigationItemLabel({ unit: 'slide' }, 1, t), 'Slide 2')
  assert.equal(navigationItemLabel({ unit: 'image' }, 1, t), 'Image 2')
  assert.equal(navigationItemLabel({ unit: 'page' }, 1, t), 'Page 2')
})

test('all six locales provide navigation labels and position placeholders', () => {
  for (const messages of [enUS, zhCN, zhTW, jaJP, koKR, ruRU]) {
    const { te, t } = createI18n({ legacy: false, locale: 'test', fallbackLocale: false, messages: { test: messages } }).global
    for (const unit of ['page', 'sheet', 'slide', 'image'] as const) {
      const { previous, next, position, item, spreadPosition } = navigationKeys(unit)
      for (const key of [previous, next, position, item, spreadPosition]) assert.ok(te(key), key)
      assert.notEqual(t(previous), t(next), unit)
      assert.match(t(position, { page: 2, total: 7 }), /(?=.*2)(?=.*7)/)
      assert.match(t(spreadPosition, { start: 2, end: 4, total: 7 }), /(?=.*2)(?=.*4)(?=.*7)/)
    }
  }
})

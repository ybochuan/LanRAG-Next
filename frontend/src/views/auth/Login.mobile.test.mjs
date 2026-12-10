import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const source = readFileSync(new URL('./Login.vue', import.meta.url), 'utf8')
const tabletStyles = source.slice(
  source.indexOf('@media (max-width: 768px)'),
  source.indexOf('@media (max-width: 480px)'),
)
const phoneStyles = source.slice(source.indexOf('@media (max-width: 480px)'))

test('phone login puts the form before the showcase and reserves room for the header', () => {
  assert.match(tabletStyles, /\.login-layout\s*\{[\s\S]*?flex-direction:\s*column;[\s\S]*?padding-top:\s*64px;/)
  assert.match(tabletStyles, /\.form-section\s*\{[\s\S]*?order:\s*-1;/)
})

test('narrow login headers use icon-only links to avoid overlapping the logo', () => {
  assert.match(phoneStyles, /\.header-links\s*\{[\s\S]*?\.link-text\s*\{\s*display:\s*none;/)
})

test('login shows the same LanRAG wordmark as the sidebar in both themes', () => {
  assert.match(source, /<div class="header-logo">[\s\S]*?lanrag-wordmark-light\.svg" alt="LanRAG"[\s\S]*?lanrag-wordmark-dark\.svg" alt="LanRAG"[\s\S]*?<\/div>/)
  assert.match(source, /\.logo-image--dark\s*\{\s*display:\s*none;/)
  assert.match(source, /html\[theme-mode="dark"\][\s\S]*?\.logo-image--light\s*\{\s*display:\s*none;[\s\S]*?\.logo-image--dark\s*\{\s*display:\s*block;/)
  assert.doesNotMatch(source, /\.header-logo\s+\.logo-image\s*\{\s*filter:/)
  // These are real upstream links, not product-brand labels.
  assert.match(source, /https:\/\/weknora\.weixin\.qq\.com/)
  assert.match(source, /https:\/\/github\.com\/Tencent\/WeKnora/)
})

test('the main and embed browser tabs use LanRAG titles and the new favicon', () => {
  for (const [name, title] of [['index', 'LanRAG'], ['embed', 'LanRAG Embed']]) {
    const html = readFileSync(new URL(`../../../${name}.html`, import.meta.url), 'utf8')
    assert.ok(html.includes(`<title>${title}</title>`))
    assert.match(html, /rel="icon" type="image\/x-icon" href="\/lanrag-favicon\.ico"/)
  }
  const main = readFileSync(new URL('../../../index.html', import.meta.url), 'utf8')
  assert.match(main, /rel="apple-touch-icon" sizes="128x128" href="\/lanrag-touch-icon\.png"/)
  assert.match(main, /name="description" content="LanRAG/)
})

test('login and registration identify the product correctly in every shipped locale', () => {
  for (const lang of ['en-US', 'ja-JP', 'ko-KR', 'ru-RU', 'zh-CN', 'zh-TW']) {
    const locale = readFileSync(new URL(`../../i18n/locales/${lang}.ts`, import.meta.url), 'utf8')
    assert.match(locale, /firstTime:\s*'[^'\r\n]*LanRAG/, lang)
    assert.match(locale, /registerSubtitle:\s*'[^'\r\n]*LanRAG/, lang)
  }
})

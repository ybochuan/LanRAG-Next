import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import test from 'node:test'
import { pathToFileURL } from 'node:url'
import { compile } from '@vue/compiler-dom'
import { parse, compileTemplate } from '@vue/compiler-sfc'

const source = readFileSync(new URL('./menu.vue', import.meta.url), 'utf8')
const { descriptor } = parse(source)
const require = createRequire(import.meta.url)
const chromiumPath = process.env.BROWSERSKILL_TEST_CHROMIUM
const playwrightPath = process.env.BROWSERSKILL_TEST_PLAYWRIGHT

test('the sidebar template compiles', () => {
  const result = compileTemplate({ source: descriptor.template.content, filename: 'menu.vue', id: 'menu' })
  assert.deepEqual(result.errors, [])
})

test('Tab reaches the sidebar toggle, and Enter and Space keep it focused', { skip: !chromiumPath || !playwrightPath }, async t => {
  const header = descriptor.template.ast.children[0].children.find(node =>
    node.props?.some(prop => prop.name === 'class' && prop.value?.content === 'logo_row'))
  assert.ok(header)
  const { code } = compile(header.loc.source, { prefixIdentifiers: true })
  const { chromium } = await import(pathToFileURL(playwrightPath).href)
  const browser = await chromium.launch({ executablePath: chromiumPath })
  t.after(() => browser.close())
  const page = await browser.newPage({ viewport: { width: 390, height: 800 } })
  await page.setContent('<div id="app"></div>')
  await page.addScriptTag({ path: require.resolve('vue/dist/vue.global.prod.js') })
  await page.addScriptTag({ path: require.resolve('tdesign-vue-next/dist/tdesign.min.js') })
  await page.evaluate(renderCode => {
    const { computed, createApp, ref } = window.Vue
    const sidebarCollapsed = ref(true)
    const app = createApp({
      setup: () => ({
        sidebarCollapsed,
        sidebarToggleLabel: computed(() => sidebarCollapsed.value ? 'Expand sidebar' : 'Collapse sidebar'),
        toggleSidebar: () => { sidebarCollapsed.value = !sidebarCollapsed.value },
        assistantStore: { entry: 'off' },
        isLiteEdition: false,
        getImgSrc: () => '',
        t: key => key,
      }),
      render: new Function('Vue', renderCode)(window.Vue),
    })
    app.component('t-button', window.TDesign.Button)
    app.component('t-tooltip', window.TDesign.Tooltip)
    app.mount('#app')
  }, code)

  const toggle = page.locator('button[aria-expanded]')
  await page.keyboard.press('Tab')
  const button = await toggle.elementHandle()
  assert.equal(await button.evaluate(element => document.activeElement === element), true)
  assert.equal(await toggle.getAttribute('aria-label'), 'Expand sidebar')
  assert.equal(await toggle.getAttribute('aria-expanded'), 'false')

  for (const [key, expanded, label] of [['Enter', 'true', 'Collapse sidebar'], ['Space', 'false', 'Expand sidebar']]) {
    await page.keyboard.press(key)
    assert.equal(await toggle.getAttribute('aria-expanded'), expanded)
    assert.equal(await toggle.getAttribute('aria-label'), label)
    assert.equal(await button.evaluate(element => document.activeElement === element), true)
  }
})

test('the expanded brand is a keyboard link to knowledge bases with two matching LanRAG assets', () => {
  const template = descriptor.template.content
  assert.match(template, /<router-link v-if="!sidebarCollapsed" class="logo_box" to="\/platform\/knowledge-bases" aria-label="LanRAG"/)
  for (const theme of ['light', 'dark']) {
    const path = `@/assets/img/lanrag-wordmark-${theme}.svg`
    assert.ok(template.includes(`class="logo logo--${theme}" src="${path}" alt=""`))
  }
  assert.match(template, /<sup v-if="isLiteEdition" class="lite-badge">Lite<\/sup>/)
  assert.doesNotMatch(template, /weknora\.png/)
})

test('the sidebar uses the correct wordmark and never overlaps the controls', { skip: !chromiumPath || !playwrightPath }, async t => {
  const { compileStyleAsync } = await import('@vue/compiler-sfc')
  const header = descriptor.template.ast.children[0].children.find(node =>
    node.props?.some(prop => prop.name === 'class' && prop.value?.content === 'logo_row'))
  assert.ok(header)
  const markup = header.loc.source.replace(/@\/assets\/img\/lanrag-wordmark-(light|dark)\.svg/g, (_, theme) =>
    `data:image/svg+xml;base64,${readFileSync(new URL(`../assets/img/lanrag-wordmark-${theme}.svg`, import.meta.url)).toString('base64')}`)
  const { code } = compile(markup, { prefixIdentifiers: true })
  const styles = await Promise.all(descriptor.styles.map(style => compileStyleAsync({
    source: style.content, preprocessLang: style.lang, filename: 'menu.vue', id: 'menu-fixture',
  })))
  for (const style of styles) assert.deepEqual(style.errors, [])
  const { chromium } = await import(pathToFileURL(playwrightPath).href)
  const browser = await chromium.launch({ executablePath: chromiumPath })
  t.after(() => browser.close())
  const page = await browser.newPage({ viewport: { width: 390, height: 800 } })
  await page.setContent('<div class="aside_box" style="--sidebar-width: 220px"><div id="app"></div></div>')
  for (const style of styles) await page.addStyleTag({ content: style.code })
  await page.addScriptTag({ path: require.resolve('vue/dist/vue.global.prod.js') })
  await page.addScriptTag({ path: require.resolve('vue-router/dist/vue-router.global.js') })
  await page.addScriptTag({ path: require.resolve('tdesign-vue-next/dist/tdesign.min.js') })
  await page.evaluate(async renderCode => {
    const { computed, createApp, ref } = window.Vue
    const { createRouter, createMemoryHistory } = window.VueRouter
    const sidebarCollapsed = ref(false)
    const isLiteEdition = ref(true)
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/', component: {} }, { path: '/platform/knowledge-bases', component: {} },
    ] })
    const app = createApp({
      setup: () => ({
        sidebarCollapsed,
        sidebarToggleLabel: computed(() => sidebarCollapsed.value ? 'Expand sidebar' : 'Collapse sidebar'),
        toggleSidebar: () => { sidebarCollapsed.value = !sidebarCollapsed.value },
        assistantStore: { entry: 'sidebar' }, assistantName: 'Assistant', cmdModKeyLabel: 'Ctrl',
        isLiteEdition, getImgSrc: () => '', t: key => key,
      }),
      render: new Function('Vue', renderCode)(window.Vue),
    })
    app.use(router)
    app.component('assistant-button', { template: '<button style="width: 28px">A</button>' })
    app.component('t-button', window.TDesign.Button)
    app.component('t-tooltip', window.TDesign.Tooltip)
    app.mount('#app')
    await router.isReady()
    window.brandFixture = { isLiteEdition, router }
  }, code)

  const link = page.getByRole('link', { name: 'LanRAG', exact: true })
  const toggle = page.locator('button[aria-expanded]')
  for (const theme of ['light', 'dark', 'light']) {
    await page.evaluate(value => document.documentElement.setAttribute('theme-mode', value), theme)
    const visible = link.locator(`.logo--${theme}`)
    await visible.waitFor()
    const geometry = await visible.evaluate(async image => {
      await image.decode()
      const badge = image.parentElement.querySelector('.lite-badge')
      const actions = image.closest('.logo_row').querySelector('.logo_actions')
      return {
        width: image.getBoundingClientRect().width, height: image.getBoundingClientRect().height,
        imageRight: image.getBoundingClientRect().right, badgeLeft: badge.getBoundingClientRect().left,
        badgeRight: badge.getBoundingClientRect().right, controlsLeft: actions.getBoundingClientRect().left,
        filter: getComputedStyle(image).filter,
      }
    })
    assert.equal(await link.locator('img:visible').count(), 1)
    assert.ok(geometry.width >= 80 && geometry.width <= 108)
    assert.ok(Math.abs(geometry.width / geometry.height - 193 / 58) < 0.05)
    assert.ok(geometry.imageRight <= geometry.badgeLeft && geometry.badgeRight <= geometry.controlsLeft)
    assert.equal(geometry.filter, 'none')
  }
  await link.focus()
  await page.keyboard.press('Enter')
  assert.equal(await page.evaluate(() => window.brandFixture.router.currentRoute.value.path), '/platform/knowledge-bases')
  await page.evaluate(() => { window.brandFixture.isLiteEdition.value = false })
  assert.equal(await link.locator('.lite-badge').count(), 0)
  await toggle.click()
  assert.equal(await link.count(), 0)
  assert.equal(await toggle.getAttribute('aria-expanded'), 'false')
})

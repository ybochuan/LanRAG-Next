import { strict as assert } from 'node:assert'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { parse } from '@vue/compiler-sfc'
import postcss from 'postcss'

const source = readFileSync(new URL('./ModelSupervisorView.vue', import.meta.url), 'utf8')
const { descriptor } = parse(source)
const css = postcss.parse(descriptor.styles[0]!.content)

function declaration(selector: string, property: string) {
  let value: string | undefined
  css.walkRules(rule => {
    if (rule.selectors.includes(selector)) {
      rule.walkDecls(property, entry => { value = entry.value })
    }
  })
  return value
}

test('card and form tracks can shrink below their preferred width', () => {
  assert.match(declaration('.cards', 'grid-template-columns') ?? '', /min\(100%, 320px\)/)
  assert.match(declaration('.form-grid', 'grid-template-columns') ?? '', /min\(100%, 200px\)/)
  assert.match(declaration('.facts', 'grid-template-columns') ?? '', /auto-fit.*min\(100%,/)
  assert.equal(declaration('.field-gpu', 'grid-column'), '1 / -1')
})

test('resource figures and long paths wrap instead of displacing actions', () => {
  for (const selector of ['.heading-actions', '.resource-head', '.endpoint', '.gpu-row']) {
    assert.equal(declaration(selector, 'flex-wrap'), 'wrap', selector)
  }
  for (const selector of ['.gpu-list', '.facts', '.endpoint code', '.model-name']) {
    assert.equal(declaration(selector, 'overflow-wrap'), 'anywhere', selector)
  }
})

test('the start action aligns to the bounded form and the GPU hints stay by their fields', () => {
  assert.equal(declaration('.add-form', 'max-inline-size'), '860px')
  assert.equal(declaration('.form-actions', 'justify-content'), 'flex-end')
  assert.equal(declaration('.field-port :deep(.t-input-number)', 'width'), '100%')
  assert.match(source, /class="gpu-toggle"[^]*?<t-switch[^]*?class="gpu-limit"[^]*?v-model="form.gpu_layers"/)
  assert.match(source, /workbench\.supervisor\.layersHint[^]*?class="form-actions"[^]*?type="submit"/)
})

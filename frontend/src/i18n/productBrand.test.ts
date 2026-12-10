import assert from 'node:assert/strict'
import { test } from 'node:test'
import { getLocaleValueAtPath, LOCALE_BUNDLES } from './localeKeyAudit.ts'

test('product-facing assistant, tour, chat welcome, and activity labels say LanRAG in every locale', () => {
  const productLabels = [
    'assistant.title',
    'assistant.welcomeDesc',
    'assistant.help.title',
    'automation.description',
    'automation.addHint',
    'automation.editor.sections.basic.desc',
    'newUserGuide.steps.assistant.title',
    'newUserGuide.steps.assistant.desc',
    'newUserGuide.steps.welcome.title',
    'newUserGuide.steps.knowledge.desc',
    'createChat.title',
    'knowledgeEditor.activity.viaAssistant',
  ]
  const mismatches: string[] = []
  for (const [name, bundle] of Object.entries(LOCALE_BUNDLES)) {
    for (const key of productLabels) {
      const message = getLocaleValueAtPath(bundle, key)
      if (typeof message !== 'string' || !message.includes('LanRAG') || message.includes('WeKnora')) {
        mismatches.push(`${name}: ${key}`)
      }
    }
  }
  assert.deepEqual(mismatches, [], 'all product labels use the LanRAG display name')
})

test('upstream integration names and the JWT audience keep their original identities', () => {
  for (const [name, bundle] of Object.entries(LOCALE_BUNDLES)) {
    assert.equal(getLocaleValueAtPath(bundle, 'settings.weknoraCloud.title'), 'WeKnora Cloud', name)
    assert.equal(getLocaleValueAtPath(bundle, 'integrations.cli.title'), 'WeKnora CLI', name)
    assert.equal(getLocaleValueAtPath(bundle, 'integrations.claw.title'), 'WeKnora Skill', name)
    assert.match(String(getLocaleValueAtPath(bundle, 'integrations.api.signedRequestStep0')), /aud=weknora\b/, name)
  }
})

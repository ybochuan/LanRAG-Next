import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const component = readFileSync(new URL('./botmsg.vue', import.meta.url), 'utf8');
const locales = ['en-US', 'ja-JP', 'ko-KR', 'ru-RU', 'zh-CN', 'zh-TW'];

test('a partial result explains that only confirmed material was used', () => {
    assert.match(component, /session\.correction_check === 'partial_sources'[\s\S]*?chat\.correctionCheckPartialSources/);
    for (const locale of locales) {
        const dictionary = readFileSync(new URL(`../../../i18n/locales/${locale}.ts`, import.meta.url), 'utf8');
        assert.match(dictionary, /correctionCheckPartialSources:\s*['"].+['"]/, locale);
    }
    const zh = readFileSync(new URL('../../../i18n/locales/zh-CN.ts', import.meta.url), 'utf8');
    assert.ok(zh.includes('有些资料暂时无法确认版本或勘误，本次仅依据已确认的资料回答。'));
});

test('legacy multi-library notice describes the product limitation plainly', () => {
    const zh = readFileSync(new URL('../../../i18n/locales/zh-CN.ts', import.meta.url), 'utf8');
    assert.ok(zh.includes('这次选了多个知识库，当前版本还不能一起核对这些资料。'));
});

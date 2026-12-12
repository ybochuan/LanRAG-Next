import {test} from 'node:test'
import {strict as a} from 'node:assert'
import {readFileSync} from 'node:fs'
const from=(f)=>readFileSync(new URL(f,import.meta.url),'utf8')
const ui=from('./RagPipelineProgress.vue')
const page=from('../index.vue')
test('the first-frame spinner has an honest readable status and remains one accessible region',()=>{
 a.match(page,/chat-global-wait__spinner" aria-hidden="true"[\s\S]{0,180}chat-global-wait__label[\s\S]{0,150}preparingAnswer/)
})
test('the completed process keeps a distinct expand label when showing sources',()=>{
 a.match(ui,/class="tree-root-status"[\s\S]{0,100}collapsedStatusText/)
 a.match(ui,/class="tree-root-reference"[\s\S]{0,100}referenceSummaryText/)
 a.doesNotMatch(ui,/referenceSummaryText \|\| collapsedStatusText/)
})
test('live timeline only shows actual active steps; expanded history retains events and durations',()=>{
 a.match(ui,/v-for="\(step, index\) in liveSteps"/)
 a.match(ui,/v-for="\(step, index\) in steps"/)
 a.match(ui,/durationText/)
 a.match(ui,/getRagPipelinePhase/)
})

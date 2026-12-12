<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { connectTrayMenu } from '@/utils/trayMenu'
import { CloseIcon, DesktopIcon, PoweroffIcon } from 'tdesign-icons-vue-next'
import { connectTrayDialog, type TrayPrompt, type TrayRuntime } from '@/utils/trayDialog'

const { t, locale } = useI18n()
let menu: ReturnType<typeof connectTrayMenu> | undefined
watch(locale, () => menu?.refresh(), { flush: 'post' })
const runtime = (window as Window & { runtime?: TrayRuntime }).runtime
const supported = typeof runtime?.EventsOn === 'function' && typeof runtime.EventsEmit === 'function'
const prompt = shallowRef<TrayPrompt | null>(null)
// Leave the same text on screen until the exit transition has finished.
const kind = ref<TrayPrompt['kind']>('choose')
const choose = computed(() => kind.value === 'choose')
const remember = ref(false)
const controls = ref<HTMLElement>()
let previous: HTMLElement | null = null
let link: ReturnType<typeof connectTrayDialog> | undefined

function present(value: TrayPrompt | null) {
  if (value && !prompt.value) {
    previous = document.activeElement instanceof HTMLElement ? document.activeElement : null
    remember.value = false
  }
  const alreadyOpen = !!prompt.value && !!value
  if (value) kind.value = value.kind
  prompt.value = value
  if (!value) return
  void nextTick(() => {
    controls.value?.querySelector('button')?.focus({ preventScroll: true })
    // Repeated Alt+F4 does not replay the enter transition.
    if (alreadyOpen) acknowledge()
  })
}

function acknowledge() {
  if (prompt.value && controls.value?.getClientRects().length && !document.hidden) {
    link?.opened(prompt.value.id)
  }
}

function restoreFocus() {
  if (prompt.value) return
  if (previous?.isConnected) previous.focus({ preventScroll: true })
  previous = null
}

// Keep Tab navigation inside this modal, not the page or a form beneath it.
function onTab(event: KeyboardEvent) {
  const modal = controls.value?.closest('[role="dialog"]')
  if (!modal) return
  const buttons = [...modal.querySelectorAll<HTMLElement>('button:enabled, input:enabled')]
  const index = buttons.indexOf(document.activeElement as HTMLElement)
  if (index === -1 || index === (event.shiftKey ? 0 : buttons.length - 1)) {
    event.preventDefault()
    buttons[event.shiftKey ? buttons.length - 1 : 0]?.focus()
  }
}

const cancel = () => link?.resolve('cancel')
onMounted(() => {
  if (!supported || !runtime) return
  link = connectTrayDialog(runtime, present)
  menu = connectTrayMenu(runtime, key => t(key))
  window.addEventListener('pagehide', cancel)
})
onBeforeUnmount(() => {
  window.removeEventListener('pagehide', cancel)
  menu?.dispose()
  link?.dispose()
})
</script>

<template>
  <t-dialog
    v-if="supported" :visible="!!prompt" class="tray-close" role="dialog" aria-modal="true"
    aria-labelledby="tray-close-title" aria-describedby="tray-close-description"
    placement="center" width="min(456px, calc(100vw - 32px))" :z-index="5000"
    :close-btn="false" :close-on-overlay-click="false" :confirm-on-enter="false"
    :close-on-esc-keydown="true" @keydown.tab="onTab" @keydown.esc.stop.prevent="cancel"
    @close="cancel" @opened="acknowledge" @closed="restoreFocus"
  >
    <template #header>
      <div class="tray-close__title">
        <DesktopIcon v-if="choose" size="20px" aria-hidden="true" />
        <PoweroffIcon v-else size="20px" aria-hidden="true" />
        <span id="tray-close-title">{{ choose ? $t('trayClose.title') : $t('trayClose.quitTitle') }}</span>
        <t-button theme="default" variant="text" shape="square" size="small" :aria-label="$t('common.cancel')" @click="cancel">
          <CloseIcon size="18px" />
        </t-button>
      </div>
    </template>
    <div id="tray-close-description" class="tray-close__description">
      <p v-if="choose">{{ $t('trayClose.backgroundNote') }}</p>
      <p v-else-if="kind === 'unavailable'">{{ $t('trayClose.unavailable') }}</p>
      <p>{{ $t('trayClose.exitNote') }}</p>
    </div>
    <t-checkbox v-if="choose" v-model="remember" class="tray-close__remember">{{ $t('trayClose.remember') }}</t-checkbox>
    <template #footer>
      <div ref="controls" class="tray-close__actions">
        <t-button theme="default" variant="text" @click="cancel">{{ $t('common.cancel') }}</t-button>
        <t-button :theme="choose ? 'default' : 'danger'" :variant="choose ? 'outline' : 'base'"
          @click="link?.resolve('exit', remember)">{{ $t('trayClose.exit') }}</t-button>
        <t-button v-if="choose" theme="primary" @click="link?.resolve('background', remember)">
          {{ $t('trayClose.background') }}
        </t-button>
      </div>
    </template>
  </t-dialog>
</template>

<style lang="less">
.tray-close {
  .t-dialog__header-content { flex: 1; min-width: 0; }
  .tray-close__title {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 8px;
    > .t-icon { flex: none; color: var(--td-brand-color); }
    .t-button { margin-inline-start: auto; color: var(--td-text-color-secondary); }
  }
  .tray-close__description {
    color: var(--td-text-color-secondary);
    font-size: var(--app-text-md);
    line-height: 1.6;
    p { margin: 0; }
    p + p { margin-top: 6px; }
  }
  .tray-close__remember { margin-top: 16px; }
  .tray-close__actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
    .t-button + .t-button { margin-inline-start: 0; }
  }
  @media (prefers-reduced-motion: reduce) {
    &, .t-dialog, .t-dialog__mask, .t-button, .t-checkbox__input {
      transition: none;
      animation: none;
    }
  }
}
</style>

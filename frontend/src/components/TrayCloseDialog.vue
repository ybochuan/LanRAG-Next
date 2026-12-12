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
const layer = ref<HTMLDialogElement>()
const controls = ref<HTMLElement>()
let previous: HTMLElement | null = null
let link: ReturnType<typeof connectTrayDialog> | undefined

function focusCancel() {
  controls.value?.querySelector('button')?.focus({ preventScroll: true })
}

function present(value: TrayPrompt | null) {
  if (value && !prompt.value) {
    // Keep the TDesign card above body teleports, even while another popup is open.
    // If the WebView cannot enter the top layer, leave the native fallback armed.
    if (!layer.value?.showModal) return
    if (!layer.value.open) {
      previous = document.activeElement instanceof HTMLElement ? document.activeElement : null
      layer.value.showModal()
    }
    remember.value = false
  }
  const alreadyOpen = !!prompt.value && !!value
  if (value) kind.value = value.kind
  prompt.value = value
  if (!value) return
  void nextTick(() => {
    focusCancel()
    // Repeated Alt+F4 does not replay the enter transition.
    if (alreadyOpen) acknowledge()
  })
}

function acknowledge() {
  const modal = layer.value
  if (!prompt.value || !modal?.open || document.hidden || !modal.contains(document.activeElement)) return
  const actions = controls.value?.querySelectorAll('button:enabled')
  if (!actions?.length || !Array.from(actions).every(button => {
    const box = button.getBoundingClientRect()
    return button.contains(document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2))
  })) return
  link?.opened(prompt.value.id)
}

function requestExit() {
  if (!choose.value) {
    link?.resolve('exit', remember.value)
    return
  }
  // Do not persist the checkbox or answer the original ticket until confirmed.
  kind.value = 'quit'
  void nextTick(focusCancel)
}

function restoreFocus() {
  if (prompt.value) return
  layer.value?.close()
  if (previous?.isConnected) previous.focus({ preventScroll: true })
  previous = null
}

// Keep Tab navigation inside this modal, not the page or a form beneath it.
function onTab(event: KeyboardEvent) {
  const modal = controls.value?.closest('[role="dialog"]')
  if (!modal) return
  // TDesign tabs to its label; the checkbox's inner input has tabindex=-1.
  const buttons = [...modal.querySelectorAll<HTMLElement>('button:enabled, [tabindex="0"]')]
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
  <dialog
    v-if="supported" ref="layer" class="tray-close" role="dialog" aria-modal="true"
    aria-labelledby="tray-close-title" aria-describedby="tray-close-description"
    @cancel.prevent="cancel" @keydown.tab="onTab" @keydown.esc.stop.prevent="cancel"
  >
    <t-dialog
      attach="" :visible="!!prompt"
      placement="center" width="min(456px, calc(100vw - 32px))"
      :close-btn="false" :close-on-overlay-click="false" :confirm-on-enter="false"
      :close-on-esc-keydown="false"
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
            @click="requestExit">{{ choose ? $t('trayClose.exit') + '…' : $t('trayClose.exit') }}</t-button>
          <t-button v-if="choose" theme="primary" @click="link?.resolve('background', remember)">
            {{ $t('trayClose.background') }}
          </t-button>
        </div>
      </template>
    </t-dialog>
  </dialog>
</template>

<style lang="less">
dialog.tray-close {
  margin: 0;
  border: 0;
  padding: 0;
  width: 100%;
  height: 100%;
  max-width: none;
  max-height: none;
  background: transparent;
  &::backdrop { background: transparent; }
  .t-button:focus-visible, .t-checkbox:focus-within {
    outline: 2px solid var(--td-brand-color-7);
    outline-offset: 2px;
  }
  .t-button--theme-primary { color: var(--td-gray-color-14); }
  .t-button--theme-danger {
    --td-error-color: var(--td-error-color-7);
    --td-error-color-hover: var(--td-error-color-8);
  }
  :root[theme-mode="dark"] & .t-button--theme-danger {
    --td-error-color: var(--td-error-color-6);
    --td-error-color-hover: var(--td-error-color-5);
    --td-error-color-active: var(--td-error-color-4);
  }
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
    &, .t-dialog__ctx .t-dialog, .t-dialog__ctx .t-dialog__mask, .t-button, .t-checkbox__input {
      transition: none;
      animation: none;
    }
  }
}
</style>

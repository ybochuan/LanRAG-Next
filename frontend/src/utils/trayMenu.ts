import type { TrayRuntime } from './trayDialog'

export function menuMetric(value: string, fallback: number) {
  const match = /^([\d.]+)(ms|s|px)$/.exec(value.trim())
  return match ? Math.round(Number(match[1]) * (match[2] === 's' ? 1000 : 1)) : fallback
}

export function colorRef(rgb: ArrayLike<number>) {
  return rgb[0] | (rgb[1] << 8) | (rgb[2] << 16)
}

type Translate = (key: string) => string
export function menuLabels(t: Translate) {
  return [t('trayClose.open'), t('trayClose.ask'), t('trayClose.background'), t('trayClose.confirm'), t('trayClose.exit') + '…']
}

// The popup can run while the WebView is hidden. Send a small, immutable
// presentation snapshot, never HTML, routes, profile data or commands.
export function connectTrayMenu(runtime: TrayRuntime, t: Translate) {
  const root = document.documentElement
  const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 1
  const ctx = canvas.getContext('2d', { willReadFrequently: true })
  let previous = ''
  const send = (snapshot: string) => {
    if (previous === snapshot) return
    previous = snapshot
    runtime.EventsEmit('lanrag:tray:theme', snapshot)
  }

  function refresh() {
    if (!ctx) return
    const css = getComputedStyle(root)
    const token = (key: string) => css.getPropertyValue(key).trim()
    const surface = token('--td-bg-color-container')
    if (!surface || !CSS.supports('color', surface)) return send('')
    // Composite even translucent text/divider tokens over the actual surface.
    const color = (key: string) => {
      ctx.fillStyle = surface
      ctx.fillRect(0, 0, 1, 1)
      ctx.fillStyle = token(key)
      ctx.fillRect(0, 0, 1, 1)
      return colorRef(ctx.getImageData(0, 0, 1, 1).data)
    }
    send(JSON.stringify({
      surface: color('--td-bg-color-container'), hover: color('--td-bg-color-container-hover'),
      divider: color('--td-component-stroke'), text: color('--td-text-color-primary'),
      muted: color('--td-text-color-secondary'), brand: color('--td-brand-color-7'),
      danger: color('--td-error-color-8'), font: menuMetric(token('--td-font-size-body-small'), 12),
      radius: menuMetric(token('--app-radius-md'), 8),
      motion: motion.matches ? 0 : menuMetric(token('--app-motion-fast'), 150),
      heading: t('trayClose.onClose'), labels: menuLabels(t),
    }))
  }
  const observer = new MutationObserver(refresh)
  observer.observe(root, { attributes: true, attributeFilter: ['theme-mode', 'style', 'lang'] })
  motion.addEventListener('change', refresh)
  refresh()
  return {
    refresh,
    dispose() {
      observer.disconnect()
      motion.removeEventListener('change', refresh)
      send('')
    },
  }
}

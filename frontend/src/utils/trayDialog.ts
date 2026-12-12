export type TrayPrompt = { id: string; kind: 'choose' | 'quit' | 'unavailable' }
type Answer = 'background' | 'exit' | 'cancel'

export interface TrayRuntime {
  EventsOn: (name: string, cb: (...args: unknown[]) => void) => () => void
  EventsEmit: (name: string, ...data: unknown[]) => void
}

// One host at App level: changing routes or opening another tab must not leave
// additional listeners. The shell, not the browser, owns all preferences.
export function connectTrayDialog(runtime: TrayRuntime | undefined, show: (prompt: TrayPrompt | null) => void) {
  let active: TrayPrompt | null = null
  const off = runtime?.EventsOn('lanrag:close:request', (id, kind) => {
    if (typeof id !== 'string' || !id) return
    if (kind === 'dismiss') {
      if (id === active?.id) show(active = null)
    } else if (kind === 'choose' || kind === 'quit' || kind === 'unavailable') {
      show(active = { id, kind })
    }
  })

  function resolve(answer: Answer, remember = false) {
    if (!active || (answer === 'background' && active.kind !== 'choose')) return
    const { id, kind } = active
    active = null
    show(null)
    runtime?.EventsEmit('lanrag:close:reply', id, answer, kind === 'choose' && answer !== 'cancel' && remember)
  }

  return {
    resolve,
    opened(id: string) {
      if (active?.id === id) runtime?.EventsEmit('lanrag:close:reply', id, 'opened', false)
    },
    dispose() {
      off?.()
      resolve('cancel')
    },
  }
}

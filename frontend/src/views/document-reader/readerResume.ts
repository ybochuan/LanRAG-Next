import { readerKey, type ReaderDocument } from './model'

interface Position {
  unit: string
  index: number
  count: number
}

export interface ReaderPositionSession {
  /** Indexed positions are zero-based, including sheets and image frames. */
  restore(position: Position): number | undefined
  remember(position: Position): void
}

function usable({ unit, index, count }: Position) {
  return ['page', 'sheet', 'slide', 'image'].includes(unit) &&
    Number.isSafeInteger(count) && Number.isSafeInteger(index) && index >= 0 && index < count
}

/** Private to one live reader store; never sync these positions to storage. */
export function createReaderResume(canRead = () => true) {
  const saved = new Map<string, { fingerprint: string; position: Position }>()
  let scopeEpoch = 0

  function clear() {
    scopeEpoch++
    saved.clear()
  }

  function open(doc: ReaderDocument, fingerprint: string | undefined, signal: AbortSignal, explicitLocation = false): ReaderPositionSession | undefined {
    if (!fingerprint?.trim() || explicitLocation || signal.aborted || !canRead()) return
    const key = readerKey(doc)
    const epoch = scopeEpoch
    let bootstrap: number | undefined
    const current = () => !signal.aborted && epoch === scopeEpoch && canRead()

    return {
      restore(initial) {
        if (!current() || !usable(initial)) return
        const entry = saved.get(key)
        if (entry?.fingerprint !== fingerprint || entry.position.unit !== initial.unit || entry.position.index >= initial.count) return
        if (entry.position.index !== initial.index) bootstrap = initial.index
        return entry.position.index
      },
      remember(position) {
        if (!current() || !usable(position) || position.index === bootstrap) return
        bootstrap = undefined
        const prior = saved.get(key)
        if (prior?.fingerprint === fingerprint && prior.position.index === position.index &&
          prior.position.unit === position.unit && prior.position.count === position.count) return
        saved.delete(key)
        saved.set(key, { fingerprint, position: { ...position } })
        if (saved.size > 32) saved.delete(saved.keys().next().value!)
      },
    }
  }

  return { open, clear }
}

import { shallowReactive } from 'vue'
import type { Instance, Probe } from '../../api/modelSupervisor'

type Entry = {
  identity: string
  running: boolean
  phase: 'untested' | 'probing' | 'stale' | 'checked'
  result?: Probe
  request?: symbol
}
type Request = { id: string; token: symbol }

/** Measurements belong to a process, not to a reusable instance name. */
export function useProbeState() {
  const state = shallowReactive(new Map<string, Entry>())
  let latest = 0
  const issue = () => ++latest
  const isLatest = (ticket: number) => ticket === latest
  function accept(ticket: number, instances: Instance[]) {
    if (!isLatest(ticket)) return false
    const seen = new Set<string>()
    for (const i of instances) {
      seen.add(i.id)
      const identity = JSON.stringify([i.status, i.pid, i.started_at, i.port, i.model, i.model_path, i.endpoint.url])
      const old = state.get(i.id)
      if (old?.identity !== identity) {
        state.set(i.id, { identity, running: i.status === 'running',
          phase: old && old.phase !== 'untested' ? 'stale' : 'untested' })
      }
    }
    for (const id of state.keys()) if (!seen.has(id)) state.delete(id)
    return true
  }
  function begin(id: string): Request | undefined {
    const old = state.get(id)
    if (!old?.running || old.request) return
    const token = Symbol()
    state.set(id, { ...old, phase: 'probing', request: token, result: undefined })
    return { id, token }
  }
  function finish({ id, token }: Request, result?: Probe) {
    const old = state.get(id)
    if (old?.request !== token) return false
    state.set(id, { ...old, phase: result ? 'checked' : 'untested', result, request: undefined })
    return true
  }
  return { state, issue, isLatest, accept, begin, finish }
}

export interface RelatedAttachment {
  knowledge_id: string
  knowledge_base_id: string
  parent_document_id: string
  file_name: string
  download_url: string
  /** Deterministic semantic fields are optional; native download fields stay required. */
  display_name?: string
  original_filename?: string
  attachment_sequence?: number
  reference_title?: string
  reference_location?: string
  reference_excerpt?: string
  mapping_status?: 'confirmed' | 'candidate' | 'unmatched' | string
  mapping_confidence?: number
  parent_title?: string
  /** Pinned by the parent reference, never inferred from the filename. */
  sourceVersion?: string
  kind?: 'supplement'
  index_policy?: string
}

export const attachmentKey = (item: RelatedAttachment) => JSON.stringify([parentKey(item), item.knowledge_id])
const parentKey = (item: RelatedAttachment) => JSON.stringify([item.knowledge_base_id, item.parent_document_id, item.sourceVersion])

function validItem(item: any): item is RelatedAttachment {
  return !!item && ['knowledge_id', 'knowledge_base_id', 'parent_document_id', 'file_name', 'download_url']
    .every(key => typeof item[key] === 'string' && item[key].trim()) &&
    /^[a-zA-Z0-9_-]+$/.test(item.knowledge_id) && item.download_url === '/api/v1/knowledge/' + item.knowledge_id + '/download'
}

/** Only the server's structured related_attachments can create a card. */
function collect(session: any) {
  const rows = Array.isArray(session?.knowledge_references) ? [...session.knowledge_references] : []
  const referenceCount = rows.length
  const requested = new Set<string>()
  const typed = new Set<any>()
  for (const event of session?.agentEventStream || []) {
    if (Array.isArray(event?.tool_data?.results)) rows.push(...event.tool_data.results)
    if (event?.tool_data?.structured_content) {
      rows.push(event.tool_data.structured_content)
      typed.add(event.tool_data.structured_content)
    }
  }
  const files = new Map<string, RelatedAttachment>()
  const parents = new Set<string>()
  const hitIDs = new Set<string>()
  const parentHits = new Set<string>()
  let incomplete = false
  for (const [index, row] of rows.entries()) {
    const hit = row?.knowledge_id || (typed.has(row) ? row?.document_id : '')
    if (hit) hitIDs.add(hit)
    let entries = row?.related_attachments ?? row?.metadata?.related_attachments
    if (typeof entries === 'string') { try { entries = JSON.parse(entries) } catch { incomplete = true; continue } }
    if (!Array.isArray(entries)) continue
    // AttachmentLinks caps each hit at 32. Child-only hits do not attest to sibling uniqueness.
    if (entries.length >= 32) incomplete = true
    const notices = new Set<string>((typed.has(row) && Array.isArray(row.supplements) ? row.supplements : [])
      .filter(validItem).map((item: RelatedAttachment) => JSON.stringify([item.knowledge_base_id, item.parent_document_id, item.knowledge_id])))
    for (const raw of entries) {
      if (!validItem(raw)) { incomplete = true; continue }
      const item: RelatedAttachment = { ...raw }
      delete item.kind
      delete item.sourceVersion
      const pin = row?.metadata?.source_version_id
      if (hit === item.parent_document_id && row.knowledge_base_id === item.knowledge_base_id &&
          typeof pin === 'string' && pin.trim()) item.sourceVersion = pin.trim()
      parents.add(parentKey(item))
      if (hit === raw.parent_document_id) parentHits.add(parentKey(item))
      const key = attachmentKey(item)
      const previous = files.get(key)
      // Only an original, pinned parent reference can request browse-only cards.
      // A tool payload or a duplicate row cannot opt a file into this path.
      if (previous) requested.delete(key)
      else if (index < referenceCount && item.sourceVersion &&
          row.metadata.selected_attachment_download === item.sourceVersion) requested.add(key)
      if (notices.has(JSON.stringify([item.knowledge_base_id, item.parent_document_id, item.knowledge_id]))) {
        files.set(key, { ...(previous || item), kind: 'supplement' })
      } else if (!previous) files.set(key, item)
      if (previous && (previous.mapping_status !== item.mapping_status || previous.attachment_sequence !== item.attachment_sequence ||
        previous.reference_excerpt !== item.reference_excerpt || previous.reference_title !== item.reference_title)) incomplete = true
    }
  }
  const result = [...files.values()]
  const parentOrder = new Map<string, number>()
  for (const item of result) {
    if (!parentOrder.has(item.parent_document_id)) parentOrder.set(item.parent_document_id, parentOrder.size)
  }
  result.sort((left, right) => {
    const leftParent = parentOrder.get(left.parent_document_id) ?? 0
    const rightParent = parentOrder.get(right.parent_document_id) ?? 0
    if (leftParent !== rightParent) return leftParent - rightParent
    const leftSequence = Number(left.attachment_sequence) > 0 ? Number(left.attachment_sequence) : Number.MAX_SAFE_INTEGER
    const rightSequence = Number(right.attachment_sequence) > 0 ? Number(right.attachment_sequence) : Number.MAX_SAFE_INTEGER
    if (leftSequence !== rightSequence) return leftSequence - rightSequence
    return (left.original_filename || left.file_name).localeCompare(right.original_filename || right.file_name)
  })

  const parent = result[0]?.parent_document_id
  const scopeCertain = !incomplete && parents.size === 1 && parentHits.size === 1 &&
    [...hitIDs].every(id => id === parent || result.some(item => item.knowledge_id === id))
  return { result, scopeCertain, requested }
}

export function relatedAttachments(session: any): RelatedAttachment[] {
  return collect(session).result
}

// Ordinals are short decimal identifiers. Do not guess compound numbers, filenames or alphanumeric suffixes.
const numbers = (text: string) => [...text.normalize('NFKC').matchAll(/附件\s*([1-9]\d{0,3})(?![\dA-Za-z_]|[.-][\da-z])/gi)].map(m => Number(m[1]))
const numericAlias = (value: string) => /^附件\s*\d+$/u.test(value.normalize('NFKC'))

function verifiedOrdinal(item: RelatedAttachment): number | undefined {
  if (item.kind === 'supplement') return
  if (item.mapping_status === 'manual') return Number.isSafeInteger(item.attachment_sequence) && item.attachment_sequence! > 0 ? item.attachment_sequence : undefined
  if (item.mapping_status !== 'confirmed' || typeof item.reference_title !== 'string' || !item.reference_title.trim() ||
      typeof item.reference_excerpt !== 'string') return
  // Auto-extracted sequence may be import order. Tie the label directly to its saved reference title.
  const excerpt = item.reference_excerpt.normalize('NFKC').trim()
  const match = /^附件\s*([1-9]\d{0,3})\s*[:、.]?\s*(?:《([^》]+)》|([^，。；;]+))(?:[，。；;]|$)/.exec(excerpt)
  if (!match) return
  const labels = numbers(excerpt)
  if (labels.length === 1 && labels[0] === Number(match[1]) && (match[2] || match[3]).trim() === item.reference_title.normalize('NFKC').trim()) return labels[0]
}

export function answerAttachmentCards(session: any, answer: string, includeBound = false): { direct: RelatedAttachment[]; related: RelatedAttachment[] } {
  const text = typeof answer === 'string' ? answer.trim() : ''
  if (!text) return { direct: [], related: [] }
  const { result, scopeCertain, requested } = collect(session)
  // A foreign URL containing a native path, filename or label is not an answer mention.
  const links = new Set<string>()
  const prose = text.replace(/(?:[a-z][a-z\d+.-]*:\/\/|\/)[^\s)>\]，。；、）】》]+/giu, token => { links.add(token); return ' ' })
  const direct = new Set<RelatedAttachment>()
  let ambiguous = false
  for (const url of links) {
    const matches = result.filter(item => item.download_url === url)
    if (matches.length === 1) direct.add(matches[0])
    else if (matches.length > 1) ambiguous = true
  }
  const names = new Map<string, RelatedAttachment[]>()
  for (const item of result) {
    for (const name of mentionedNames(item, prose)) {
      const list = names.get(name)
      if (list) list.push(item)
      else names.set(name, [item])
    }
  }
  for (const matches of names.values()) {
    if (matches.length === 1) direct.add(matches[0])
    else ambiguous = true
  }
  const candidates = result.filter(item => item.kind !== 'supplement')
  const ordinals = candidates.map(verifiedOrdinal)
  for (const n of new Set(numbers(prose))) {
    const index = ordinals.indexOf(n)
    if (scopeCertain && !ordinals.includes(undefined) && index >= 0 && ordinals.lastIndexOf(n) === index) direct.add(candidates[index])
    else ambiguous = true
  }
  const related = result.filter(item => !direct.has(item) && (ambiguous ||
    (includeBound && (direct.size > 0 || (scopeCertain && item.kind !== 'supplement' && requested.has(attachmentKey(item)))) &&
      (item.mapping_status === 'confirmed' || item.mapping_status === 'manual'))))
  return { direct: result.filter(item => direct.has(item)), related }
}

export function answerAttachments(session: any, answer: string): RelatedAttachment[] {
  return answerAttachmentCards(session, answer).direct
}

function mentionedNames(item: RelatedAttachment, text: string): Set<string> {
  const result = new Set<string>()
  for (const raw of [item.display_name, item.original_filename, item.file_name]) {
    const name = typeof raw === 'string' ? raw.trim() : ''
    if (!name) continue
    if (!numericAlias(name) && containsToken(text, name)) result.add(name.toLowerCase())
    const stem = name.replace(/\.[^.]+$/, '')
    if (stem && stem !== name && stem.length >= 3 && !numericAlias(stem) && containsToken(text, stem)) result.add(stem.toLowerCase())
  }
  return result
}

function containsToken(text: string, token: string): boolean {
  const escaped = token.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return new RegExp(`(^|[^A-Za-z0-9])${escaped}($|[^A-Za-z0-9])`, 'i').test(text)
}

/** Recognize native download anchors backed by this answer's metadata. */
export function attachmentAtTarget(target: any, session: any): RelatedAttachment | undefined {
  const href = target?.closest?.('a[href]')?.getAttribute('href')
  return relatedAttachments(session).find(item => item.download_url === href)
}

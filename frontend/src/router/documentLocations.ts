import type { LocationQuery } from 'vue-router'

export function nativeKnowledgeLocation(kb: string, document?: string) {
  return { name: 'knowledgeBaseDetail', params: { kbId: kb }, query: document ? { knowledge_id: document } : {} } as const
}

export async function resolveLiteLineageLink(query: Partial<LocationQuery>, readDocument: (encodedID: string) => Promise<unknown>, currentKB = '') {
  // A bookmark without a library stays in the library the workbench already shows.
  const kb = typeof query.kb === 'string' ? query.kb : currentKB
  const fallback = { name: 'documents', query: { kb }, replace: true }
  // Old graph routes use node or id for the root, which may be a version node.
  const document = query.node ?? query.id
  if (!kb || typeof document !== 'string' || !document.trim()) return fallback
  try {
    const result = await readDocument(encodeURIComponent(document)) as {
      success?: boolean
      data?: { id?: string; knowledge_base_id?: string }
    }
    if (result?.success === true && result.data?.id === document && result.data.knowledge_base_id === kb) {
      return { ...fallback, query: { kb, view: 'associations', relationEndpoint: document, relationDocument: document } }
    }
  } catch {
    // Missing and forbidden roots share a fallback so the link reveals no document information.
  }
  return fallback
}

export function nativeKnowledgeLocation(kb: string, document?: string) {
  return { name: 'knowledgeBaseDetail', params: { kbId: kb }, query: document ? { knowledge_id: document } : {} } as const
}

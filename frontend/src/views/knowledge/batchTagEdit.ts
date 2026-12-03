import { isGovernanceTag } from '../../utils/tagDisplay';

type NativeTag = { id: string; name: string; knowledge_base_id: string; tenant_id: number };
type TagRead = { success?: boolean; data?: {
  knowledge_id: string;
  knowledge_base_id: string;
  tenant_id: number;
  tags_verified: boolean;
  tags: NativeTag[];
} };
type BatchWrite = { kb_id: string; batch_edit_version: 1; updates: Record<string, string[]> };

// Apply the dialog delta to each document's verified set. A missing or older
// read endpoint cannot be treated as an empty set before a replacement write.
export async function saveBatchTagEdit(
  kbId: string, docIds: string[], initial: string[], selected: string[],
  read: (id: string) => Promise<TagRead>, write: (update: BatchWrite) => Promise<unknown>,
) {
  const removed = new Set(initial.filter(id => !selected.includes(id)));
  const added = selected.filter(id => !initial.includes(id));
  if (removed.size === 0 && added.length === 0) return;

  const updates: [string, string[]][] = [];
  for (let offset = 0; offset < docIds.length; offset += 8) {
    const group = docIds.slice(offset, offset + 8);
    const changes = await Promise.all(group.map(async id => {
      const response = await read(id);
      const doc = response?.data;
      if (!response?.success || doc?.tags_verified !== true || doc.knowledge_id !== id ||
          doc.knowledge_base_id !== kbId || !Array.isArray(doc.tags) ||
          doc.tags.some(tag => !tag?.id || !tag.name || tag.knowledge_base_id !== kbId || tag.tenant_id !== doc.tenant_id)) {
        throw new Error('document_tags_unverified');
      }
      const kept = doc.tags.filter(tag => !removed.has(tag.id) || isGovernanceTag(tag.name)).map(tag => tag.id);
      const next = [...new Set([...kept, ...added])];
      if (next.length === doc.tags.length && doc.tags.every(tag => next.includes(tag.id))) return;
      return [id, next] as [string, string[]];
    }));
    for (const change of changes) {
      if (change) updates.push(change);
    }
  }
  if (updates.length > 0) await write({ kb_id: kbId, batch_edit_version: 1, updates: Object.fromEntries(updates) });
}

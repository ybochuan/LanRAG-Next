import { downKnowledgeDetails } from '@/api/knowledge-base'
import type { RelatedAttachment } from '@/utils/relatedAttachments'
import { downloadResponseName } from '@/utils/request'
import { saveBusinessDownload, type SaveBusinessDownloadResult } from '@/utils/desktopDownload'

type AttachmentDownloadErrorKey = 'chat.attachmentUnavailable' | 'chat.attachmentFetchFailed' | 'chat.attachmentSaveFailed'

class AttachmentDownloadError extends Error {
  constructor(readonly key: AttachmentDownloadErrorKey) {
    super(key)
  }
}

export function attachmentDownloadErrorKey(error: unknown): AttachmentDownloadErrorKey {
  return error instanceof AttachmentDownloadError ? error.key : 'chat.attachmentFetchFailed'
}

/** Use native authenticated downloads; credentials never enter an href. */
export async function downloadRelatedAttachment(item: RelatedAttachment): Promise<SaveBusinessDownloadResult> {
  let blob: Blob
  try {
    blob = await downKnowledgeDetails(item.knowledge_id)
  } catch (error) {
    const status = (error as { $httpStatus?: number } | null)?.$httpStatus
    throw new AttachmentDownloadError([401, 403, 404, 410].includes(status ?? 0)
      ? 'chat.attachmentUnavailable' : 'chat.attachmentFetchFailed')
  }
  if (!(blob instanceof Blob) || blob.type.includes('application/json')) throw new AttachmentDownloadError('chat.attachmentFetchFailed')
  const fileName = downloadResponseName(blob, item.file_name)
  try {
    return await saveBusinessDownload(blob, {
      fileName,
      sourceType: 'attachment',
      sourceId: item.knowledge_id,
      sourceTitle: item.display_name || item.original_filename || item.file_name,
      link: `/platform/knowledge-bases/${encodeURIComponent(item.knowledge_base_id)}?knowledge_id=${encodeURIComponent(item.knowledge_id)}`,
    })
  } catch {
    throw new AttachmentDownloadError('chat.attachmentSaveFailed')
  }
}

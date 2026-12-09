import type { DocumentInfo } from '@zrimo/viewer'

const page = { previous: 'previous', next: 'next', position: 'page', item: 'navigationPage' }
const units = {
  page,
  sheet: { previous: 'previousSheet', next: 'nextSheet', position: 'sheetPosition', item: 'navigationSheet' },
  slide: { previous: 'previousSlide', next: 'nextSlide', position: 'slidePosition', item: 'navigationSlide' },
  image: { previous: 'previousImage', next: 'nextImage', position: 'imagePosition', item: 'navigationImage' },
}

export function navigationKeys(unit: DocumentInfo['unit'] | undefined) {
  const labels = units[unit ?? 'page'] ?? page
  return {
    previous: `reader.docx.${labels.previous}`,
    next: `reader.docx.${labels.next}`,
    position: `reader.docx.${labels.position}`,
    item: `reader.docx.${labels.item}`,
    spreadPosition: unit === 'slide' ? 'reader.docx.spreadSlide' : 'reader.docx.spreadPage',
  }
}

export function navigationItemLabel(
  info: Pick<DocumentInfo, 'unit' | 'sheetNames' | 'sheets'>,
  index: number,
  t: (key: string, values: { page: number }) => string,
) {
  if (info.unit === 'sheet') {
    const name = info.sheetNames?.[index] || info.sheets?.[index]?.name
    if (name) return name
  }
  return t(navigationKeys(info.unit).item, { page: index + 1 })
}

const SIDEBAR_SPAN = 24 * 16 + 12
const TWO_COLUMN_MIN = 940
const TWO_COLUMN_RESTORE = 980

/**
 * Decide whether the reader must fall back to one pane at a time.
 *
 * `width` is the reader page's content width (padding excluded). When the
 * side panel is open it occupies a 24rem column plus the 12px gap, so the
 * two panes only get `width - SIDEBAR_SPAN`. The restore threshold is higher
 * than the fallback threshold so a window parked on the boundary cannot
 * flip the layout back and forth.
 */
export function readerNarrow(width: number, panel: boolean, wasNarrow: boolean): boolean {
  const available = width - (panel ? SIDEBAR_SPAN : 0)
  return wasNarrow ? available < TWO_COLUMN_RESTORE : available < TWO_COLUMN_MIN
}

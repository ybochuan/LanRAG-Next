export type TagTranslate = (key: string, params?: Record<string, unknown>) => string;

export type GovernanceTagKind = 'lifecycle' | 'family' | 'relation' | 'domain' | 'parse' | 'unknown';

export interface TagDisplay {
  /** Text shown in the UI. User tags keep their stored name; governance tags get a localized label. */
  label: string;
  /** The stored tag name, suitable for tooltips and edit forms. */
  raw: string;
  governance: boolean;
  /** False when a governance namespace or value has no configured display mapping. */
  mapped: boolean;
  kind?: GovernanceTagKind;
}

const GOVERNANCE_PREFIX = 'gov:';

/** True when the stored tag name belongs to the governance namespace. */
export function isGovernanceTag(name: string | null | undefined): boolean {
  return String(name ?? '').trim().toLowerCase().startsWith(GOVERNANCE_PREFIX);
}

/** Shorten a long identifier (family id, relation type) for display. */
export function shortTagValue(value: string): string {
  const text = String(value ?? '').trim();
  return text.length > 12 ? text.slice(0, 8) + '…' : text;
}

/**
 * Resolve a stored tag name for display without changing the database value.
 * - User/business tags keep their original name.
 * - `gov:state:*` reuses the lifecycle state labels.
 * - `gov:family:*`, `gov:relation:*`, `gov:domain:*` and `gov:parse:*`
 *   use the dedicated display dictionary.
 * - Unmapped governance values keep the raw name and are marked as unmapped.
 */
export function describeTag(name: string | null | undefined, t: TagTranslate): TagDisplay {
  const raw = String(name ?? '').trim();
  if (!raw) return { label: '', raw: '', governance: false, mapped: true };
  if (!isGovernanceTag(raw)) {
    return { label: raw, raw, governance: false, mapped: true };
  }

  // A reserved spelling can also be a legacy collision. Only canonical spellings get a display mapping.
  if (!raw.startsWith(GOVERNANCE_PREFIX)) return { label: raw, raw, governance: true, mapped: false, kind: 'unknown' };
  const rest = raw.slice(GOVERNANCE_PREFIX.length);
  const separator = rest.indexOf(':');
  const namespace = separator >= 0 ? rest.slice(0, separator) : rest;
  const value = separator >= 0 ? rest.slice(separator + 1) : '';

  if (namespace === 'state' && value) {
    const key = 'workbench.states.' + value;
    const label = t(key);
    if (label !== key) return { label, raw, governance: true, mapped: true, kind: 'lifecycle' };
    return { label: raw, raw, governance: true, mapped: false, kind: 'lifecycle' };
  }

  if (namespace === 'family' && value) {
    const key = 'knowledgeBase.tagDisplay.familyValue.' + value;
    const label = t(key);
    if (label !== key) {
      return { label, raw, governance: true, mapped: true, kind: 'family' };
    }
    return {
      label: t('knowledgeBase.tagDisplay.family') + ' · ' + shortTagValue(value),
      raw,
      governance: true,
      mapped: true,
      kind: 'family',
    };
  }

  if (namespace === 'relation' && value) {
    const key = 'knowledgeBase.tagDisplay.relation.' + value;
    const label = t(key);
    if (label !== key) return { label: t('knowledgeBase.tagDisplay.relationPrefix') + ' · ' + label, raw, governance: true, mapped: true, kind: 'relation' };
    return { label: raw, raw, governance: true, mapped: false, kind: 'relation' };
  }

  if (namespace === 'domain' && value) {
    return {
      label: t('knowledgeBase.tagDisplay.domain') + ' · ' + shortTagValue(value),
      raw,
      governance: true,
      mapped: true,
      kind: 'domain',
    };
  }

  if (namespace === 'parse' && value) {
    return {
      label: t('knowledgeBase.tagDisplay.parse') + ' · ' + shortTagValue(value),
      raw,
      governance: true,
      mapped: true,
      kind: 'parse',
    };
  }

  return { label: raw, raw, governance: true, mapped: false, kind: 'unknown' };
}

/** Label for chips, checkboxes and selects. */
export function tagDisplayName(name: string | null | undefined, t: TagTranslate): string {
  return describeTag(name, t).label;
}

/** Tooltip text: always keeps the stored value; appends an unmapped hint for unknown governance tags. */
export function tagDisplayTitle(name: string | null | undefined, t: TagTranslate): string {
  const display = describeTag(name, t);
  if (!display.governance || display.mapped) return display.raw;
  return display.raw + ' · ' + t('knowledgeBase.tagDisplay.unmapped');
}

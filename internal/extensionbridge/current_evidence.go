package extensionbridge

// validSliceCoverage treats a current result as a per-document partition, never as
// evidence for an omitted or unavailable row. Legacy responses retain strict coverage.
func (r EvidenceSliceResult) validSliceCoverage(docs map[string]bool, chunks, revisions map[[2]string]bool, allowOmitted, requested bool) bool {
	if !r.CurrentEvidence {
		return len(r.CurrentDocumentIDs) == 0 && len(r.UnavailableDocumentIDs) == 0 && r.validCoverage(docs, allowOmitted)
	}
	if !requested || len(r.Versions)+len(r.CurrentDocumentIDs) == 0 || !allowOmitted && len(r.OmittedAncillaryDocumentIDs) != 0 {
		return false
	}
	seen := map[string]bool{}
	claim := func(id string) bool {
		if !docs[id] || seen[id] {
			return false
		}
		seen[id] = true
		return true
	}
	for id, version := range r.Versions {
		if !sourceID(version) || !claim(id) {
			return false
		}
	}
	current := map[string]bool{}
	for _, id := range r.CurrentDocumentIDs {
		if !claim(id) {
			return false
		}
		current[id] = true
	}
	currentHasContent := map[string]bool{}
	for chunk := range chunks {
		if current[chunk[0]] {
			if !revisions[chunk] {
				return false
			}
			currentHasContent[chunk[0]] = true
		}
	}
	if len(currentHasContent) != len(current) {
		return false
	}
	for _, ids := range [][]string{r.OmittedAncillaryDocumentIDs, r.UnavailableDocumentIDs} {
		for _, id := range ids {
			if !claim(id) {
				return false
			}
		}
	}
	return len(seen) == len(docs)
}

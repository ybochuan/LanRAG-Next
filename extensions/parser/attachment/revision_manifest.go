package attachment

import "context"

// RevisionManifest extracts only names and digests from a checked native file.
// An unsupported file, skipped member or ambiguous duplicate is not proof of absence.
func (i *Importer) RevisionManifest(ctx context.Context, tenant uint64, kb, document, hash string) ([]PreviewFile, bool) {
	name, _, data, err := i.Source(ctx, tenant, kb, document, hash)
	if err != nil || !i.registry.Supports(name, data) {
		return nil, false
	}
	manifest, err := i.registry.extract(name, data)
	if err != nil || ctx.Err() != nil {
		return nil, false
	}
	files := make([]PreviewFile, 0, len(manifest.files))
	for _, f := range manifest.files {
		files = append(files, PreviewFile{FileName: f.Name, Fingerprint: sha256Hex(f.Data)})
	}
	return files, len(manifest.issues) == 0
}

package management

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/ybochuan/LanRAG-Next/extensions/taggov"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

const workbenchTagFilterVersion = 2

var errWorkbenchTagFilter = errors.New("invalid workbench tag filter")

type rawTagFilter []byte

// UnmarshalJSON retains presence, including null, and rejects a repeated field.
func (f *rawTagFilter) UnmarshalJSON(raw []byte) error {
	if len(*f) != 0 || len(raw) > 8<<10 {
		return errWorkbenchTagFilter
	}
	*f = append(*f, raw...)
	return nil
}

func tagFilterObject(raw []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	token, err := dec.Token()
	if err != nil || token != json.Delim('{') {
		return nil, errWorkbenchTagFilter
	}
	values := map[string]json.RawMessage{}
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		if err != nil || !ok || values[key] != nil {
			return nil, errWorkbenchTagFilter
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, errWorkbenchTagFilter
		}
		values[key] = value
	}
	return values, nil // The enclosing JSON decoder checks balanced delimiters.
}

func parseWorkbenchTagFilter(raw rawTagFilter) (taggov.WorkbenchTagGroups, error) {
	var groups taggov.WorkbenchTagGroups
	root, err := tagFilterObject(raw)
	var version int
	if err != nil || len(root) != 2 || json.Unmarshal(root["version"], &version) != nil || version != workbenchTagFilterVersion {
		return groups, errWorkbenchTagFilter
	}
	values, err := tagFilterObject(root["groups"])
	if err != nil || len(values) == 0 {
		return groups, errWorkbenchTagFilter
	}
	seen := map[string]bool{}
	for key, raw := range values {
		var ids []string
		if json.Unmarshal(raw, &ids) != nil || len(ids) == 0 || len(ids)+len(seen) > 50 {
			return groups, errWorkbenchTagFilter
		}
		for _, id := range ids {
			if !weknora.ValidID(id) || seen[id] {
				return groups, errWorkbenchTagFilter
			}
			seen[id] = true
		}
		switch key {
		case "ordinary":
			groups.Ordinary = ids
		case "state":
			groups.State = ids
		default:
			return groups, errWorkbenchTagFilter
		}
	}
	return groups, nil
}

func tagValues(ids []string) string {
	data, _ := json.Marshal(ids)
	return string(data)
}

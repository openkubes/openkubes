// Package strictyaml decodes YAML under the ok-jcs-v1 input rules (spec/engine.md
// §2): exactly one document, no duplicate keys, no anchors, aliases, merge keys or
// explicit tags, and string mapping keys only. The result is JSON-compatible.
package strictyaml

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

// ToJSON decodes one strict YAML document and returns its JSON encoding.
func ToJSON(data []byte) ([]byte, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("yaml: %w", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("yaml: exactly one document is allowed")
	}
	if err := check(&doc, "$"); err != nil {
		return nil, err
	}
	var value any
	if err := doc.Decode(&value); err != nil {
		return nil, fmt.Errorf("yaml: %w", err)
	}
	return json.Marshal(value)
}

func check(n *yaml.Node, path string) error {
	if n.Anchor != "" {
		return fmt.Errorf("yaml: anchor at %s (line %d) is not allowed", path, n.Line)
	}
	if n.Style&yaml.TaggedStyle != 0 {
		return fmt.Errorf("yaml: explicit tag %s at %s (line %d) is not allowed", n.Tag, path, n.Line)
	}
	switch n.Kind {
	case yaml.AliasNode:
		return fmt.Errorf("yaml: alias at %s (line %d) is not allowed", path, n.Line)
	case yaml.MappingNode:
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Tag == "!!merge" {
				return fmt.Errorf("yaml: merge key at %s (line %d) is not allowed", path, key.Line)
			}
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
				return fmt.Errorf("yaml: non-string key at %s (line %d)", path, key.Line)
			}
			if seen[key.Value] {
				return fmt.Errorf("yaml: duplicate key %q at %s (line %d)", key.Value, path, key.Line)
			}
			seen[key.Value] = true
			if err := check(key, path); err != nil {
				return err
			}
			if err := check(n.Content[i+1], path+"."+key.Value); err != nil {
				return err
			}
		}
	default:
		for i, child := range n.Content {
			if err := check(child, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

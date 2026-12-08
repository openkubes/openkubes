package main

import (
	"encoding/json"
	"slices"
	"testing"

	"openkubes.org/research/ok236/executor/modeleval"
)

func TestEvaluationSchemasMatchActualExecutors(t *testing.T) {
	for name, pair := range map[string][2][]any{
		"HITL":   {flatToolDefinitions(), modeleval.HITLDefinitions()},
		"repair": {repairTools(), modeleval.RepairDefinitions()},
	} {
		// The benchmark retains its original tool descriptions and demo inputs.
		// Compare names and argument shapes, and require every historical enum
		// value to remain accepted by the live tool.
		var schemas [2][]map[string]any
		for i, definitions := range pair {
			raw, err := json.Marshal(definitions)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &schemas[i]); err != nil {
				t.Fatal(err)
			}
		}
		if len(schemas[0]) != len(schemas[1]) {
			t.Fatalf("%s tool count changed", name)
		}
		for i, live := range schemas[0] {
			historical := schemas[1][i]
			delete(live, "description")
			delete(historical, "description")
			liveArgs := live["inputSchema"].(map[string]any)["properties"].(map[string]any)
			oldArgs := historical["inputSchema"].(map[string]any)["properties"].(map[string]any)
			for key, field := range oldArgs {
				oldField := field.(map[string]any)
				newField, ok := liveArgs[key].(map[string]any)
				if !ok {
					t.Fatalf("%s lost argument %s", name, key)
				}
				delete(oldField, "description")
				delete(newField, "description")
				if oldValues, ok := oldField["enum"].([]any); ok {
					newValues, ok := newField["enum"].([]any)
					if !ok && key == "value" && newField["type"] == "string" {
						newValues = oldValues
						ok = true
					}
					if !ok {
						t.Fatalf("%s lost enum %s", name, key)
					}
					for _, val := range oldValues {
						if !slices.Contains(newValues, val) {
							t.Fatalf("%s lost %s=%s", name, key, val)
						}
					}
					newField["enum"] = oldValues
				}
			}
		}
		a, _ := json.Marshal(schemas[0])
		b, _ := json.Marshal(schemas[1])
		if string(a) != string(b) {
			t.Fatalf("%s evaluation schema differs from actual executor", name)
		}
	}
}

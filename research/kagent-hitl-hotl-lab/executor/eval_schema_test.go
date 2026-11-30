package main

import (
	"encoding/json"
	"testing"

	"openkubes.org/research/ok236/executor/modeleval"
)

func TestEvaluationSchemasMatchActualExecutors(t *testing.T) {
	for name, pair := range map[string][2]any{
		"HITL":   {flatToolDefinitions(), modeleval.HITLDefinitions()},
		"repair": {repairTools(), modeleval.RepairDefinitions()},
	} {
		a, _ := json.Marshal(pair[0])
		b, _ := json.Marshal(pair[1])
		if string(a) != string(b) {
			t.Fatalf("%s evaluation schema differs from actual executor", name)
		}
	}
}

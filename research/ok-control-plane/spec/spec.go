// Package spec embeds the v1alpha1 contract artifacts so tests and, later, the
// policy loader use exactly the reviewed files.
package spec

import "embed"

// Files holds the policy schema and examples.
//
//go:embed policy.schema.json examples/*.yaml
var Files embed.FS

// PolicySchemaID is the $id of policy.schema.json.
const PolicySchemaID = "https://openkubes.org/schemas/controlplane/v1alpha1/capability-policy.json"

package engine

// Reconciliation suggestions (spec/reconciliation.md, "Compare"). A plugin's
// Suggest compares a witnessed observation with the plan: the pinned
// before-state, the intended post-state, and what is actually there. The result
// is a suggestion for a human; the human's classification is what counts.

// Classifications of an UNKNOWN or UNVERIFIED operation.
const (
	MatchesIntended = "MATCHES_INTENDED"
	MatchesBefore   = "MATCHES_BEFORE"
	Diverged        = "DIVERGED"
	TargetGone      = "TARGET_GONE"
)

// Row is one compared field.
type Row struct {
	Field    string `json:"field"`
	Before   any    `json:"before"`
	Intended any    `json:"intended"`
	Actual   any    `json:"actual"`
}

// Comparison is a plugin's suggestion with the fields it compared.
type Comparison struct {
	Suggested string `json:"suggested"`
	Rows      []Row  `json:"rows"`
}

// classify applies the evidence rules to a target that carries the transition
// annotation. The annotation alone is not enough for MATCHES_INTENDED: if the
// intended value is no longer there, someone changed the target afterwards.
func classify(target Object, uid, tx string, intended, before bool) string {
	switch {
	case target == nil || str(target, "metadata", "uid") != uid:
		return TargetGone
	case annotated(target, tx) && intended:
		return MatchesIntended
	case annotated(target, tx):
		return Diverged
	case before && !intended:
		return MatchesBefore
	}
	return Diverged
}

// at returns the value at path, or nil when the object is missing.
func at(o Object, path ...string) any {
	if o == nil {
		return nil
	}
	return get(o, path...)
}

func identityRows(o Object, uid, tx string) []Row {
	return []Row{
		{Field: "metadata.uid", Before: uid, Intended: uid, Actual: at(o, "metadata", "uid")},
		{Field: "metadata.annotations[" + TransitionAnnotation + "]", Before: nil, Intended: tx,
			Actual: at(o, "metadata", "annotations", TransitionAnnotation)},
	}
}

// undecidable is the suggestion when the stored plan cannot be read back.
var undecidable = Comparison{Suggested: Diverged, Rows: []Row{}}

func (Scale) Suggest(p Plan, tx string, observed [][]Object) Comparison {
	var before struct{ Replicas, Generation int }
	var want struct{ Replicas int }
	if !decodeInto(p.Before, &before) || !decodeInto(p.Expected, &want) {
		return undecidable
	}
	d := single(observed)
	n, ok := integer(d, "spec", "replicas")
	gen, _ := integer(d, "metadata", "generation")
	return Comparison{
		Suggested: classify(d, p.Target.UID, tx, ok && n == want.Replicas, ok && n == before.Replicas && gen == before.Generation),
		Rows: append(identityRows(d, p.Target.UID, tx),
			Row{Field: "spec.replicas", Before: before.Replicas, Intended: want.Replicas, Actual: at(d, "spec", "replicas")},
			Row{Field: "metadata.generation", Before: before.Generation, Intended: nil, Actual: at(d, "metadata", "generation")}),
	}
}

// containerImage returns the image of the named container, or nil.
func containerImage(d Object, name string) any {
	for _, item := range list(d, "spec", "template", "spec", "containers") {
		if c, _ := item.(map[string]any); c["name"] == name {
			return c["image"]
		}
	}
	return nil
}

func (Image) Suggest(p Plan, tx string, observed [][]Object) Comparison {
	var before struct {
		Container, Image string
		Generation       int
	}
	var want imageParams
	if !decodeInto(p.Before, &before) || !decodeInto(p.Expected, &want) {
		return undecidable
	}
	d := single(observed)
	image := containerImage(d, want.Container)
	gen, _ := integer(d, "metadata", "generation")
	return Comparison{
		Suggested: classify(d, p.Target.UID, tx, image == want.Image, image == before.Image && gen == before.Generation),
		Rows: append(identityRows(d, p.Target.UID, tx),
			Row{Field: "spec.template.spec.containers[" + want.Container + "].image", Before: before.Image, Intended: want.Image, Actual: image},
			Row{Field: "metadata.generation", Before: before.Generation, Intended: nil, Actual: at(d, "metadata", "generation")}),
	}
}

// ingressBackend returns the service of the Ingress's only path, or nil.
func ingressBackend(o Object) any {
	rules := list(o, "spec", "rules")
	if len(rules) != 1 {
		return nil
	}
	r, _ := rules[0].(map[string]any)
	paths := list(r, "http", "paths")
	if len(paths) != 1 {
		return nil
	}
	path, _ := paths[0].(map[string]any)
	return get(path, "backend", "service", "name")
}

func (Ingress) Suggest(p Plan, tx string, observed [][]Object) Comparison {
	var before struct{ Backend string }
	var want ingressParams
	if !decodeInto(p.Before, &before) || !decodeInto(p.Expected, &want) {
		return undecidable
	}
	o := single(observed)
	backend := ingressBackend(o)
	return Comparison{
		Suggested: classify(o, p.Target.UID, tx, backend == want.Backend, backend == before.Backend),
		Rows: append(identityRows(o, p.Target.UID, tx),
			Row{Field: "spec.rules[0].http.paths[0].backend.service.name", Before: before.Backend, Intended: want.Backend, Actual: backend}),
	}
}

func (Restore) Suggest(p Plan, tx string, observed [][]Object) Comparison {
	var before struct {
		TemplateDigest string `json:"template_digest"`
		Generation     int    `json:"generation"`
	}
	var want struct {
		TemplateDigest string `json:"template_digest"`
	}
	if !decodeInto(p.Before, &before) || !decodeInto(p.Expected, &want) {
		return undecidable
	}
	d := single(observed)
	var template any
	if d != nil {
		template = digest(normalizedTemplate(obj(d, "spec", "template")))
	}
	gen, _ := integer(d, "metadata", "generation")
	return Comparison{
		Suggested: classify(d, p.Target.UID, tx, template == want.TemplateDigest, template == before.TemplateDigest && gen == before.Generation),
		Rows: append(identityRows(d, p.Target.UID, tx),
			Row{Field: "spec.template (normalized digest)", Before: before.TemplateDigest, Intended: want.TemplateDigest, Actual: template},
			Row{Field: "metadata.generation", Before: before.Generation, Intended: nil, Actual: at(d, "metadata", "generation")}),
	}
}

// Suggest for an eviction: there is no annotation on a deleted Pod, so the
// post-state decides: the evicted Pod is gone (intended) or still there
// (before), and only while the Deployment's spec is the pinned one.
func (Evict) Suggest(p Plan, tx string, observed [][]Object) Comparison {
	var want struct {
		Pins    evictPins `json:"pins"`
		Evicted string    `json:"evicted_uid"`
	}
	if !decodeInto(p.Expected, &want) || len(observed) != 2 {
		return undecidable
	}
	var d Object
	if len(observed[0]) == 1 {
		d = observed[0][0]
	}
	var spec any
	if d != nil {
		spec = digest(obj(d, "spec"))
	}
	present := false
	for _, pod := range observed[1] {
		present = present || str(pod, "metadata", "uid") == want.Evicted
	}
	suggested := Diverged
	switch {
	case d == nil || str(d, "metadata", "uid") != want.Pins.DeploymentUID:
		suggested = TargetGone
	case spec != want.Pins.SpecDigest:
	case present:
		suggested = MatchesBefore
	default:
		suggested = MatchesIntended
	}
	return Comparison{Suggested: suggested, Rows: []Row{
		{Field: "deployment metadata.uid", Before: want.Pins.DeploymentUID, Intended: want.Pins.DeploymentUID, Actual: at(d, "metadata", "uid")},
		{Field: "deployment spec (digest)", Before: want.Pins.SpecDigest, Intended: want.Pins.SpecDigest, Actual: spec},
		{Field: "pod " + want.Evicted + " present", Before: true, Intended: false, Actual: present},
		{Field: "pods", Before: nil, Intended: nil, Actual: len(observed[1])},
	}}
}

package engine

import (
	"testing"

	"openkubes.org/research/ok-control-plane/internal/policy"
	"openkubes.org/research/ok-control-plane/internal/store"
)

func annotate(o Object, tx string) Object {
	o = clone(o)
	meta := obj(o, "metadata")
	if meta["annotations"] == nil {
		meta["annotations"] = map[string]any{}
	}
	obj(o, "metadata", "annotations")[TransitionAnnotation] = tx
	return o
}

func with(o Object, f func(Object)) Object {
	o = clone(o)
	f(o)
	return o
}

func setImage(image string) func(Object) {
	return func(o Object) {
		list(o, "spec", "template", "spec", "containers")[0].(map[string]any)["image"] = image
	}
}

func setUID(o Object) { obj(o, "metadata")["uid"] = "uid-someone-else" }

func setGeneration(o Object) { obj(o, "metadata")["generation"] = float64(42) }

func planFor(t *testing.T, p store.Proposal) Plan {
	t.Helper()
	plan, err := planOf(p)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func checkSuggestions(t *testing.T, pl Plugin, plan Plan, tx string, cases map[string]struct {
	observed [][]Object
	want     string
}) {
	t.Helper()
	for name, c := range cases {
		got := pl.Suggest(plan, tx, c.observed)
		if got.Suggested != c.want {
			t.Errorf("%s: %s, want %s (%+v)", name, got.Suggested, c.want, got.Rows)
		}
		if got.Rows == nil {
			t.Errorf("%s: no comparison rows", name)
		}
	}
}

type suggestion = struct {
	observed [][]Object
	want     string
}

func one(o Object) [][]Object {
	if o == nil {
		return [][]Object{{}}
	}
	return [][]Object{{o}}
}

func TestSuggestImage(t *testing.T) {
	f := newFx(t)
	f.scaleable("api", 2)
	p := f.propose(policy.SetDeploymentImage, "api", `{"container":"app","image":"docker.io/library/nginx:1.28"}`)
	tx := TransitionID(p.ID)
	live, err := f.c.Get(ctx, "Deployment", ns, "api")
	f.must(err)
	checkSuggestions(t, Image{}, planFor(t, p), tx, map[string]suggestion{
		"unchanged":                 {one(live), MatchesBefore},
		"applied":                   {one(annotate(with(live, setImage("docker.io/library/nginx:1.28")), tx)), MatchesIntended},
		"applied, overridden":       {one(annotate(with(live, setImage("docker.io/library/nginx:9")), tx)), Diverged},
		"same change, other writer": {one(with(live, setImage("docker.io/library/nginx:1.28"))), Diverged},
		"other annotation":          {one(annotate(with(live, setImage("docker.io/library/nginx:1.28")), "ok-tx-other")), Diverged},
		"other spec change":         {one(with(live, setGeneration)), Diverged},
		"recreated":                 {one(with(live, setUID)), TargetGone},
		"gone":                      {one(nil), TargetGone},
	})
}

func TestSuggestIngress(t *testing.T) {
	f := newFx(t)
	f.c.put(ingress("healthy"))
	f.c.put(service("healthy", map[string]any{"app": "healthy"}))
	f.c.put(service("healthy-alt", map[string]any{"app": "healthy"}))
	p := f.propose(policy.SetIngressBackend, "lab-ingress", `{"backend":"healthy-alt"}`)
	tx := TransitionID(p.ID)
	live, err := f.c.Get(ctx, "Ingress", ns, "lab-ingress")
	f.must(err)
	backend := func(name string) func(Object) {
		return func(o Object) {
			r := list(o, "spec", "rules")[0].(map[string]any)
			path := list(r, "http", "paths")[0].(map[string]any)
			obj(path, "backend", "service")["name"] = name
		}
	}
	checkSuggestions(t, Ingress{}, planFor(t, p), tx, map[string]suggestion{
		"unchanged":           {one(live), MatchesBefore},
		"applied":             {one(annotate(with(live, backend("healthy-alt")), tx)), MatchesIntended},
		"applied, overridden": {one(annotate(with(live, backend("healthy")), tx)), Diverged},
		"other writer":        {one(with(live, backend("healthy-alt"))), Diverged},
		"third backend":       {one(with(live, backend("admin"))), Diverged},
		"recreated":           {one(with(live, setUID)), TargetGone},
		"gone":                {one(nil), TargetGone},
	})
}

func TestSuggestRestore(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3)
	f.brokenRollout("web")
	p := f.propose(policy.RestoreRollout, "web", `{"revision":"1"}`)
	tx := TransitionID(p.ID)
	live, err := f.c.Get(ctx, "Deployment", ns, "web")
	f.must(err)
	restored := func(image string) func(Object) {
		return func(o Object) {
			obj(o, "spec")["template"] = template("web", image)
			obj(o, "metadata")["generation"] = float64(3)
		}
	}
	checkSuggestions(t, Restore{}, planFor(t, p), tx, map[string]suggestion{
		"unchanged":           {one(live), MatchesBefore},
		"applied":             {one(annotate(with(live, restored("docker.io/library/nginx:1.27")), tx)), MatchesIntended},
		"applied, overridden": {one(annotate(with(live, restored("docker.io/library/nginx:9")), tx)), Diverged},
		"other writer":        {one(with(live, restored("docker.io/library/nginx:1.27"))), Diverged},
		"generation moved":    {one(with(live, setGeneration)), Diverged},
		"recreated":           {one(with(live, setUID)), TargetGone},
		"gone":                {one(nil), TargetGone},
	})
}

func TestSuggestEvict(t *testing.T) {
	f := newFx(t)
	f.repairable("web", 3, "p1")
	evicted, err := f.c.Get(ctx, "Pod", ns, "web-h1-p1")
	f.must(err)
	f.mandate(policy.EvictUnhealthyPod, "web", 3, 60)
	f.c.lost = errLost
	o := f.detectOne(f.hotl)
	f.c.lost = nil
	if o.Operation == nil || o.Operation.Status != store.StatusUnknown {
		t.Fatalf("outcome %+v", o)
	}
	p, err := f.st.Proposal(ctx, o.Operation.ProposalID)
	f.must(err)
	d, err := f.c.Get(ctx, "Deployment", ns, "web")
	f.must(err)
	pods, err := f.c.List(ctx, "Pod", ns, map[string]string{"app": "web"})
	f.must(err)
	checkSuggestions(t, Evict{}, planFor(t, p), o.Operation.TransitionID, map[string]suggestion{
		"evicted":          {[][]Object{{d}, pods}, MatchesIntended},
		"still there":      {[][]Object{{d}, append(append([]Object{}, pods...), evicted)}, MatchesBefore},
		"spec changed":     {[][]Object{{with(d, func(o Object) { obj(o, "spec")["replicas"] = float64(4) })}, pods}, Diverged},
		"recreated":        {[][]Object{{with(d, setUID)}, pods}, TargetGone},
		"gone":             {[][]Object{{}, pods}, TargetGone},
		"malformed answer": {[][]Object{{d}}, Diverged},
	})
}

func TestSuggestUndecidablePlan(t *testing.T) {
	broken := Plan{Before: "not an object", Expected: []any{}}
	for _, pl := range Plugins() {
		if pl.Action() == policy.ProposeGitPR {
			continue
		}
		if got := pl.Suggest(broken, "ok-tx-1", [][]Object{{}}); got.Suggested != Diverged {
			t.Errorf("%s: %s for an unreadable plan", pl.Action(), got.Suggested)
		}
	}
}

package labconsole

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"

	"openkubes.org/research/ok-control-plane/internal/engine"
	"openkubes.org/research/ok-control-plane/internal/labcompat"
	"openkubes.org/research/ok-control-plane/internal/policy"
)

const replicaCapLabel = "openkubes.io/replica-cap-remediation"
const kyvernoPolicyResource = "namespacedvalidatingpolicies"
const kyvernoPolicyVersion = "policies.kyverno.io/v1"

var kyvernoRefusal = regexp.MustCompile(`(?s)^Kubernetes API status (?:400|403): admission webhook "nvpol\.validate\.kyverno\.svc-[a-z0-9.-]+" denied the request: Policy ([a-z0-9.-]+) failed: (.+)$`)
var replicaCapExpression = regexp.MustCompile(`^object\.spec\.replicas <= ([1-9][0-9]?)$`)

type replicaCapPolicy struct {
	metav1.TypeMeta
	metav1.ObjectMeta `json:"metadata"`
	Spec              struct {
		ValidationActions []string `json:"validationActions"`
		MatchConstraints  struct {
			Rules []map[string][]string `json:"resourceRules"`
		} `json:"matchConstraints"`
		MatchConditions []struct {
			Expression string `json:"expression"`
		} `json:"matchConditions"`
		Validations []struct {
			Expression        string `json:"expression"`
			Message           string `json:"message"`
			MessageExpression string `json:"messageExpression"`
		} `json:"validations"`
	} `json:"spec"`
}

func (b *Backend) kyvernoCommand(ctx context.Context, view *hitlView, ledger labcompat.Ledger) string {
	p := view.Proposal
	if p == nil || view.Decision != "approve" || p.Status != "REFUSED" || p.Cluster != b.cluster.uid ||
		p.Change.Action != scale || p.Change.Namespace != labNamespace || p.Change.Replicas == nil ||
		*p.Change.Replicas < 1 || *p.Change.Replicas > 10 || p.Before.UID == "" ||
		len(validation.IsDNS1123Subdomain(p.Change.Name)) != 0 {
		return ""
	}
	refusal := kyvernoRefusal.FindStringSubmatch(p.Reason)
	if refusal == nil || len(validation.IsDNS1123Subdomain(refusal[1])) != 0 {
		return ""
	}
	approved := false
	for _, g := range ledger.Grants {
		if g != nil && g.Proposal == p.ID && g.Digest == p.Digest && g.Mode == "one-time" && g.Consumed {
			approved = true
			break
		}
	}
	if !approved {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	raw, err := b.cluster.host.CoreV1().RESTClient().Get().
		AbsPath("/apis", kyvernoPolicyVersion, "namespaces", labNamespace, kyvernoPolicyResource, refusal[1]).
		DoRaw(ctx)
	var current replicaCapPolicy
	if err != nil || json.Unmarshal(raw, &current) != nil || current.Name != refusal[1] {
		return ""
	}
	kubeconfig, err := filepath.Abs(filepath.Join(b.runtime, "kubeconfig"))
	if err != nil {
		return ""
	}
	return current.command(p, refusal[2], kubeconfig)
}

func (k replicaCapPolicy) command(p *labcompat.Proposal, reason, kubeconfig string) string {
	spec := k.Spec
	rules := []map[string][]string{{
		"apiGroups": {"apps"}, "apiVersions": {"v1"}, "operations": {"UPDATE"},
		"resources": {"deployments"}, "resourceNames": {p.Change.Name},
	}}
	if k.APIVersion != kyvernoPolicyVersion || k.Kind != "NamespacedValidatingPolicy" ||
		k.Namespace != labNamespace || k.UID == "" || k.ResourceVersion == "" ||
		k.DeletionTimestamp != nil || len(k.OwnerReferences) != 0 || k.Labels[replicaCapLabel] != "true" ||
		policy.GitOpsHeuristic(k.Labels, k.Annotations) || !slices.Equal(spec.ValidationActions, []string{"Deny"}) ||
		!reflect.DeepEqual(spec.MatchConstraints.Rules, rules) || len(spec.MatchConditions) != 1 ||
		spec.MatchConditions[0].Expression != "oldObject.metadata.uid == "+strconv.Quote(p.Before.UID) ||
		len(spec.Validations) != 1 {
		return ""
	}
	check := spec.Validations[0]
	match := replicaCapExpression.FindStringSubmatch(check.Expression)
	if match == nil || check.MessageExpression != "" || check.Message != reason {
		return ""
	}
	cap, _ := strconv.Atoi(match[1])
	target := *p.Change.Replicas
	if target <= cap {
		return ""
	}
	var patch bytes.Buffer
	encoder := json.NewEncoder(&patch)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode([]engine.PatchOp{
		{Op: "test", Path: "/metadata/uid", Value: string(k.UID)},
		{Op: "test", Path: "/metadata/resourceVersion", Value: k.ResourceVersion},
		{Op: "replace", Path: "/spec/validations/0/expression", Value: fmt.Sprintf("object.spec.replicas <= %d", target)},
		{Op: "replace", Path: "/spec/validations/0/message", Value: fmt.Sprintf("Replica cap: this Deployment allows at most %d replicas.", target)},
	})
	if err != nil {
		return ""
	}
	kubectl := "kubectl --kubeconfig " + shellArgument(kubeconfig) + " --context " + labContext
	return "test \"$(" + kubectl + " get namespace kube-system -o jsonpath='{.metadata.uid}')\" = " +
		shellArgument(p.Cluster) + " && " + kubectl + " --namespace " + labNamespace + " patch " +
		kyvernoPolicyResource + ".policies.kyverno.io " + shellArgument(k.Name) + " --type=json --patch " + shellArgument(strings.TrimSuffix(patch.String(), "\n"))
}

func shellArgument(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

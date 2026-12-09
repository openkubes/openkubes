// Package policy is the Policy-as-Code registry (productization Step 4): it
// loads a CapabilityPolicy (spec/policy.schema.json, spec/policy.md), enforces
// the loader rules P1–P12, and answers the policy-level part of evaluation
// (namespace, rule match, tier, GitOps ownership, mandate limits, parameter
// bounds). Live predicates (requirements) are proven by action plugins, which
// arrive with the unified engine in Step 6.
package policy

import "encoding/json"

// Tier is a rule's risk tier, ordered READ_ONLY < HOTL_ELIGIBLE < HITL_REQUIRED < DENIED.
type Tier string

const (
	ReadOnly     Tier = "READ_ONLY"
	HOTLEligible Tier = "HOTL_ELIGIBLE"
	HITLRequired Tier = "HITL_REQUIRED"
	Denied       Tier = "DENIED"
)

func (t Tier) rank() int {
	switch t {
	case ReadOnly:
		return 0
	case HOTLEligible:
		return 1
	case HITLRequired:
		return 2
	case Denied:
		return 3
	}
	return -1
}

// Action names a compile-time action plugin.
type Action string

const (
	ScaleDeployment    Action = "scale_deployment"
	SetDeploymentImage Action = "set_deployment_image"
	RestoreRollout     Action = "restore_rollout"
	EvictUnhealthyPod  Action = "evict_unhealthy_pod"
	SetIngressBackend  Action = "set_ingress_backend"
	ProposeGitPR       Action = "propose_git_pr"
)

// actionSpec is the registry's view of a plugin until the engine (Step 6)
// supplies TierFloor and HOTLCapable from the plugins themselves.
type actionSpec struct {
	floor Tier
}

var actions = map[Action]actionSpec{
	ScaleDeployment:    {floor: HITLRequired},
	SetDeploymentImage: {floor: HITLRequired},
	RestoreRollout:     {floor: HOTLEligible},
	EvictUnhealthyPod:  {floor: HOTLEligible},
	SetIngressBackend:  {floor: HITLRequired},
	ProposeGitPR:       {floor: HITLRequired},
}

// ADR-036 hard caps for standing mandates. A policy can only tighten them.
const (
	CapTTLSeconds         = 3600
	CapUses               = 10
	CapMinIntervalSeconds = 60
	CapMaxIntervalSeconds = 3600
)

type Policy struct {
	APIVersion string   `json:"apiVersion"`
	Kind       string   `json:"kind"`
	Metadata   Metadata `json:"metadata"`
	Spec       Spec     `json:"spec"`

	digest   string
	document string
}

// Digest is sha256(JCS(parsed document)) (rule P12); it identifies the policy.
func (p *Policy) Digest() string { return p.digest }

// Document is the canonical JSON the digest covers, as stored in the ledger.
func (p *Policy) Document() string { return p.document }

type Metadata struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type Spec struct {
	Cluster        Cluster        `json:"cluster"`
	Environment    string         `json:"environment"`
	Approvals      Approvals      `json:"approvals"`
	StandingLimits StandingLimits `json:"standingLimits"`
	Witness        Witness        `json:"witness"`
	Namespaces     []string       `json:"namespaces"`
	Images         *Images        `json:"images,omitempty"`
	GitOps         GitOps         `json:"gitops"`
	Rules          []Rule         `json:"rules"`
}

type Cluster struct {
	Name string `json:"name"`
	UID  string `json:"uid,omitempty"`
}

type Approvals struct {
	OneTime        OneTimeApprovals `json:"oneTime"`
	Mandate        Quorum           `json:"mandate"`
	Reconciliation Quorum           `json:"reconciliation"`
}

type OneTimeApprovals struct {
	Required           int `json:"required"`
	TTLSeconds         int `json:"ttlSeconds"`
	ProposalTTLSeconds int `json:"proposalTTLSeconds"`
}

type Quorum struct {
	Required int `json:"required"`
}

type StandingLimits struct {
	MaxTTLSeconds      int `json:"maxTTLSeconds"`
	MaxUses            int `json:"maxUses"`
	MinIntervalSeconds int `json:"minIntervalSeconds"`
}

type Witness struct {
	VerifyTimeoutSeconds        int `json:"verifyTimeoutSeconds"`
	ReconciliationMaxAgeSeconds int `json:"reconciliationMaxAgeSeconds"`
}

type Images struct {
	Registries    []string `json:"registries"`
	RequireDigest bool     `json:"requireDigest"`
}

type GitOps struct {
	Detection string  `json:"detection"`
	Owners    []Owner `json:"owners"`
}

type Owner struct {
	Name                  string `json:"name"`
	Target                Target `json:"target"`
	Provider              string `json:"provider"`
	Repository            string `json:"repository"`
	BaseBranch            string `json:"baseBranch"`
	Path                  string `json:"path"`
	CandidateBranchPrefix string `json:"candidateBranchPrefix"`
	APIURL                string `json:"apiURL,omitempty"`
}

// Target selects objects in one namespace by exactly one of Names, Selector or Any.
type Target struct {
	Namespace string         `json:"namespace"`
	Names     []string       `json:"names,omitempty"`
	Selector  *LabelSelector `json:"selector,omitempty"`
	Any       bool           `json:"any,omitempty"`
}

type LabelSelector struct {
	MatchLabels map[string]string `json:"matchLabels"`
}

type Rule struct {
	Name         string          `json:"name"`
	Action       Action          `json:"action"`
	Tier         Tier            `json:"tier"`
	Target       Target          `json:"target"`
	Requirements *Requirements   `json:"requirements,omitempty"`
	Standing     *Standing       `json:"standing,omitempty"`
	Parameters   json.RawMessage `json:"parameters,omitempty"`

	// Typed parameters, decoded by the loader for the rule's action.
	Scale   *ScaleParams   `json:"-"`
	Image   *ImageParams   `json:"-"`
	Evict   *EvictParams   `json:"-"`
	Ingress *IngressParams `json:"-"`
	GitPR   *GitPRParams   `json:"-"`
}

type Requirements struct {
	MinReplicas          int    `json:"minReplicas,omitempty"`
	PodDisruptionBudget  string `json:"podDisruptionBudget,omitempty"`
	PodTemplateProfile   string `json:"podTemplateProfile,omitempty"`
	RefuseWhenAutoscaled bool   `json:"refuseWhenAutoscaled"`
}

type Standing struct {
	PinnedTemplateOnly bool `json:"pinnedTemplateOnly"`
}

type ScaleParams struct {
	Replicas struct {
		Min int `json:"min"`
		Max int `json:"max"`
	} `json:"replicas"`
}

type ImageParams struct {
	Containers []string `json:"containers,omitempty"`
}

type EvictParams struct {
	FailureSignals          []string `json:"failureSignals"`
	FixtureExitCodes        []int    `json:"fixtureExitCodes,omitempty"`
	ReadinessFailureSeconds int      `json:"readinessFailureSeconds"`
}

type IngressParams struct {
	Host           string          `json:"host"`
	Path           string          `json:"path"`
	PathType       string          `json:"pathType"`
	ServicePort    int             `json:"servicePort"`
	Backends       []string        `json:"backends"`
	BackendService *BackendService `json:"backendService,omitempty"`
}

type BackendService struct {
	Type     string            `json:"type,omitempty"`
	Selector map[string]string `json:"selector,omitempty"`
}

type GitPRParams struct {
	Owner          string   `json:"owner"`
	AllowedChanges []string `json:"allowedChanges,omitempty"`
}

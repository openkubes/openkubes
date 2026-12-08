def owner($kind):
  [ .metadata.ownerReferences[]? | select(.controller == true and .kind == $kind) | .uid ][0];

def gitops:
  (.metadata.labels // {}) as $labels
  | (.metadata.annotations // {}) as $annotations
  | ($labels | has("argocd.argoproj.io/instance") or has("kustomize.toolkit.fluxcd.io/name") or
      has("helm.toolkit.fluxcd.io/name") or .["app.kubernetes.io/managed-by"] == "Helm")
    or ($annotations | has("argocd.argoproj.io/tracking-id") or has("meta.helm.sh/release-name"));

[.items[] | select(.kind=="Deployment" and .metadata.deletionTimestamp==null)] as $deployments
| [.items[] | select(.kind=="ReplicaSet")] as $sets
| [.items[] | select(.kind=="Pod" and .metadata.deletionTimestamp==null)] as $pods
| [.items[] | select(.kind=="Event" and .type=="Warning")] as $events
| { workloads: [$deployments[] | . as $d
    | [$sets[] | select(owner("Deployment") == $d.metadata.uid) | .metadata.uid] as $setIDs
    | [$pods[] | select(owner("ReplicaSet") as $owner | $setIDs | index($owner))] as $owned
    | ([$d.metadata.uid] + $setIDs + [$owned[].metadata.uid]) as $uids
    | {name:.metadata.name, uid:.metadata.uid, generation:.metadata.generation,
       observed:(.status.observedGeneration // 0), desired:(.spec.replicas // 1),
       ready:(.status.readyReplicas // 0), updated:(.status.updatedReplicas // 0),
       gitops:gitops,
       pods:[$owned[] | {name:.metadata.name, phase:.status.phase,
         ready:any(.status.conditions[]?; .type=="Ready" and .status=="True"),
         reasons:([(.status.initContainerStatuses[]?, .status.containerStatuses[]?) |
            (.state.waiting.reason?, .state.terminated.reason?, .lastState.terminated.reason?) |
             select(. != null and . != "Completed")] | unique),
         restarts:([.status.containerStatuses[]?.restartCount] | add // 0)}],
       warnings:([$events[] | select(.involvedObject.uid as $uid | $uids | index($uid))]
         | sort_by(.lastTimestamp // .eventTime // .metadata.creationTimestamp) |
             reverse | .[:6] | map({reason, object:.involvedObject.name, count:(.count // 1),
               at:(.lastTimestamp // .eventTime // .metadata.creationTimestamp)})),
         blocked: any($d.status.conditions[]?; .type=="Progressing" and .status=="False"),
         resources: [$d.spec.template.spec.containers[] | {name, requests:(.resources.requests // {}), limits:(.resources.limits // {})}]
      }]
  }

# HITL tier (Step 9a, D10): lab-executor and lab-verifier run the unified
# engine (research/ok-control-plane, image $cp_image). The executor keeps the
# old /mcp, /diagnose and admin wire formats; the verifier is a separate signing
# witness. inspect_deployment is served by the old binary as a read-only
# sidecar in the read-only reader Pod until native diagnostics exist.
def hardened: {allowPrivilegeEscalation:false,readOnlyRootFilesystem:true,capabilities:{drop:["ALL"]}};
def podsec: {runAsNonRoot:true,runAsUser:65532,runAsGroup:65532,fsGroup:65532,seccompProfile:{type:"RuntimeDefault"}};
def meta($name): {labels:{"openkubes.io/component":$name},annotations:{"openkubes.io/source-image-id":$image_id,"openkubes.io/control-plane-image-id":$cp_image_id}};
{apiVersion:"v1",kind:"List",items:[
 {apiVersion:"v1",kind:"Namespace",metadata:{name:"kagent-execution",labels:{"openkubes.io/ticket":"OK-236","pod-security.kubernetes.io/enforce":"restricted","pod-security.kubernetes.io/enforce-version":"v1.34"}}},
 {apiVersion:"v1",kind:"ServiceAccount",metadata:{name:"lab-executor",namespace:"kagent-execution"}},
 {apiVersion:"v1",kind:"ServiceAccount",metadata:{name:"lab-reader",namespace:"kagent-execution"}},
 {apiVersion:"v1",kind:"ServiceAccount",metadata:{name:"lab-verifier",namespace:"kagent-execution"}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-executor-auth",namespace:"kagent-execution"},type:"Opaque",stringData:{
   client:($client|rtrimstr("\n")),operator:($operator|rtrimstr("\n")),diagnose:($diagnose|rtrimstr("\n")),
   "reader-client":($reader_client|rtrimstr("\n")),"witness-client":($witness_client|rtrimstr("\n")),"witness.pub":$witness_pub,"audit.key":$audit_key}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-reader-auth",namespace:"kagent-execution"},type:"Opaque",stringData:{
   "reader-client":($reader_client|rtrimstr("\n")),diagnose:($diagnose|rtrimstr("\n"))}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-verifier-auth",namespace:"kagent-execution"},type:"Opaque",stringData:{
   "witness-client":($witness_client|rtrimstr("\n")),"witness.key":$witness_key,operator:($operator|rtrimstr("\n"))}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-executor-client",namespace:"kagent"},type:"Opaque",stringData:{Authorization:("Bearer "+($client|rtrimstr("\n")))}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-diagnosis-client",namespace:"kagent"},type:"Opaque",stringData:{Authorization:("Bearer "+($diagnose|rtrimstr("\n")))}},
 {apiVersion:"v1",kind:"ConfigMap",metadata:{name:"lab-policy",namespace:"kagent-execution"},data:{"policy.yaml":$policy}},
 {apiVersion:"v1",kind:"PersistentVolumeClaim",metadata:{name:"hitl-ledger",namespace:"kagent-execution"},spec:{accessModes:["ReadWriteOnce"],resources:{requests:{storage:"128Mi"}}}},
 {apiVersion:"v1",kind:"PersistentVolumeClaim",metadata:{name:"target-coordination",namespace:"kagent-execution"},spec:{accessModes:["ReadWriteOnce"],resources:{requests:{storage:"128Mi"}}}},
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:"lab-executor",namespace:"kagent-execution"},spec:{replicas:1,strategy:{type:"Recreate"},
  selector:{matchLabels:{"openkubes.io/component":"lab-executor"}},template:{metadata:meta("lab-executor"),spec:{
  serviceAccountName:"lab-executor",securityContext:podsec,
  volumes:[{name:"keys",secret:{secretName:"lab-executor-auth",defaultMode:288}},
   {name:"ledger",persistentVolumeClaim:{claimName:"hitl-ledger"}},
   {name:"coordination",persistentVolumeClaim:{claimName:"target-coordination"}},
   {name:"policy",configMap:{name:"lab-policy"}},{name:"tmp",emptyDir:{sizeLimit:"16Mi"}}],
  containers:[
   {name:"executor",image:$cp_image,imagePullPolicy:"Never",args:["lab","hitl-executor"],
    env:[{name:"LAB_CLUSTER_UID",value:$cluster},{name:"HOSTNAME",valueFrom:{fieldRef:{fieldPath:"metadata.name"}}},{name:"TMPDIR",value:"/tmp"}],
    volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true},{name:"ledger",mountPath:"/state"},{name:"coordination",mountPath:"/coordination"},{name:"policy",mountPath:"/policy",readOnly:true},{name:"tmp",mountPath:"/tmp"}],
    resources:{requests:{cpu:"10m",memory:"48Mi"},limits:{cpu:"500m",memory:"256Mi"}},securityContext:hardened,
    readinessProbe:{httpGet:{path:"/health",port:8080},periodSeconds:3}}]}}}},
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:"lab-reader",namespace:"kagent-execution"},spec:{replicas:1,strategy:{type:"Recreate"},
  selector:{matchLabels:{"openkubes.io/component":"lab-reader"}},template:{metadata:meta("lab-reader"),spec:{
  serviceAccountName:"lab-reader",securityContext:podsec,
  volumes:[{name:"keys",secret:{secretName:"lab-reader-auth",defaultMode:288}}],
  containers:[
   {name:"reader",image:$cp_image,imagePullPolicy:"Never",args:["lab","reader"],
    volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true}],
    resources:{requests:{cpu:"10m",memory:"32Mi"},limits:{cpu:"300m",memory:"128Mi"}},securityContext:hardened,
    readinessProbe:{httpGet:{path:"/health",port:8082},periodSeconds:3}},
   {name:"diagnose",image:$image,imagePullPolicy:"Never",env:[{name:"LAB_MODE",value:"diagnose"},{name:"LAB_CLUSTER_UID",value:$cluster}],
    volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true}],
    resources:{requests:{cpu:"10m",memory:"32Mi"},limits:{cpu:"300m",memory:"128Mi"}},securityContext:hardened}]}}}},
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:"lab-verifier",namespace:"kagent-execution"},spec:{replicas:1,strategy:{type:"Recreate"},
  selector:{matchLabels:{"openkubes.io/component":"lab-verifier"}},template:{metadata:meta("lab-verifier"),spec:{
  serviceAccountName:"lab-verifier",securityContext:podsec,
  volumes:[{name:"keys",secret:{secretName:"lab-verifier-auth",defaultMode:288}}],
  containers:[{name:"witness",image:$cp_image,imagePullPolicy:"Never",args:["lab","witness"],
    volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true}],
    resources:{requests:{cpu:"10m",memory:"32Mi"},limits:{cpu:"300m",memory:"128Mi"}},securityContext:hardened,
    readinessProbe:{httpGet:{path:"/health",port:8081},periodSeconds:3}}]}}}},
 {apiVersion:"v1",kind:"Service",metadata:{name:"lab-executor",namespace:"kagent-execution"},spec:{selector:{"openkubes.io/component":"lab-executor"},ports:[{name:"mcp",port:8080,targetPort:8080}]}},
 {apiVersion:"v1",kind:"Service",metadata:{name:"lab-reader",namespace:"kagent-execution"},spec:{selector:{"openkubes.io/component":"lab-reader"},ports:[{name:"read",port:8082,targetPort:8082},{name:"diagnose",port:8090,targetPort:8090}]}},
 {apiVersion:"networking.k8s.io/v1",kind:"NetworkPolicy",metadata:{name:"reader-caller-isolation",namespace:"kagent-execution"},spec:{podSelector:{matchLabels:{"openkubes.io/component":"lab-reader"}},policyTypes:["Ingress"],ingress:[
 {from:[{podSelector:{matchLabels:{"openkubes.io/component":"lab-executor"}}}],ports:[{protocol:"TCP",port:8082},{protocol:"TCP",port:8090}]}]}},
 {apiVersion:"v1",kind:"Service",metadata:{name:"lab-verifier",namespace:"kagent-execution"},spec:{selector:{"openkubes.io/component":"lab-verifier"},ports:[{name:"witness",port:8081,targetPort:8081}]}},
 {apiVersion:"networking.k8s.io/v1",kind:"NetworkPolicy",metadata:{name:"executor-caller-isolation",namespace:"kagent-execution"},spec:{podSelector:{matchLabels:{"openkubes.io/component":"lab-executor"}},policyTypes:["Ingress"],ingress:[
 {from:[{namespaceSelector:{matchLabels:{"kubernetes.io/metadata.name":"kagent"}},podSelector:{matchExpressions:[{key:"kagent",operator:"Exists"}]}},
        {namespaceSelector:{matchLabels:{"kubernetes.io/metadata.name":"kagent"}},podSelector:{matchLabels:{"app.kubernetes.io/component":"controller"}}}],ports:[{protocol:"TCP",port:8080}]}]}},
 {apiVersion:"networking.k8s.io/v1",kind:"NetworkPolicy",metadata:{name:"witness-caller-isolation",namespace:"kagent-execution"},spec:{podSelector:{matchLabels:{"openkubes.io/component":"lab-verifier"}},policyTypes:["Ingress"],ingress:[
 {from:[{podSelector:{matchLabels:{"openkubes.io/component":"lab-executor"}}}],ports:[{protocol:"TCP",port:8081}]}]}}
]}

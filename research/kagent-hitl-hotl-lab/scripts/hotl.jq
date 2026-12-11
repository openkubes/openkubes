# HOTL tier (Step 9b, D10/D11): lab-repair-executor runs the unified engine
# (image $cp_image). Its deterministic detector loop repairs under an ACTIVE
# human-issued mandate; the agent only reads (inspect_repair). lab-repair-verifier
# is a separate signing witness. The trigger and its CronJob keep the old binary
# ($image) and only ask the agent for a report.
def hardened: {allowPrivilegeEscalation:false,readOnlyRootFilesystem:true,capabilities:{drop:["ALL"]}};
def podsec: {runAsNonRoot:true,runAsUser:65532,runAsGroup:65532,fsGroup:65532,seccompProfile:{type:"RuntimeDefault"}};
def meta($name): {labels:{"openkubes.io/component":$name},annotations:{"openkubes.io/source-image-id":$image_id,"openkubes.io/control-plane-image-id":$cp_image_id}};
def key: rtrimstr("\n");
def service($name;$port):{apiVersion:"v1",kind:"Service",metadata:{name:$name,namespace:"kagent-execution"},spec:{selector:{"openkubes.io/component":$name},ports:[{port:$port,targetPort:$port}]}};
{apiVersion:"v1",kind:"List",items:[
 ("lab-repair-executor","lab-repair-reader","lab-repair-verifier","lab-repair-trigger","lab-repair-tick" | {apiVersion:"v1",kind:"ServiceAccount",metadata:{name:.,namespace:"kagent-execution"},automountServiceAccountToken:false}),
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-repair-auth",namespace:"kagent-execution"},type:"Opaque",stringData:{
   client:($client|key),operator:($operator|key),trigger:($trigger|key),"reader-client":($reader_client|key),"witness-client":($witness_client|key),
   "witness.pub":$witness_pub,"audit.key":$audit_key}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-repair-reader-auth",namespace:"kagent-execution"},type:"Opaque",stringData:{
   "reader-client":($reader_client|key)}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-repair-verifier-auth",namespace:"kagent-execution"},type:"Opaque",stringData:{
   operator:($operator|key),"witness-client":($witness_client|key),"witness.key":$witness_key}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-repair-client",namespace:"kagent"},type:"Opaque",stringData:{Authorization:("Bearer "+($client|key))}},
 {apiVersion:"v1",kind:"ConfigMap",metadata:{name:"lab-repair-policy",namespace:"kagent-execution"},data:{"policy.yaml":$policy}},
 {apiVersion:"v1",kind:"PersistentVolumeClaim",metadata:{name:"repair-ledger",namespace:"kagent-execution"},spec:{accessModes:["ReadWriteOnce"],resources:{requests:{storage:"128Mi"}}}},
 {apiVersion:"v1",kind:"PersistentVolumeClaim",metadata:{name:"target-coordination",namespace:"kagent-execution"},spec:{accessModes:["ReadWriteOnce"],resources:{requests:{storage:"128Mi"}}}},
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:"lab-repair-executor",namespace:"kagent-execution"},spec:{replicas:1,strategy:{type:"Recreate"},
  selector:{matchLabels:{"openkubes.io/component":"lab-repair-executor"}},template:{metadata:meta("lab-repair-executor"),spec:{
  serviceAccountName:"lab-repair-executor",automountServiceAccountToken:true,securityContext:podsec,
  volumes:[{name:"keys",secret:{secretName:"lab-repair-auth",defaultMode:288,items:([("client","operator","reader-client","witness-client","witness.pub","audit.key")|{key:.,path:.}])}},
   {name:"ledger",persistentVolumeClaim:{claimName:"repair-ledger"}},
   {name:"coordination",persistentVolumeClaim:{claimName:"target-coordination"}},
   {name:"policy",configMap:{name:"lab-repair-policy"}},{name:"tmp",emptyDir:{sizeLimit:"16Mi"}}],
  containers:[{name:"executor",image:$cp_image,imagePullPolicy:"Never",args:["lab","hotl-executor"],
    env:[{name:"LAB_CLUSTER_UID",value:$cluster},{name:"LAB_FIXTURE_IMAGE",value:$fixture},
     {name:"HOSTNAME",valueFrom:{fieldRef:{fieldPath:"metadata.name"}}},{name:"TMPDIR",value:"/tmp"}],
    volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true},{name:"ledger",mountPath:"/state"},{name:"coordination",mountPath:"/coordination"},{name:"policy",mountPath:"/policy",readOnly:true},{name:"tmp",mountPath:"/tmp"}],
    resources:{requests:{cpu:"10m",memory:"48Mi"},limits:{cpu:"500m",memory:"256Mi"}},securityContext:hardened,
    readinessProbe:{httpGet:{path:"/health",port:8080},periodSeconds:3}}]}}}},
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:"lab-repair-reader",namespace:"kagent-execution"},spec:{replicas:1,strategy:{type:"Recreate"},
  selector:{matchLabels:{"openkubes.io/component":"lab-repair-reader"}},template:{metadata:meta("lab-repair-reader"),spec:{
  serviceAccountName:"lab-repair-reader",automountServiceAccountToken:true,securityContext:podsec,
  volumes:[{name:"keys",secret:{secretName:"lab-repair-reader-auth",defaultMode:288}}],
  containers:[{name:"reader",image:$cp_image,imagePullPolicy:"Never",args:["lab","reader"],
    volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true}],
    resources:{requests:{cpu:"10m",memory:"32Mi"},limits:{cpu:"300m",memory:"128Mi"}},securityContext:hardened,
    readinessProbe:{httpGet:{path:"/health",port:8082},periodSeconds:3}}]}}}},
 {apiVersion:"networking.k8s.io/v1",kind:"NetworkPolicy",metadata:{name:"repair-reader-caller-isolation",namespace:"kagent-execution"},spec:{
  podSelector:{matchLabels:{"openkubes.io/component":"lab-repair-reader"}},policyTypes:["Ingress"],ingress:[
  {from:[{podSelector:{matchLabels:{"openkubes.io/component":"lab-repair-executor"}}}],ports:[{protocol:"TCP",port:8082}]}]}},
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:"lab-repair-verifier",namespace:"kagent-execution"},spec:{replicas:1,strategy:{type:"Recreate"},
  selector:{matchLabels:{"openkubes.io/component":"lab-repair-verifier"}},template:{metadata:meta("lab-repair-verifier"),spec:{
  serviceAccountName:"lab-repair-verifier",automountServiceAccountToken:true,securityContext:podsec,
  volumes:[{name:"keys",secret:{secretName:"lab-repair-verifier-auth",defaultMode:288}}],
  containers:[{name:"witness",image:$cp_image,imagePullPolicy:"Never",args:["lab","witness","--key-id","lab-repair-verifier-1"],
    env:[{name:"LAB_FIXTURE_IMAGE",value:$fixture}],
    volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true}],
    resources:{requests:{cpu:"10m",memory:"32Mi"},limits:{cpu:"300m",memory:"128Mi"}},securityContext:hardened,
    readinessProbe:{httpGet:{path:"/health",port:8081},periodSeconds:3}}]}}}},
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:"lab-repair-trigger",namespace:"kagent-execution"},spec:{replicas:1,strategy:{type:"Recreate"},
  selector:{matchLabels:{"openkubes.io/component":"lab-repair-trigger"}},template:{metadata:meta("lab-repair-trigger"),spec:{
  serviceAccountName:"lab-repair-trigger",automountServiceAccountToken:false,securityContext:podsec,
  volumes:[{name:"keys",secret:{secretName:"lab-repair-auth",defaultMode:288,items:[{key:"trigger",path:"trigger"}]}}],
  containers:[{name:"server",image:$image,imagePullPolicy:"Never",env:[{name:"LAB_MODE",value:"repair-trigger"}],
    volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true}],
    resources:{requests:{cpu:"10m",memory:"32Mi"},limits:{cpu:"300m",memory:"128Mi"}},securityContext:hardened,
    readinessProbe:{httpGet:{path:"/health",port:8080},periodSeconds:3}}]}}}},
 service("lab-repair-executor";8080),service("lab-repair-reader";8082),service("lab-repair-verifier";8081),service("lab-repair-trigger";8080),
 {apiVersion:"batch/v1",kind:"CronJob",metadata:{name:"lab-repair-check",namespace:"kagent-execution"},spec:{schedule:"* * * * *",timeZone:"Etc/UTC",suspend:true,concurrencyPolicy:"Forbid",startingDeadlineSeconds:30,successfulJobsHistoryLimit:8,failedJobsHistoryLimit:8,
  jobTemplate:{spec:{backoffLimit:0,activeDeadlineSeconds:240,template:{metadata:{labels:{"openkubes.io/component":"lab-repair-tick"}},spec:{serviceAccountName:"lab-repair-tick",automountServiceAccountToken:false,restartPolicy:"Never",
  securityContext:podsec,volumes:[{name:"keys",secret:{secretName:"lab-repair-auth",defaultMode:288,items:[{key:"trigger",path:"trigger"}]}}],
  containers:[{name:"tick",image:$image,imagePullPolicy:"Never",env:[{name:"LAB_MODE",value:"repair-tick"}],volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true}],resources:{requests:{cpu:"10m",memory:"16Mi"},limits:{cpu:"100m",memory:"128Mi"}},securityContext:hardened}]}}}}}}
]}

def workload($name;$mode;$keys;$api):
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:$name,namespace:"kagent-execution"},spec:{replicas:1,strategy:{type:"Recreate"},selector:{matchLabels:{"openkubes.io/component":$name}},template:{metadata:{labels:{"openkubes.io/component":$name},annotations:{"openkubes.io/source-image-id":$image_id}},spec:{
 serviceAccountName:$name,automountServiceAccountToken:$api,securityContext:{runAsNonRoot:true,runAsUser:65532,runAsGroup:65532,fsGroup:65532,seccompProfile:{type:"RuntimeDefault"}},
 volumes:([{name:"keys",secret:{secretName:"lab-repair-auth",defaultMode:288,items:[$keys[]|{key:.,path:.}]}}]+(if $mode=="repair-executor" then [{name:"ledger",persistentVolumeClaim:{claimName:"repair-ledger"}}] else [] end)),
 containers:[{name:"server",image:$image,imagePullPolicy:"Never",env:[{name:"LAB_MODE",value:$mode},{name:"LAB_CLUSTER_UID",value:$cluster},{name:"LAB_FIXTURE_IMAGE",value:$fixture}],
 volumeMounts:([{name:"keys",mountPath:"/keys",readOnly:true}]+(if $mode=="repair-executor" then [{name:"ledger",mountPath:"/state"}] else [] end)),
 resources:{requests:{cpu:"10m",memory:"32Mi"},limits:{cpu:"300m",memory:"128Mi"}},securityContext:{allowPrivilegeEscalation:false,readOnlyRootFilesystem:true,capabilities:{drop:["ALL"]}}}
 +(if $mode!="repair-verifier" then {readinessProbe:{httpGet:{path:"/health",port:8080},periodSeconds:3}} else {} end)]}}}};
def service($name;$port):{apiVersion:"v1",kind:"Service",metadata:{name:$name,namespace:"kagent-execution"},spec:{selector:{"openkubes.io/component":$name},ports:[{port:$port,targetPort:$port}]}};
{apiVersion:"v1",kind:"List",items:[
 ("lab-repair-executor","lab-repair-verifier","lab-repair-trigger","lab-repair-tick" | {apiVersion:"v1",kind:"ServiceAccount",metadata:{name:.,namespace:"kagent-execution"},automountServiceAccountToken:false}),
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-repair-auth",namespace:"kagent-execution"},type:"Opaque",stringData:{client:($client|rtrimstr("\n")),operator:($operator|rtrimstr("\n")),verifier:($verifier|rtrimstr("\n")),trigger:($trigger|rtrimstr("\n"))}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-repair-client",namespace:"kagent"},type:"Opaque",stringData:{Authorization:("Bearer "+($client|rtrimstr("\n")))}},
 {apiVersion:"v1",kind:"PersistentVolumeClaim",metadata:{name:"repair-ledger",namespace:"kagent-execution"},spec:{accessModes:["ReadWriteOnce"],resources:{requests:{storage:"128Mi"}}}},
 workload("lab-repair-executor";"repair-executor";["client","operator","verifier"];true),
 workload("lab-repair-verifier";"repair-verifier";["operator","verifier"];true),
 workload("lab-repair-trigger";"repair-trigger";["trigger"];false),
 service("lab-repair-executor";8080),service("lab-repair-verifier";8081),service("lab-repair-trigger";8080),
 {apiVersion:"batch/v1",kind:"CronJob",metadata:{name:"lab-repair-check",namespace:"kagent-execution"},spec:{schedule:"* * * * *",timeZone:"Etc/UTC",suspend:true,concurrencyPolicy:"Forbid",startingDeadlineSeconds:30,successfulJobsHistoryLimit:8,failedJobsHistoryLimit:8,
  jobTemplate:{spec:{backoffLimit:0,activeDeadlineSeconds:240,template:{metadata:{labels:{"openkubes.io/component":"lab-repair-tick"}},spec:{serviceAccountName:"lab-repair-tick",automountServiceAccountToken:false,restartPolicy:"Never",
  securityContext:{runAsNonRoot:true,runAsUser:65532,runAsGroup:65532,fsGroup:65532,seccompProfile:{type:"RuntimeDefault"}},volumes:[{name:"keys",secret:{secretName:"lab-repair-auth",defaultMode:288,items:[{key:"trigger",path:"trigger"}]}}],
  containers:[{name:"tick",image:$image,imagePullPolicy:"Never",env:[{name:"LAB_MODE",value:"repair-tick"}],volumeMounts:[{name:"keys",mountPath:"/keys",readOnly:true}],resources:{requests:{cpu:"10m",memory:"16Mi"},limits:{cpu:"100m",memory:"128Mi"}},securityContext:{allowPrivilegeEscalation:false,readOnlyRootFilesystem:true,capabilities:{drop:["ALL"]}}}]}}}}}}
]}

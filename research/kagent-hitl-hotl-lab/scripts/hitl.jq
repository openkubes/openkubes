def workload($name;$mode):
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:$name,namespace:"kagent-execution"},spec:{replicas:1,strategy:{type:"Recreate"},
 selector:{matchLabels:{"openkubes.io/component":$name}},template:{metadata:{labels:{"openkubes.io/component":$name},annotations:{"openkubes.io/source-image-id":$image_id}},spec:{
 serviceAccountName:$name,securityContext:{runAsNonRoot:true,runAsUser:65532,runAsGroup:65532,fsGroup:65532,seccompProfile:{type:"RuntimeDefault"}},
 volumes:([{name:"keys",secret:{secretName:"lab-executor-auth",defaultMode:288,items:([{key:"operator",path:"operator"}] + (if $mode=="executor" then [{key:"client",path:"client"},{key:"diagnose",path:"diagnose"}] else [] end))}}]
 + (if $mode=="executor" then [{name:"ledger",persistentVolumeClaim:{claimName:"hitl-ledger"}}] else [] end)),
 containers:[{name:$mode,image:$image,imagePullPolicy:"Never",env:[{name:"LAB_MODE",value:$mode},{name:"LAB_CLUSTER_UID",value:$cluster}],
 volumeMounts:([{name:"keys",mountPath:"/keys",readOnly:true}] + (if $mode=="executor" then [{name:"ledger",mountPath:"/state"}] else [] end)),
 resources:{requests:{cpu:"10m",memory:"32Mi"},limits:{cpu:"300m",memory:"128Mi"}},
 securityContext:{allowPrivilegeEscalation:false,readOnlyRootFilesystem:true,capabilities:{drop:["ALL"]}}}
 + (if $mode=="executor" then {readinessProbe:{httpGet:{path:"/health",port:8080},periodSeconds:3}} else {} end)]}}}};
{apiVersion:"v1",kind:"List",items:[
 {apiVersion:"v1",kind:"Namespace",metadata:{name:"kagent-execution",labels:{"openkubes.io/ticket":"OK-236","pod-security.kubernetes.io/enforce":"restricted","pod-security.kubernetes.io/enforce-version":"v1.34"}}},
 {apiVersion:"v1",kind:"ServiceAccount",metadata:{name:"lab-executor",namespace:"kagent-execution"}},
 {apiVersion:"v1",kind:"ServiceAccount",metadata:{name:"lab-verifier",namespace:"kagent-execution"}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-executor-auth",namespace:"kagent-execution"},type:"Opaque",stringData:{client:($client|rtrimstr("\n")),operator:($operator|rtrimstr("\n")),diagnose:($diagnose|rtrimstr("\n"))}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-executor-client",namespace:"kagent"},type:"Opaque",stringData:{Authorization:("Bearer "+($client|rtrimstr("\n")))}},
 {apiVersion:"v1",kind:"Secret",metadata:{name:"lab-diagnosis-client",namespace:"kagent"},type:"Opaque",stringData:{Authorization:("Bearer "+($diagnose|rtrimstr("\n")))}},
 {apiVersion:"v1",kind:"PersistentVolumeClaim",metadata:{name:"hitl-ledger",namespace:"kagent-execution"},spec:{accessModes:["ReadWriteOnce"],resources:{requests:{storage:"128Mi"}}}},
 workload("lab-executor";"executor"),workload("lab-verifier";"verifier"),
 {apiVersion:"v1",kind:"Service",metadata:{name:"lab-executor",namespace:"kagent-execution"},spec:{selector:{"openkubes.io/component":"lab-executor"},ports:[{name:"mcp",port:8080,targetPort:8080}]}},
 {apiVersion:"networking.k8s.io/v1",kind:"NetworkPolicy",metadata:{name:"executor-caller-isolation",namespace:"kagent-execution"},spec:{podSelector:{matchLabels:{"openkubes.io/component":"lab-executor"}},policyTypes:["Ingress"],ingress:[
 {from:[{namespaceSelector:{matchLabels:{"kubernetes.io/metadata.name":"kagent"}},podSelector:{matchExpressions:[{key:"kagent",operator:"Exists"}]}},
        {namespaceSelector:{matchLabels:{"kubernetes.io/metadata.name":"kagent"}},podSelector:{matchLabels:{"app.kubernetes.io/component":"controller"}}}],ports:[{protocol:"TCP",port:8080}]}]}}
]}

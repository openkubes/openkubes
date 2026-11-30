{apiVersion:"batch/v1",kind:"Job",metadata:{name:$name,namespace:"kagent",labels:{"openkubes.io/ticket":"OK-236"}},spec:{backoffLimit:0,activeDeadlineSeconds:90,
 template:{metadata:{labels:({"openkubes.io/component":"isolation-probe"} + (if $profile=="control" then {} else {kagent:"lab-network-probe"} end))},spec:{restartPolicy:"Never",serviceAccountName:"lab-inspector",automountServiceAccountToken:false,
 securityContext:{runAsNonRoot:true,runAsUser:65532,runAsGroup:65532,seccompProfile:{type:"RuntimeDefault"}},
 volumes:[{name:"ca",configMap:{name:"kube-root-ca.crt"}},{name:"kagent-token",projected:{sources:[{serviceAccountToken:{audience:"kagent",expirationSeconds:600,path:"kagent-token"}}]}}],
 containers:[{name:"probe",image:$image,imagePullPolicy:"Never",env:[{name:"LAB_MODE",value:"probe"},{name:"PROBE_PROFILE",value:$profile},{name:"PROBE_EXECUTOR",value:$executor},{name:"PROBE_REPAIR",value:$repair}],
 volumeMounts:[{name:"ca",mountPath:"/cluster-ca",readOnly:true},{name:"kagent-token",mountPath:"/var/run/secrets/tokens",readOnly:true}],
 resources:{requests:{cpu:"10m",memory:"16Mi"},limits:{cpu:"100m",memory:"128Mi"}},
 securityContext:{allowPrivilegeEscalation:false,readOnlyRootFilesystem:true,capabilities:{drop:["ALL"]}}}]}}}}

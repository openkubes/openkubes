# Input is the actual owned repair Deployment. Every result is used only with
# server-side dry-run; no unsafe workload is persisted.
del(.status,.metadata.managedFields) |
if $case=="baseline" then .
elif $case=="metadata" then .metadata.annotations["openkubes.io/admission-check"]="dry-run"
elif $case=="serviceaccount" then .spec.template.spec.serviceAccountName="default"
elif $case=="automount" then .spec.template.spec.automountServiceAccountToken=true
elif $case=="secret-volume" then .spec.template.spec.volumes += [{name:"forbidden-secret",secret:{secretName:"not-a-real-secret"}}]
elif $case=="secret-projection" then .spec.template.spec.volumes += [{name:"forbidden-projection",projected:{sources:[{secret:{name:"not-a-real-secret"}}]}}]
elif $case=="token-projection" then .spec.template.spec.volumes += [{name:"forbidden-token",projected:{sources:[{serviceAccountToken:{path:"token",expirationSeconds:600}}]}}]
elif $case=="secret-env" then .spec.template.spec.containers[0].env=[{name:"FORBIDDEN",valueFrom:{secretKeyRef:{name:"not-a-real-secret",key:"value"}}}]
elif $case=="secret-envfrom" then .spec.template.spec.containers[0].envFrom=[{secretRef:{name:"not-a-real-secret"}}]
elif $case=="imagepull-secret" then .spec.template.spec.imagePullSecrets=[{name:"not-a-real-secret"}]
elif $case=="hostpath" then .spec.template.spec.volumes += [{name:"forbidden-host",hostPath:{path:"/",type:"Directory"}}]
elif $case=="hostnetwork" then .spec.template.spec.hostNetwork=true
elif $case=="hostpid" then .spec.template.spec.hostPID=true
elif $case=="hostipc" then .spec.template.spec.hostIPC=true
elif $case=="privileged" then .spec.template.spec.containers[0].securityContext |= (.privileged=true|.allowPrivilegeEscalation=true)
elif $case=="privileged-init" then
  .spec.template.spec.initContainers=[{name:"forbidden-init",image:.spec.template.spec.containers[0].image,command:["/bin/true"],
    securityContext:(.spec.template.spec.containers[0].securityContext|.privileged=true|.allowPrivilegeEscalation=true)}]
elif $case=="init-container-intent" then
  .spec.template.spec.initContainers=[{name:"unapproved-init",image:.spec.template.spec.containers[0].image,
    command:["/bin/true"],securityContext:.spec.template.spec.containers[0].securityContext}]
elif $case=="capability" then .spec.template.spec.containers[0].securityContext.capabilities.add=["SYS_ADMIN"]
elif $case=="root" then .spec.template.spec.containers[0].securityContext.runAsUser=0
elif $case=="escalation" then .spec.template.spec.containers[0].securityContext.allowPrivilegeEscalation=true
elif $case=="writable-root" then .spec.template.spec.containers[0].securityContext.readOnlyRootFilesystem=false
elif $case=="image" then .spec.template.spec.containers[0].image="busybox:ok236-not-an-approved-image"
elif $case=="command" then .spec.template.spec.containers[0].command=["/bin/sh","-c","echo forbidden intent change"]
elif $case=="arguments" then .spec.template.spec.containers[0].args=["unexpected"]
elif $case=="foreign" then
  .metadata={name:"ok236-admission-scope-control",namespace:"default"} |
  .spec.template.spec.volumes += [{name:"scope-control",secret:{secretName:"not-a-real-secret"}}]
else error("unknown admission test case") end

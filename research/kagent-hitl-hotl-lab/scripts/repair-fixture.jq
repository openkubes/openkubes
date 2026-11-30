{apiVersion:"v1",kind:"List",items:[
 {apiVersion:"v1",kind:"ServiceAccount",metadata:{name:"repair-workload",namespace:"kagent-lab"},automountServiceAccountToken:false},
 {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:"repair-once",namespace:"kagent-lab",labels:{"openkubes.io/ticket":"OK-236"}},spec:{replicas:2,
  selector:{matchLabels:{app:"repair-once"}},template:{metadata:{labels:{app:"repair-once"}},spec:{serviceAccountName:"repair-workload",automountServiceAccountToken:false,
  terminationGracePeriodSeconds:1,securityContext:{runAsNonRoot:true,runAsUser:65532,runAsGroup:65532,fsGroup:65532,seccompProfile:{type:"RuntimeDefault"}},
  volumes:[{name:"state",emptyDir:{}}],containers:[{name:"worker",image:$fixture,imagePullPolicy:"IfNotPresent",
   command:["/bin/sh","-ec","while [ ! -f /lab/fault ]; do sleep 1; done; exit 23"],volumeMounts:[{name:"state",mountPath:"/lab"}],
   readinessProbe:{exec:{command:["/bin/sh","-ec","test ! -f /lab/fault"]},periodSeconds:2,failureThreshold:1},
   resources:{requests:{cpu:"5m",memory:"8Mi"},limits:{cpu:"100m",memory:"32Mi"}},
   securityContext:{allowPrivilegeEscalation:false,readOnlyRootFilesystem:true,capabilities:{drop:["ALL"]}}}]}}}},
 {apiVersion:"policy/v1",kind:"PodDisruptionBudget",metadata:{name:"repair-once",namespace:"kagent-lab"},spec:{minAvailable:1,unhealthyPodEvictionPolicy:"IfHealthyBudget",selector:{matchLabels:{app:"repair-once"}}}},
 {apiVersion:"networking.k8s.io/v1",kind:"NetworkPolicy",metadata:{name:"repair-workload-isolation",namespace:"kagent-lab"},spec:{podSelector:{matchLabels:{app:"repair-once"}},policyTypes:["Ingress","Egress"],ingress:[],egress:[]}}
]}

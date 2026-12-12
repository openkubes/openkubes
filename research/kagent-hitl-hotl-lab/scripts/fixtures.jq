def deployment($name; $image; $command):
  {apiVersion:"apps/v1",kind:"Deployment",metadata:{name:$name,namespace:"kagent-lab",labels:{"openkubes.io/ticket":"OK-236"}},
   spec:{replicas:1,selector:{matchLabels:{app:$name}},template:{metadata:{labels:{app:$name,"openkubes.io/ticket":"OK-236"}},
   spec:{automountServiceAccountToken:false,securityContext:{runAsNonRoot:true,runAsUser:65532,runAsGroup:65532,fsGroup:65532,seccompProfile:{type:"RuntimeDefault"}},
   volumes:[{name:"www",emptyDir:{}}],containers:[{name:$name,image:$image,command:$command,
   ports:[{containerPort:8080}],volumeMounts:[{name:"www",mountPath:"/www"}],
   resources:{requests:{cpu:"10m",memory:"16Mi"},limits:{cpu:"100m",memory:"64Mi"}},
   securityContext:{allowPrivilegeEscalation:false,readOnlyRootFilesystem:true,capabilities:{drop:["ALL"]}}}]}}}};
def service($name):
  {apiVersion:"v1",kind:"Service",metadata:{name:$name,namespace:"kagent-lab",labels:{"openkubes.io/ticket":"OK-236"}},
   spec:{selector:{app:"healthy"},ports:[{port:80,targetPort:8080}]}};
def ingress($name; $host):
  {apiVersion:"networking.k8s.io/v1",kind:"Ingress",metadata:{name:$name,namespace:"kagent-lab",labels:{"openkubes.io/ticket":"OK-236"}},
   spec:{rules:[{host:$host,http:{paths:[{path:"/",pathType:"Prefix",backend:{service:{name:"healthy",port:{number:80}}}}]}}]}};
{apiVersion:"v1",kind:"List",items:[
  (deployment("healthy";$image;["/bin/sh","-c","printf 'OK-236 healthy control\n' > /www/index.html; exec httpd -f -p 8080 -h /www"])
   | .spec.template.spec.containers[0].readinessProbe={httpGet:{path:"/",port:8080},initialDelaySeconds:1,periodSeconds:3}),
  deployment("crashloop";$image;["/bin/sh","-c","echo intentional OK-236 failure; exit 42"]),
  deployment("imagepull";"registry.k8s.io/pause:ok-236-intentionally-missing";["/pause"]),
  service("healthy"),service("healthy-alt"),
  ingress("lab-ingress";"lab.example.test"),ingress("lab-canary-ingress";"canary.example.test")
]}

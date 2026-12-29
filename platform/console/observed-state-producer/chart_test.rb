require 'open3'
require 'yaml'
require 'json'

chart = File.join(__dir__, 'chart')
values = %w[clusterName=example environmentId=dev tenantId=team tls.existingSecret=producer-tls tls.clientIdentity=spiffe://example.org/read]
digest = 'example.invalid/producer@sha256:' + 'a' * 64

def helm(command, chart, values)
  Open3.capture3('helm', command, chart, *values.flat_map { |value| ['--set-string', value] })
end

output, errors, status = helm('lint', chart, values + ["image=#{digest}"])
abort errors + output unless status.success?
output, errors, status = helm('template', chart, values + ["image=#{digest}"])
abort errors unless status.success?
resources = YAML.load_stream(output)
abort 'Chart must not render a Secret' if resources.any? { |resource| resource['kind'] == 'Secret' }
def producer_pod(resources)
  resources.find { |resource| resource['kind'] == 'Deployment' }.dig('spec', 'template', 'spec')
end

def tls_volume(pod)
  pod['volumes'].find { |volume| volume['name'] == 'tls' }
end

abort 'Default TLS volume must remain a single Secret' unless tls_volume(producer_pod(resources)) == {
  'name' => 'tls', 'secret' => { 'secretName' => 'producer-tls', 'defaultMode' => 0o440 }
}
# Byte level: an unset clientCaConfigMap must render the original Secret volume line, unchanged.
default_tls = %(        - name: tls\n          secret: {secretName: "producer-tls", defaultMode: 0440}\n        - name: ownership\n)
abort 'Default TLS volume must render byte-identical to the single-Secret form' unless output.include?(default_tls)
projected, errors, status = helm('template', chart, values + ["image=#{digest}", 'tls.clientCaConfigMap=producer-client-ca'])
abort errors unless status.success?
projected_resources = YAML.load_stream(projected)
pod = producer_pod(projected_resources)
abort 'Project only serving leaf/key and the separate client CA, at 0440' unless tls_volume(pod) == {
  'name' => 'tls', 'projected' => { 'defaultMode' => 0o440, 'sources' => [
    { 'secret' => { 'name' => 'producer-tls', 'items' => %w[tls.crt tls.key].map { |key| { 'key' => key, 'path' => key } } } },
    { 'configMap' => { 'name' => 'producer-client-ca', 'items' => [{ 'key' => 'client-ca.crt', 'path' => 'client-ca.crt' }] } }
  ] }
}
mount = pod['containers'][0]['volumeMounts'].find { |entry| entry['name'] == 'tls' }
abort 'TLS must remain a read-only whole-volume mount' unless mount == {
  'name' => 'tls', 'mountPath' => '/var/run/producer-tls', 'readOnly' => true
}
abort 'The supplied client CA ConfigMap must remain external' if projected_resources.any? do |resource|
  resource['kind'] == 'ConfigMap' && resource.dig('metadata', 'name') == 'producer-client-ca'
end
['', '../producer-client-ca'].each do |name|
  _, _, status = helm('template', chart, values + ["image=#{digest}", "tls.clientCaConfigMap=#{name}"])
  abort 'Invalid client CA ConfigMap name must fail schema validation' if status.success?
end
role = resources.find { |resource| resource['kind'] == 'ClusterRole' }
rule = role['rules'].find { |entry| entry['resources'] == ['namespaces'] }
abort 'Namespace UID must be read through an exact GET' unless rule['resourceNames'] == ['kube-system'] && rule['verbs'] == ['get']
service = resources.find { |resource| resource['kind'] == 'Service' }
abort 'Service must remain private' unless service['spec']['type'] == 'ClusterIP'
policy = resources.find { |resource| resource['kind'] == 'NetworkPolicy' }
abort 'Ingress must default closed' unless policy['spec']['ingress'].empty?
_, _, status = helm('template', chart, values + ['image=example.invalid/producer:mutable'])
abort 'A mutable image must fail validation' if status.success?
hosting = %w[hosting.deployment=platform-console hosting.managementName=control hosting.ownershipConfigMap=existing-ownership
             hosting.observationsConfigMap=existing-catalog hosting.placementDeployments[0]=platform-console
             hosting.placementDeployments[1]=observed-workload]
output, errors, status = helm('template', chart, values + hosting + ["image=#{digest}"])
abort errors unless status.success?
resources = YAML.load_stream(output)
container = resources.find { |resource| resource['kind'] == 'Deployment' }.dig('spec', 'template', 'spec')
environment = container['containers'][0]['env'].to_h { |entry| entry.values_at('name', 'value') }
abort 'Hosting mode must preserve the named deployment and management reference' unless
  environment.values_at('OK_OBSERVER_HOSTING_DEPLOYMENT', 'OK_OBSERVER_MANAGEMENT_NAME') == %w[platform-console control]
abort 'Missing external provider catalogue mounts' unless
  container['volumes'].map { |volume| volume.dig('configMap', 'name') }.compact.sort == %w[existing-catalog existing-ownership]
abort 'Helm must not take over ownership of the supplied ConfigMaps' if resources.any? { |resource| resource['kind'] == 'ConfigMap' }
role = resources.find { |resource| resource['kind'] == 'Role' }
abort 'Hosting group must be able to read only its named deployment and placements' unless role['rules'] == [
  { 'apiGroups' => ['apps'], 'resources' => ['deployments'], 'resourceNames' => %w[platform-console observed-workload], 'verbs' => ['get'] }
]
_, _, status = helm('template', chart, values + hosting + ["image=#{digest}", 'hosting.managementName=example'])
abort 'Management and hosting cluster names must differ' if status.success?
output, errors, status = helm('template', chart, values + ["image=#{digest}", 'clusterRole=management'])
abort errors unless status.success?
resources = YAML.load_stream(output)
environment = resources.find { |resource| resource['kind'] == 'Deployment' }
  .dig('spec', 'template', 'spec', 'containers', 0, 'env').to_h { |entry| entry.values_at('name', 'value') }
abort 'A management cluster must be designated explicitly without a separate management identity' unless
  environment['OK_OBSERVER_HOSTING_ROLE'] == 'management' && !environment.key?('OK_OBSERVER_MANAGEMENT_NAME')
ownership = JSON.parse(resources.find { |resource| resource['kind'] == 'ConfigMap' }.dig('data', 'ownership.json'))
abort 'A management cluster owns only its hosting key' unless ownership == { 'tenants' => { 'hosting/example' => 'team' } }
_, _, status = helm('template', chart, values + ["image=#{digest}", 'clusterRole=management', 'hosting.managementName=control',
                                                 'hosting.deployment=platform-console', 'hosting.ownershipConfigMap=existing-ownership'])
abort 'A management cluster must not also name a separate management plane' if status.success?
_, _, status = helm('template', chart, values + ["image=#{digest}", 'clusterRole=infrastructure'])
abort 'clusterRole must be workload or management' if status.success?
output, errors, status = helm('template', chart, values + ["image=#{digest}", 'vmInventory.namespaces[0]=vm-lab', 'vmInventory.namespaces[1]=vm-prod'])
abort errors unless status.success?
resources = YAML.load_stream(output)
environment = resources.find { |resource| resource['kind'] == 'Deployment' }
  .dig('spec', 'template', 'spec', 'containers', 0, 'env').to_h { |entry| entry.values_at('name', 'value') }
abort 'VM inventory namespaces must reach the producer' unless environment['OK_OBSERVER_VM_INVENTORY_NAMESPACES'] == '["vm-lab","vm-prod"]'
vm_roles = resources.select { |resource| resource['kind'] == 'Role' && resource['metadata']['name'].end_with?('-vm-inventory') }
abort 'VM inventory needs one Role per configured namespace' unless vm_roles.map { |role| role['metadata']['namespace'] }.sort == %w[vm-lab vm-prod]
abort 'VM inventory RBAC must be namespaced and list-only' unless vm_roles.all? { |role| role['rules'].all? { |rule| rule['verbs'] == ['list'] } } &&
  resources.none? { |resource| resource['kind'] == 'ClusterRole' && resource['rules'].any? { |rule| Array(rule['apiGroups']).include?('kubevirt.io') } }
_, _, status = helm('template', chart, values + ["image=#{digest}"] + (0..15).map { |index| "vmInventory.namespaces[#{index}]=vm-#{index}" })
abort 'VM inventory supports sixteen namespaces' unless status.success?
_, _, status = helm('template', chart, values + ["image=#{digest}"] + (0..16).map { |index| "vmInventory.namespaces[#{index}]=vm-#{index}" })
abort 'VM inventory supports at most sixteen namespaces' if status.success?
output, = helm('template', chart, values + ["image=#{digest}"])
abort 'No VM inventory without configuration' if output.include?('vm-inventory') || output.include?('OK_OBSERVER_VM_INVENTORY_NAMESPACES')
outbound = values.reject { |value| value.start_with?('tls.clientIdentity=') } + ["image=#{digest}",
  'outbound.url=https://receiver.example.org:8443/api/cluster-connection/v0alpha1/observations']
output, errors, status = helm('template', chart, outbound)
abort errors unless status.success?
resources = YAML.load_stream(output)
abort 'Outbound mode must not expose a query Service' if resources.any? { |resource| resource['kind'] == 'Service' }
container = resources.find { |resource| resource['kind'] == 'Deployment' }.dig('spec', 'template', 'spec', 'containers', 0)
abort 'Outbound health probe must use the health-only HTTP listener' unless container.dig('readinessProbe', 'httpGet', 'scheme') == 'HTTP'
_, _, status = helm('template', chart, outbound + ['ingress.from[0].ipBlock.cidr=10.10.10.0/24'])
abort 'Outbound mode must not also allow inbound observations' if status.success?
output, errors, status = helm('template', chart, outbound + ['outbound.receiverAddress=192.0.2.10'])
abort errors unless status.success?
deployment = YAML.load_stream(output).find { |resource| resource['kind'] == 'Deployment' }
abort 'A private receiver address must resolve only the TLS hostname within the observer Pod' unless
  deployment.dig('spec', 'template', 'spec', 'hostAliases') == [{ 'ip' => '192.0.2.10', 'hostnames' => ['receiver.example.org'] }]
container = deployment.dig('spec', 'template', 'spec', 'containers', 0)
abort 'The outbound URL must retain the TLS hostname and port' unless container['env'].any? do |item|
  item['name'] == 'OK_OBSERVER_OUTBOUND_URL' && item['value'] == outbound.last.split('=', 2).last
end
_, _, status = helm('template', chart, outbound + ['outbound.receiverAddress=300.0.2.10'])
abort 'An invalid address must fail validation' if status.success?
uid = '12cfc127-de7a-4a40-a3a6-d4a96aaea7bd'
output, errors, status = helm('template', chart, values + ["image=#{digest}", "clusterApiLifecycle.ops.example=#{uid}"])
abort errors unless status.success?
resources = YAML.load_stream(output)
role = resources.find { |resource| resource['kind'] == 'Role' && resource.dig('metadata', 'namespace') == 'ops' }
abort 'Cluster API permissions must be exact namespace, resource name and GET' unless role['rules'] == [
  { 'apiGroups' => ['cluster.x-k8s.io'], 'resources' => ['clusters'], 'resourceNames' => ['example'], 'verbs' => ['get'] }
]
abort 'Pull installs may not change outbound egress' if resources.any? { |resource| resource['kind'] == 'CiliumNetworkPolicy' }
on_443 = outbound.map { |value| value.sub(':8443/', '/') }
output, errors, status = Open3.capture3('helm', 'template', 'observer', chart,
                                       *on_443.flat_map { |value| ['--set-string', value] },
                                       '--set-string', 'outbound.receiverAddress=192.168.10.2',
                                       '--set', 'outbound.ciliumReceiverEgress=true')
abort errors unless status.success?
policy = YAML.load_stream(output).find { |resource| resource['kind'] == 'CiliumNetworkPolicy' }
abort 'Cilium policy must bind the release Pod and its ServiceAccount to just the private receiver' unless policy['spec'] == {
  'endpointSelector' => { 'matchLabels' => { 'app.kubernetes.io/instance' => 'observer', 'io.cilium.k8s.policy.serviceaccount' => 'observer' } },
  'egress' => [{ 'toCIDR' => ['192.168.10.2/32'], 'toPorts' => [{ 'ports' => [{ 'port' => '443', 'protocol' => 'TCP' }] }] }]
}
_, _, status = Open3.capture3('helm', 'template', 'observer', chart, *outbound.flat_map { |value| ['--set-string', value] },
                              '--set-string', 'outbound.receiverAddress=192.168.10.2', '--set', 'outbound.ciliumReceiverEgress=true')
abort 'Cilium receiver egress must reject a different port' if status.success?
_, _, status = Open3.capture3('helm', 'template', 'observer', chart, *on_443.flat_map { |value| ['--set-string', value] },
                              '--set-string', 'outbound.receiverAddress=203.0.113.1', '--set', 'outbound.ciliumReceiverEgress=true')
abort 'Cilium receiver egress requires private IPv4' if status.success?
output, errors, status = helm('template', chart, values + ["image=#{digest}"])
abort errors unless status.success?
resources = YAML.load_stream(output)
inventory_role = resources.find { |resource| resource['kind'] == 'ClusterRole' && resource.dig('metadata', 'name').end_with?('-resource-inventory') }
abort 'The default resource inventory ClusterRole must render without extra values' unless inventory_role
granted = inventory_role['rules'].flat_map { |rule| rule['apiGroups'].product(rule['resources']) }.sort
expected = [['', 'events'], ['', 'namespaces'], ['', 'nodes'], ['', 'persistentvolumeclaims'], ['', 'persistentvolumes'], ['', 'pods'],
            ['', 'serviceaccounts'], ['', 'services'],
            ['apps', 'daemonsets'], ['apps', 'deployments'], ['apps', 'replicasets'], ['apps', 'statefulsets'],
            ['autoscaling', 'horizontalpodautoscalers'], ['batch', 'cronjobs'], ['batch', 'jobs'],
            ['networking.k8s.io', 'ingresses'], ['networking.k8s.io', 'networkpolicies'], ['policy', 'poddisruptionbudgets'],
            ['storage.k8s.io', 'storageclasses']].sort
abort 'The resource inventory ClusterRole must grant exactly the nineteen kinds' unless granted.length == 19 && granted == expected
abort 'The resource inventory ClusterRole must not use resourceNames or nonResourceURLs' if inventory_role['rules'].any? { |rule| rule.key?('resourceNames') || rule.key?('nonResourceURLs') }
list_only = %w[persistentvolumes serviceaccounts ingresses networkpolicies horizontalpodautoscalers poddisruptionbudgets storageclasses]
verbs = inventory_role['rules'].flat_map { |rule| rule['resources'].map { |resource| [resource, rule['verbs']] } }.to_h
abort 'The seven kinds added in 0.9.0 must be list-only (the collector never gets single objects)' unless list_only.all? { |resource| verbs[resource] == ['list'] }
abort 'The original twelve inventory kinds keep exactly get/list' unless (verbs.keys - list_only).all? { |resource| verbs[resource] == %w[get list] }
binding = resources.find { |resource| resource['kind'] == 'ClusterRoleBinding' && resource.dig('roleRef', 'name') == inventory_role.dig('metadata', 'name') }
abort 'The resource inventory ClusterRole must bind only the Producer ServiceAccount' unless binding && binding['subjects'].length == 1 &&
  binding['subjects'][0]['kind'] == 'ServiceAccount'
environment = producer_pod(resources)['containers'][0]['env'].to_h { |entry| entry.values_at('name', 'value') }
abort 'The producer must enable the resource inventory by default' unless environment['OK_OBSERVER_RESOURCE_INVENTORY'] == 'true'
roles = resources.select { |resource| %w[Role ClusterRole].include?(resource['kind']) }
abort 'No role may grant Secrets or ConfigMaps' if roles.any? { |role| role['rules'].any? { |rule| (Array(rule['resources']) & %w[secrets configmaps *]).any? || Array(rule['apiGroups']).include?('*') } }
abort 'No role may grant watch or write verbs' if roles.any? { |role| role['rules'].any? { |rule| (Array(rule['verbs']) - %w[get list]).any? } }
output, errors, status = Open3.capture3('helm', 'template', chart, *(values + ["image=#{digest}"]).flat_map { |value| ['--set-string', value] },
                                        '--set', 'resourceInventory.enabled=false')
abort errors unless status.success?
abort 'resourceInventory.enabled=false must remove the inventory RBAC and setting' if output.include?('resource-inventory') ||
  output.include?('OK_OBSERVER_RESOURCE_INVENTORY')
# Local per-installation identity (Console chart dependency): dns:<name>.svc, fixed resource names, SPIFFE unchanged.
local_values = values.map { |value| value.start_with?('tls.clientIdentity=') ? 'tls.clientIdentity=dns:ok-console.local.svc' : value }
output, errors, status = helm('template', chart, local_values + ["image=#{digest}", 'nameOverride=ok-console-observer'])
abort "local identity must render: #{errors}" unless status.success?
resources = YAML.load_stream(output).compact
env = producer_pod(resources)['containers'][0]['env'].to_h { |item| [item['name'], item['value']] }
abort 'local identity must reach the Producer unchanged' unless env['OK_OBSERVER_TLS_CLIENT_IDENTITY'] == 'dns:ok-console.local.svc'
abort 'nameOverride must name every namespaced resource' unless resources.reject { |r| r['kind'].start_with?('Cluster') }.all? { |r| r.dig('metadata', 'name').start_with?('ok-console-observer') }
%w[dns:console.example.com dns:Console.ns.svc dns: https://console.ns.svc].each do |identity|
  bad = values.map { |value| value.start_with?('tls.clientIdentity=') ? "tls.clientIdentity=#{identity}" : value }
  _, _, status = helm('template', chart, bad + ["image=#{digest}"])
  abort "client identity #{identity} must be rejected" if status.success?
end
puts 'Producer Helm contract and safe defaults verified'

_, errors, status = helm('template', chart, values + ["image=#{digest}",
  'workloadInventory.demo-apps[0]=app', 'diagnosticServices.other-ns[0]=api'])
abort 'Diagnostic Service roles must fail for namespaces outside workload inventory' if status.success? ||
  !errors.include?('diagnosticServices requires an opted-in workload inventory namespace')

# rbac.create / rbac.ownerManifest (chart 0.9.1): owner-provisioned RBAC for restricted deployers.
rbac_values = values + ["image=#{digest}", 'workloadInventory.default[0]=app', 'workloadInventory.apps[0]=web',
  'diagnosticServices.apps[0]=api', 'vmInventory.namespaces[0]=vm-lab', 'vmInventory.namespaces[1]=default',
  'clusterApiLifecycle.ops.edge=11111111-1111-1111-1111-111111111111']
def rbac_render(chart, values, extra)
  output, errors, status = Open3.capture3('helm', 'template', 'obs', chart, '-n', 'default',
    *values.flat_map { |value| ['--set-string', value] }, *extra.flat_map { |value| ['--set', value] })
  abort errors unless status.success?
  YAML.load_stream(output).compact
end
def key(resource)
  [resource['kind'], resource.dig('metadata', 'namespace').to_s, resource.dig('metadata', 'name')]
end
def without_marker(resource)
  copy = Marshal.load(Marshal.dump(resource))
  copy['metadata'].delete('annotations') if copy['kind'] == 'ServiceAccount'
  copy
end
full = rbac_render(chart, rbac_values, [])
external = rbac_render(chart, rbac_values, ['rbac.create=false'])
owner = rbac_render(chart, rbac_values, ['rbac.create=false', 'rbac.ownerManifest=true']).select { |r| r['kind'].match?(/Role/) }
outside = ->(r) { r['kind'].start_with?('Cluster') || (r['kind'].match?(/Role/) && r.dig('metadata', 'namespace') != 'default') }
abort 'Default must keep chart-owned cluster RBAC' unless full.any? { |r| r['kind'] == 'ClusterRole' }
abort 'rbac.create=false must render nothing cluster-scoped or outside the release namespace' if external.any?(&outside)
abort 'rbac.create=false must keep the local Role and same-namespace grants' unless
  external.select { |r| r['kind'] == 'Role' }.map { |r| r.dig('metadata', 'name') }.sort == %w[obs default-obs-observer-inventory default-obs-observer-vm-inventory].sort
abort 'rbac.create=false must change nothing but RBAC and the marker' unless
  external.reject(&outside).map { |r| without_marker(r) } == full.reject(&outside).map { |r| without_marker(r) }
abort 'Owner manifest must be exactly the omitted objects' unless owner.map { |r| key(r) }.sort == full.select(&outside).map { |r| key(r) }.sort &&
  owner.sort_by { |r| key(r) } == full.select(&outside).sort_by { |r| key(r) }
sa = ->(rs) { rs.find { |r| r['kind'] == 'ServiceAccount' }.dig('metadata', 'annotations', 'openkubes.io/rbac') }
abort 'ServiceAccount must record the RBAC mode' unless sa.(full) == 'chart' && sa.(external) == 'external'
_, errors, status = Open3.capture3('helm', 'template', 'obs', chart, *rbac_values.flat_map { |v| ['--set-string', v] }, '--set', 'rbac.ownerManifest=true')
abort 'ownerManifest must require rbac.create=false' if status.success? || !errors.include?('requires rbac.create=false')
_, _, status = Open3.capture3('helm', 'template', 'obs', chart, *rbac_values.flat_map { |v| ['--set-string', v] }, '--set', 'rbac.adopt=true')
abort 'Unknown rbac keys must be rejected' if status.success?
puts 'Producer RBAC ownership modes verified'

# The settings checksum ignores rbac (no Observer restart from the ownership mode) and stays equal to chart 0.9.0.
pod_hash = ->(rs) { rs.find { |r| r['kind'] == 'Deployment' }.dig('spec', 'template', 'metadata', 'annotations', 'openkubes.io/settings') }
abort 'rbac must not roll the observer' unless pod_hash.(full) == pod_hash.(external)
puts 'Producer settings checksum independent of RBAC mode'

# rbac.ownerManifest is render-only (Codex A finding): an upgrade must be refused, so a release can never drop its
# local Role/RoleBinding or take ownership of the owner-provisioned grants.
_, errors, status = Open3.capture3('helm', 'template', 'obs', chart, '-n', 'default', '--is-upgrade',
  *rbac_values.flat_map { |v| ['--set-string', v] }, '--set', 'rbac.create=false', '--set', 'rbac.ownerManifest=true')
abort 'ownerManifest must be refused on upgrade' if status.success? || !errors.include?('never install or upgrade with it')
upgraded = Open3.capture3('helm', 'template', 'obs', chart, '-n', 'default', '--is-upgrade',
  *rbac_values.flat_map { |v| ['--set-string', v] }, '--set', 'rbac.create=false')
abort upgraded[1] unless upgraded[2].success?
kept = YAML.load_stream(upgraded[0]).compact.select { |r| r['kind'].match?(/Role/) && r.dig('metadata', 'namespace') == 'default' }
abort 'An external-mode upgrade must keep every local grant' unless kept.map { |r| key(r) }.sort == external.select { |r| r['kind'].match?(/Role/) }.map { |r| key(r) }.sort && !kept.empty?
puts 'Owner manifest render-only; external upgrades keep local grants'

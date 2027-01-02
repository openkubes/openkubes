require 'open3'
require 'yaml'
require 'json'
require 'socket'
require 'timeout'
require 'tmpdir'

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
# Optional usage (chart 0.10.0): off by default; on, it adds exactly one list-only Metrics API role and nothing else.
abort 'Resource usage must be off by default' if resources.any? { |r| r.dig('metadata', 'name').to_s.end_with?('-resource-usage') } ||
  environment.key?('OK_OBSERVER_RESOURCE_USAGE') || roles.any? { |r| r['rules'].any? { |rule| Array(rule['apiGroups']).include?('metrics.k8s.io') } }
with_usage = lambda do |*settings|
  Open3.capture3('helm', 'template', chart, *(values + ["image=#{digest}"]).flat_map { |value| ['--set-string', value] },
                 *settings.flat_map { |value| ['--set', value] })
end
output, errors, status = with_usage.call('resourceInventory.usage=true')
abort errors unless status.success?
usage_resources = YAML.load_stream(output)
usage_role, usage_binding = %w[ClusterRole ClusterRoleBinding].map do |kind|
  usage_resources.find { |r| r['kind'] == kind && r.dig('metadata', 'name').end_with?('-resource-usage') }
end
abort 'Resource usage must grant exactly list on Metrics API nodes and pods' unless usage_role && usage_role['rules'] == [
  { 'apiGroups' => ['metrics.k8s.io'], 'resources' => %w[nodes pods], 'verbs' => ['list'] }
]
abort 'The usage ClusterRole must bind only the Producer ServiceAccount' unless usage_binding &&
  usage_binding['roleRef'] == { 'apiGroup' => 'rbac.authorization.k8s.io', 'kind' => 'ClusterRole', 'name' => usage_role.dig('metadata', 'name') } &&
  usage_binding['subjects'] == binding['subjects']
rbac = ->(list) { list.select { |r| r['kind'].match?(/Role/) } }
abort 'Resource usage must change no other permission' unless rbac.call(usage_resources) - [usage_role, usage_binding] == rbac.call(resources)
usage_environment = producer_pod(usage_resources)['containers'][0]['env'].to_h { |entry| entry.values_at('name', 'value') }
abort 'Resource usage must reach the producer as its only new setting' unless
  usage_environment == environment.merge('OK_OBSERVER_RESOURCE_USAGE' => 'true')
output, errors, status = with_usage.call('resourceInventory.usage=null')
abort errors unless status.success?
abort 'An unset usage flag must stay off' if output.include?('resource-usage') || output.include?('OK_OBSERVER_RESOURCE_USAGE')
output, errors, status = with_usage.call('resourceInventory.enabled=false', 'resourceInventory.usage=true')
abort errors unless status.success?
abort 'Resource usage needs the resource inventory' if output.include?('resource-usage') || output.include?('OK_OBSERVER_RESOURCE_USAGE')
_, _, status = with_usage.call('resourceInventory.usage=maybe')
abort 'resourceInventory.usage must be a boolean' if status.success?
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
owner = rbac_render(chart, rbac_values, ['rbac.create=false', 'rbac.ownerManifest=true'])
outside = ->(r) { r['kind'].start_with?('Cluster') || (r['kind'].match?(/Role/) && r.dig('metadata', 'namespace') != 'default') }
abort 'Default must keep chart-owned cluster RBAC' unless full.any? { |r| r['kind'] == 'ClusterRole' }
abort 'rbac.create=false must render nothing cluster-scoped or outside the release namespace' if external.any?(&outside)
abort 'rbac.create=false must keep the local Role and same-namespace grants' unless
  external.select { |r| r['kind'] == 'Role' }.map { |r| r.dig('metadata', 'name') }.sort == %w[obs default-obs-observer-inventory default-obs-observer-vm-inventory].sort
abort 'rbac.create=false must change nothing but RBAC and the marker' unless
  external.reject(&outside).map { |r| without_marker(r) } == full.reject(&outside).map { |r| without_marker(r) }
abort 'Owner manifest must be exactly the omitted objects' unless owner.map { |r| key(r) }.sort == full.select(&outside).map { |r| key(r) }.sort &&
  owner.sort_by { |r| key(r) } == full.select(&outside).sort_by { |r| key(r) }
# The optional usage role (chart 0.10.0) is cluster-scoped: it belongs to the owner too.
usage_on = [[], ['rbac.create=false'], ['rbac.create=false', 'rbac.ownerManifest=true']].map do |mode|
  rbac_render(chart, rbac_values, ['resourceInventory.usage=true', *mode]).select { |r| r['kind'].match?(/Role/) }
end
abort 'Usage RBAC must move to the owner manifest with rbac.create=false' unless
  usage_on[0].count { |r| r.dig('metadata', 'name').end_with?('-resource-usage') } == 2 && usage_on[1].none?(&outside) &&
  usage_on[2].sort_by { |r| key(r) } == usage_on[0].select(&outside).sort_by { |r| key(r) }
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
puts 'Owner manifest render-only'

# An upgrade to rbac.create=false needs proof from the cluster that the release never owned the omitted grants. This API
# serves only discovery and one ServiceAccount, so the lookup runs as it does in a real `helm upgrade`.
kinds = {'v1' => %w[ServiceAccount ConfigMap Service], 'apps/v1' => %w[Deployment], 'networking.k8s.io/v1' => %w[NetworkPolicy],
  'rbac.authorization.k8s.io/v1' => %w[Role RoleBinding ClusterRole ClusterRoleBinding]}
plural = ->(kind) { kind.sub(/y\z/, 'ie').downcase + 's' }
account, denied, labels = nil, false, {'app.kubernetes.io/managed-by' => 'Helm'}
api = TCPServer.new('127.0.0.1', 0)
Thread.new do
  loop do
    Thread.new(api.accept) do |socket|
      path = socket.gets.to_s.split[1].to_s.split('?').first
      nil while (line = socket.gets) && line != "\r\n"
      status, body = 200, case path
        when '/version' then {major: '1', minor: '34', gitVersion: 'v1.34.0'}
        when '/api' then {kind: 'APIVersions', versions: ['v1']}
        when '/apis' then {kind: 'APIGroupList', apiVersion: 'v1', groups: kinds.keys.drop(1).map { |gv|
          version = {groupVersion: gv, version: 'v1'}
          {name: gv.split('/').first, versions: [version], preferredVersion: version} }}
        when %r{\A/apis?/(.+)\z}
          if kinds.key?($1)
            {kind: 'APIResourceList', apiVersion: 'v1', groupVersion: $1, resources: kinds[$1].map { |kind|
              {name: plural.(kind), singularName: '', namespaced: !kind.start_with?('Cluster'), kind: kind, verbs: %w[get list]} }}
          elsif $1 == 'v1/namespaces/default/serviceaccounts/obs' && !denied then account
          elsif $1 == 'v1/namespaces/default/serviceaccounts' && !denied
            {kind: 'ServiceAccountList', apiVersion: 'v1', metadata: {}, items: []}
          end
        end
      if body.nil?
        status = denied && path.include?('/serviceaccounts') ? 403 : 404
        body = {kind: 'Status', apiVersion: 'v1', status: 'Failure', code: status, reason: status == 403 ? 'Forbidden' : 'NotFound',
          message: status == 403 ? 'serviceaccounts "obs" is forbidden' : 'not found'}
      end
      body = JSON.generate(body)
      socket.write "HTTP/1.1 #{status} X\r\nContent-Type: application/json\r\nContent-Length: #{body.bytesize}\r\nConnection: close\r\n\r\n#{body}"
      socket.close
    end
  end
end
connected = lambda do |marks, *extra|
  account = marks && {apiVersion: 'v1', kind: 'ServiceAccount', metadata: {name: 'obs', namespace: 'default', annotations: marks, labels: labels}}
  Dir.mktmpdir do |home|
    File.write(config = File.join(home, 'config'), JSON.generate(apiVersion: 'v1', kind: 'Config', 'current-context': 'test',
      clusters: [{name: 'test', cluster: {server: "http://127.0.0.1:#{api.addr[1]}"}}], users: [{name: 'test', user: {}}],
      contexts: [{name: 'test', context: {cluster: 'test', user: 'test'}}]))
    Timeout.timeout(60) { Open3.capture3({'KUBECONFIG' => config, 'HOME' => home}, 'helm', 'template', 'obs', chart, '-n', 'default', '--dry-run=server',
      '--disable-openapi-validation', *rbac_values.flat_map { |v| ['--set-string', v] }, *extra) }
  end
end
marks = lambda do |mode, release = 'obs', namespace = 'default'|
  {'openkubes.io/rbac' => mode, 'meta.helm.sh/release-name' => release, 'meta.helm.sh/release-namespace' => namespace}.compact
end
handover, upgrade, refusal = %w[--set rbac.create=false], ['--is-upgrade'], 'rbac.create=false is refused'
rename = %w[--set nameOverride=obs-new]
{'a chart-owned release' => [marks.('chart')], 'an unmarked release (chart 0.9.0)' => [marks.(nil)], 'a missing ServiceAccount' => [nil],
  'an unannotated ServiceAccount' => [{}], 'an unknown marker' => [marks.('other')], "another release's ServiceAccount" => [marks.('external', 'x')],
  'a release of the same name from another namespace' => [marks.('external', 'obs', 'x')],
  'a renamed chart-owned release' => [marks.('chart'), *rename], 'a renamed external release' => [marks.('external'), *rename]
}.each do |label, (state, *extra)|
  output, errors, status = connected.(state, *handover, *upgrade, *extra)
  abort "#{label} must not hand over its RBAC in an upgrade: #{errors}" if status.success? || !errors.include?(refusal) || !output.empty?
end
output, errors, status = connected.(marks.('external'), *handover, *upgrade)
abort errors unless status.success?
abort 'An upgrade of an external release must render what an external install renders' unless YAML.load_stream(output).compact == external
{'first external install' => [nil, *handover], 'chart-owned upgrade' => [marks.('chart'), *upgrade],
  'unmarked chart-owned upgrade' => [marks.(nil), *upgrade]}.each do |label, arguments|
  _, errors, status = connected.(*arguments)
  abort "#{label} must work: #{errors}" unless status.success?
end
_, errors, status = connected.(marks.('chart'), *handover)
abort 'A chart-owned ServiceAccount must be refused outside upgrades too' if status.success? || !errors.include?(refusal)
labels = {}
_, errors, status = connected.(marks.('external'), *handover, *upgrade)
abort 'A ServiceAccount that Helm does not manage is no proof' if status.success? || !errors.include?(refusal)
labels = {'app.kubernetes.io/managed-by' => 'Helm'}
owner_mode = [*handover, '--set', 'rbac.ownerManifest=true']
_, errors, status = connected.(nil, *owner_mode)
abort 'ownerManifest must be refused on a cluster, also in an empty namespace' if status.success? || !errors.include?('never install or upgrade with it')
denied = true
_, errors, status = connected.(nil, *owner_mode)
abort "ownerManifest must stop when the cluster denies the check: #{errors}" if status.success? || !errors.match?(/forbidden/i)
_, errors, status = connected.(marks.('external'), *handover, *upgrade)
abort "A denied read must stop the upgrade: #{errors}" if status.success? || errors.include?(refusal) || !errors.match?(/forbidden/i)
puts 'RBAC handover refused without proof from the cluster'

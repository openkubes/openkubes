require 'open3'
require 'yaml'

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
role = resources.find { |resource| resource['kind'] == 'ClusterRole' }
rule = role['rules'].find { |entry| entry['resources'] == ['namespaces'] }
abort 'Namespace UID must be read through an exact GET' unless rule['resourceNames'] == ['kube-system'] && rule['verbs'] == ['get']
service = resources.find { |resource| resource['kind'] == 'Service' }
abort 'Service must remain private' unless service['spec']['type'] == 'ClusterIP'
policy = resources.find { |resource| resource['kind'] == 'NetworkPolicy' }
abort 'Ingress must default closed' unless policy['spec']['ingress'].empty?
_, _, status = helm('template', chart, values + ['image=example.invalid/producer:mutable'])
abort 'A mutable image must fail validation' if status.success?
puts 'Producer Helm contract and safe defaults verified'

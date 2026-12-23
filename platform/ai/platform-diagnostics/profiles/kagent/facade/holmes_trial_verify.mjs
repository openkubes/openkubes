// Use the pinned Console Reasoning Core without exporting its private source.
import { pathToFileURL } from 'node:url'

const { verifyInvestigation } = await import(pathToFileURL(process.argv[2]))
const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const { target, evidence, decision, source } = JSON.parse(Buffer.concat(chunks).toString('utf8'))
if (!["wp02-recorded-fixture", "wp04b-live-synthetic"].includes(source)) process.exit(2)
const base = [target.cluster, target.namespace, target.workload].map(encodeURIComponent)
const expected = `k8s://${base[0]}/namespaces/${base[1]}/workloads/${base[2]}/`
const byField = new Map()
for (const item of evidence) {
  for (const field of Object.keys(item.data)) {
    if (byField.has(field)) process.exit(2)
    byField.set(field, item.id)
  }
}
const gates = {
  healthy: {
    supporting: [['window_covered', true], ['ready_replicas', null], ['waiting_reason', 'Running']],
    counter: [['restart_count', 1, 'gte']],
  },
  crash_loop: {
    supporting: [['window_covered', true], ['waiting_reason', 'CrashLoopBackOff'], ['exit_code', 42], ['restart_count', 1, 'gte']],
    counter: [['ready_replicas', 1, 'gte']],
  },
  image_pull: {
    supporting: [['window_covered', true], ['waiting_reason', 'ImagePullBackOff'], ['registry_connection_refused', true]],
    counter: [['ready_replicas', 1, 'gte']],
  },
  selector_mismatch: {
    supporting: source === 'wp04b-live-synthetic' ? [['window_covered', true], ['endpoints', 0]]
      : [['window_covered', true], ['matching_pods', 0], ['endpoints', 0]],
    counter: [['endpoints', 1, 'gte']],
  },
}
const rules = Object.hasOwn(gates, decision) ? gates[decision] : null
const ids = (terms) => [...new Set(terms.map(([field]) => byField.get(field)).filter(Boolean))]
const verify = (terms) => verifyInvestigation({
  target,
  evidence,
  analysis: {
    hypotheses: [{
      id: 'candidate', statement: 'WP02 typed observation checks', evidenceRefs: ids(terms),
      claims: terms.map(([field, value, op = 'equals'], index) => ({
        id: `fact-${index}`, statement: field, factRef: `${byField.get(field) ?? 'missing'}#/${field}`,
        assertion: { kind: 'fixtureObservation', op, value },
      })),
    }],
    recommendations: [],
  },
}, { bindEvidenceTarget: (_, item) => item.source === source && item.uri === expected + item.type })
const integrity = verify([])
if (integrity.verification.basis !== 'established') process.exit(2)
let result = null
if (rules) {
  const desired = evidence.find((item) => item.id === byField.get('desired_replicas'))?.data.desired_replicas
  const supporting = rules.supporting.map(([field, value, op]) => [field, value ?? desired, op])
  const completed = decision !== 'healthy' || (Number.isInteger(desired) && desired > 0)
  const support = verify(supporting).hypotheses[0].claims
  const counter = verify(rules.counter).hypotheses[0].claims
  if (completed && support.every(({ status }) => status === 'supported')
    && counter.every(({ status }) => status === 'supported' || status === 'contradicted')) {
    const supportIds = ids(supporting)
    const counterIds = ids(rules.counter.filter((_, index) => counter[index].status === 'supported'))
    if (!counterIds.some((id) => supportIds.includes(id))) result = [decision, supportIds, counterIds]
  }
}
process.stdout.write(JSON.stringify(result))

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

function loadConsole() {
  class Element {
    children = [];
    textContent = '';
    value = '';
    dataset = {};
    classList = {add() {}, remove() {}, toggle() {}};
    append(...children) { this.children.push(...children); }
    replaceChildren(...children) { this.children = children; }
    showModal() { this.open = true; }
    querySelectorAll() { return []; }
    removeAttribute(name) { delete this[name]; }
  }
  const elements = new Map();
  const element = id => {
    if (!elements.has(id)) elements.set(id, new Element());
    return elements.get(id);
  };
  const context = vm.createContext({
    document: {getElementById: element, createElement: () => new Element()},
    window: {addEventListener() {}},
    location: {hash: '', pathname: '/'},
    history: {replaceState() {}},
    fetch: () => Promise.reject(new Error('No browser session in this test')),
    setInterval() {},
    URLSearchParams
  });
  const source = fs.readFileSync(path.join(__dirname, '../executor/operatorui/web/app.js'), 'utf8');
  vm.runInContext(source, context);
  return {context, element};
}

const proposal = {
  id: 'review-id', digest: 'exact-digest', status: 'PENDING',
  created_at: '2026-12-07T10:00:00Z', expires_at: '2100-12-07T10:10:00Z',
  change: {action: 'set_deployment_replicas', namespace: 'kagent-lab', name: 'healthy', replicas: 2},
  before: {value: 1}, patch: [{op: 'replace', path: '/spec/replicas', value: 2}]
};

const snapshot = {
  hitl: {proposals: {[proposal.id]: proposal}, grants: {}, events: []},
  healthy: {desired: 1, ready: 1}, ingress: {backend: 'healthy'},
  witness: {identity: 'verifier', observed: {
    deployment_desired_replicas: 2, deployment_uid: 'owner-uid',
    spec_digest: 'spec-digest', pdb_digest: 'pdb-digest', desired_healthy: 1,
    pods: [
      {name: 'healthy-peer', ready: true, phase: 'Running'},
      {name: 'faulty-pod', ready: false, phase: 'Running', fault_exit_23: true}
    ]
  }},
  repair: {mandates: {}, operations: {}}, active_jobs: [], cron: {suspended: true}
};

function renderSnapshot(ui, state) {
  ui.context.fixture = state;
  vm.runInContext('state=fixture; render()', ui.context);
}

function findButton(card, label) {
  return card.children.find(child => child.textContent === label);
}

test('selected deployment and replica count are submitted as one exact scale request', async () => {
  const ui = loadConsole();
  const view = structuredClone(snapshot);
  view.scale_targets = [{name:'healthy',desired:1,ready:1},{name:'my-workload',desired:2,ready:2}];
  renderSnapshot(ui, view);
  ui.element('scale-target').value = 'my-workload';
  ui.element('scale-target').onchange();
  ui.element('scale-value').value = '4';
  renderSnapshot(ui, structuredClone(view));
  assert.equal(ui.element('scale-value').value, '4');
  assert.match(ui.element('healthy-state').textContent, /my-workload.*desired 2/);
  const calls = [];
  ui.context.recordDecision = command => { calls.push(JSON.parse(JSON.stringify(command))); };
  vm.runInContext('action = async command => recordDecision(command)', ui.context);
  ui.element('prepare-scale').onclick();
  assert.deepEqual(calls, [{action:'baseline_scale',deployment:'my-workload',replicas:4}]);
});

test('HITL shows the exact change and one click sends one bound decision', async () => {
  const ui = loadConsole();
  const view = structuredClone(snapshot);
  view.hitl_demo = {task_state: 'input-required', pending: proposal};
  renderSnapshot(ui, view);
  const card = ui.element('proposals').children[0];
  assert.match(card.children.map(child => child.textContent).join(' '), /Scale Deployment kagent-lab\/healthy.*1 → 2/);
  const disclosure = card.children.find(part => part.children[0]?.textContent === 'Change details');
  const audit = disclosure.children.at(-1);
  const diff = card.children.find(part => part.children[0]?.textContent === 'YAML field diff');
  assert.match(diff.children[1].children.map(part => part.textContent).join(''), /− spec.replicas: 1.*\n\+ spec.replicas: 2/);
  assert.match(disclosure.children[1].textContent, /Deployment replica count/);
  assert.equal(audit.children[0].textContent, 'Raw audit data');
  const details = JSON.parse(audit.children[1].textContent);
  assert.deepEqual(details.patch, proposal.patch);
  assert.equal(details.digest, proposal.digest);

  const calls = [];
  ui.context.recordDecision = command => { calls.push(JSON.parse(JSON.stringify(command))); };
  vm.runInContext('action = async command => recordDecision(command)', ui.context);
  const buttons = card.children.find(child => findButton(child, 'Approve change'));
  await findButton(buttons, 'Approve change').onclick();
  await findButton(buttons, 'Reject change').onclick();
  assert.deepEqual(calls, [
    {action: 'approve', proposal_id: proposal.id, digest: proposal.digest},
    {action: 'reject', proposal_id: proposal.id, digest: proposal.digest, reason: 'Rejected by the operator in the local console.'}
  ]);
});

test('refresh keeps proposal details open and a new proposal starts collapsed', () => {
  const ui = loadConsole();
  const view = structuredClone(snapshot);
  view.hitl_demo = {task_state:'input-required',pending:structuredClone(proposal)};
  renderSnapshot(ui, view);
  const card = ui.element('proposals').children[0];
  const disclosure = card.children.find(part => part.children[0]?.textContent === 'Change details');
  disclosure.open = true;
  disclosure.children.at(-1).open = true;
  renderSnapshot(ui, structuredClone(view));
  assert.equal(ui.element('proposals').children[0], card);
  view.hitl_demo.pending.id = 'new-proposal';
  renderSnapshot(ui, view);
  assert.ok(!ui.element('proposals').children[0].children.find(part => part.children[0]?.textContent === 'Change details').open);
});

test('local connection consumes the fragment once and reconnects from the bare URL', async () => {
  const {context, element} = loadConsole();
  await new Promise(resolve => setImmediate(resolve));
  const calls = [];
  context.location.hash = '#connect=local-key';
  context.history.replaceState = (_state, _unused, url) => {
    assert.equal(url, '/');
    context.location.hash = '';
  };
  context.fetch = async (endpoint, {body}) => {
    calls.push([endpoint, body]);
    if (endpoint === '/api/session') return {ok: false, status: 401, json: async () => ({})};
    const data = endpoint === '/api/state' ? snapshot : endpoint === '/api/operations' ? {workloads:[],incidents:[]} :
      {csrf: 'session-csrf', native_origin: 'http://localhost:40821', expires_at: '2100-01-01T00:00:00Z'};
    return {ok: true, json: async () => data};
  };
  await vm.runInContext('connect()', context);
  assert.equal(context.location.hash, '');
  assert.equal(element('workspace').hidden, false);
  assert.deepEqual(calls.splice(0), [
    ['/api/connect', '{"key":"local-key"}'], ['/api/operations', undefined], ['/api/state', undefined]
  ]);
  await vm.runInContext('connect()', context);
  assert.equal(element('workspace').hidden, false);
  assert.deepEqual(calls, [
    ['/api/session', undefined], ['/api/connect', '{}'], ['/api/operations', undefined], ['/api/state', undefined]
  ]);
});

test('an unrelated ledger proposal cannot be approved from the managed UI', () => {
  const ui = loadConsole();
  const view = structuredClone(snapshot);
  view.hitl_demo = {task_state: 'input-required', pending: null};
  renderSnapshot(ui, view);
  const card = ui.element('proposals').children[0];
  assert.match(card.children[0].textContent, /No matching proposal/);
  assert.equal(findButton(card, 'Approve change'), undefined);
});

test('a nested kagent lookup error is readable and has no approval button', () => {
  const ui = loadConsole();
  const view = structuredClone(snapshot);
  view.hitl_demo = {task_state:'completed', report:JSON.stringify({
    final_report:JSON.stringify({error:'Kubernetes API status 404'})
  })};
  renderSnapshot(ui, view);
  const card = ui.element('proposals').children[0];
  assert.match(card.children[0].textContent, /Not Found.*prepare a new proposal/);
  assert.doesNotMatch(card.children[0].textContent, /final_report/);
  assert.equal(findButton(card, 'Approve change'), undefined);
});

test('HOTL describes the condition, replacement and selected limits from the UI', () => {
  const ui = loadConsole();
  renderSnapshot(ui, snapshot);
  ui.element('ttl').value = '600';
  ui.element('uses').value = '2';
  ui.element('grant').onclick();
  const descriptions = ui.element('review-facts').children.map(child => child.textContent).join(' ');
  assert.match(descriptions, /kagent-lab\/repair-once.*creates a replacement.*one Pod is unhealthy.*other Pod is Ready/);
  assert.match(descriptions, /1 \/ 2 Ready.*faulty-pod.*10 minutes.*2 maximum uses.*60 seconds/);
  assert.equal(ui.element('review-technical').open, false);
  assert.equal(JSON.parse(ui.element('review-data').textContent).owner_uid, 'owner-uid');
});

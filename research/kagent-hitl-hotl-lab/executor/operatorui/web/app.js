'use strict';
const $=id=>document.getElementById(id);
let csrf='',nativeOrigin='',state=null,ops=null,busy=false,refreshRequest=null,reviewAction=null,events=null;
const notice=(text,error=false)=>{$('notice').textContent=text;$('notice').className='notice'+(error?' error':'');$('notice').hidden=!text;};
const node=(tag,text,className)=>{const n=document.createElement(tag);if(text!==undefined)n.textContent=text;if(className)n.className=className;return n;};
const fmt=v=>v?new Date(v).toLocaleString():'—';
function frame(name,session=''){
 const hitl=name==='lab-hitl', hotl=name==='lab-hotl', overview=name==='lab-operations';
 $('operations-overview').hidden=!overview;
 $('workspace').classList.toggle('single-pane',!hotl);
 $('hitl-controls').hidden=!hitl;
 $('hotl-controls').hidden=!hotl;
 $('latest').hidden=!hotl;
 $('native').hidden=hitl||overview;
 if(hitl||overview)$('native').removeAttribute('src');
 else $('native').src=nativeOrigin+'/agents/kagent/'+name+'/chat'+(session?'/'+encodeURIComponent(session):'');
 for(const tab of ['operations','hitl','hotl','inspector'])$('tab-'+tab).classList.toggle('selected',name==='lab-'+tab);
}
async function request(path,method='GET',body){const h={};if(csrf)h['X-Operator-CSRF']=csrf;if(method==='POST')h['Content-Type']='application/json';const r=await fetch(path,{method,headers:h,credentials:'same-origin',body:body===undefined?undefined:JSON.stringify(body)});const result=await r.json();if(!r.ok){if(r.status===401)lock();throw new Error(result.error||'Request not confirmed');}return result;}
function lock(){events?.close();events=null;resetReconciliation();$('reconciliation-receipt').hidden=true;$('inspection-result').replaceChildren();csrf='';$('workspace').hidden=true;$('locked').hidden=false;$('connection').textContent='Locked';$('connection').className='badge';$('refresh').disabled=true;$('native').removeAttribute('src');}
async function connected(s){csrf=s.csrf;nativeOrigin=s.native_origin;$('locked').hidden=true;$('workspace').hidden=false;$('connection').textContent='Human operator · expires '+new Date(s.expires_at).toLocaleTimeString();$('connection').className='badge good';$('refresh').disabled=false;frame('lab-operations');await refresh();if(csrf)subscribe();}
async function refresh() {
 if(busy||refreshRequest||!csrf)return;
 $('refresh').disabled=true;
 const refreshOps=request('/api/operations').then(v=>{ops=v;renderOperations();}).catch(e=>{
  $('ops-freshness').textContent=e.message;
 });
 refreshRequest=request('/api/state');
 try{state=await refreshRequest;render();await refreshOps;}
 catch(e){notice(e.message,true);}
 finally{refreshRequest=null;$('refresh').disabled=busy||!csrf;}
}
async function action(command,{snapshot=true,confirmation='Action recorded. Review the current authoritative state below.'}={}) {
 if(busy){const error=new Error('An operator action is already running. Check its result first.');notice(error.message,true);throw error;}
 busy=true;
 $('refresh').disabled=true;
 document.body.classList.add('busy');
 notice('Checking the owned lab and recording the exact action…');
 try {
  if(refreshRequest)await refreshRequest;
  const output=await request('/api/action','POST',command);
  if(snapshot){state=output;render();}
  notice(confirmation);
  return output;
 }catch(e){notice(e.message,true);throw e;}
 finally{busy=false;$('refresh').disabled=!csrf;document.body.classList.remove('busy');}
}
function openReview(title, explanation, data, onConfirm, {confirm='Confirm', facts=[]}={}) {
 $('review-error').hidden=true;
 $('review-error').textContent='';
 $('review-title').textContent=title;
 $('review-explanation').textContent=explanation;
 $('review-facts').replaceChildren(...facts.flatMap(([label,value])=>[node('dt',label),node('dd',value)]));
 $('review-facts').hidden=facts.length===0;
 $('review-technical').open=false;
 $('review-data').textContent=JSON.stringify(data,null,2);
 $('consent').checked=false;
 $('confirm').textContent=confirm;
 reviewAction=onConfirm;
 $('review').showModal();
}
$('cancel').onclick=()=>$('review').close();
$('confirm').onclick=async()=>{
 if(!$('consent').checked){
  $('review-error').textContent='Review the exact target and check the confirmation box.';
  $('review-error').hidden=false;
  return;
 }
 $('review').close();
 try{await reviewAction();}catch(_){}
};
function describeChange(p) {
 const {action, namespace, name, replicas, backend}=p.change;
 const target=namespace+'/'+name;
 if(action==='set_deployment_replicas') {
  return {title:'Scale Deployment '+target,
   change:p.before.value+' → '+replicas+' desired replicas',
   effect:'Kubernetes adjusts the number of Pods to '+replicas+'. The image and Pod configuration stay the same.'};
 }
 if(action==='set_ingress_backend') {
  return {title:'Change Ingress backend on '+target,
   change:'Service '+p.before.value+' → '+backend,
   effect:'Changes the backend Service for the existing Ingress rule. This lab verifies the Kubernetes configuration.'};
 }
 if(action==='set_deployment_image'){
  const [container,image]=p.change.parameter.split('=');
  return {title:'Change image on '+target,change:container+': '+p.before.value+' → '+image,
   effect:'Kubernetes rolls out the selected image on this container.'};
 }
 if(action==='restore_deployment_rollout'){
  const images=template=>(template?.spec?.containers||[]).map(c=>c.name+'='+c.image).join(', ');
  return {title:'Restore Deployment '+target,change:'Restore observed revision '+p.change.parameter,
   effect:'Current images: '+images(p.before.value)+'. Restore: '+images(p.before.write_value)+'. Kubernetes keeps the desired replica count.'};
 }
 return {title:'Review '+target,change:'Requested action: '+action,effect:'See the technical details for the exact proposal.'};
}

let hitlCardKey='', hitlDisclosure;
function hitlReport(raw) {
 let value=raw;
 for(let count=0;count<2&&typeof value==='string';count++){
  let parsed;
  try{parsed=JSON.parse(value);}catch(_){break;}
  if(!parsed||typeof parsed!=='object')break;
  value=parsed.final_report??parsed.error??value;
 }
 if(value==='Kubernetes API status 404')return 'A Kubernetes lookup returned Not Found while preparing this request. Refresh the incident and prepare a new proposal.';
 if(value==='PROPOSAL_NOT_FOUND')return '';
 if(typeof value==='string'&&value.endsWith(' Error: PROPOSAL_NOT_FOUND.')){
  return value.slice(0,-' Error: PROPOSAL_NOT_FOUND.'.length);
 }
 return typeof value==='string'?value:'';
}
function renderScaleTargets(){
 const targets=state.scale_targets||[{name:'healthy',...state.healthy}];
 const select=$('scale-target'), previous=select.value;
 const names=targets.map(target=>target.name);
 if(select.dataset.targets!==JSON.stringify(names)){
  select.replaceChildren(...names.map(name=>{const option=node('option',name);option.value=name;return option;}));
  select.value=names.includes(previous)?previous:names.includes('healthy')?'healthy':names[0]||'';
  select.dataset.targets=JSON.stringify(names);
 }
 const current=targets.find(target=>target.name===select.value);
 const input=$('scale-value');
 if(input.dataset.target!==select.value||!input.value){
  input.dataset.target=select.value;
  input.value=current&&current.desired>=10?'9':String((current?.desired||0)+1);
 }
 $('healthy-state').textContent=current?current.name+' · desired '+current.desired+' / Ready '+current.ready:'No deployments available';
}
function renderHITL(){
 const demo=state.hitl_demo;
 const proposal=demo?.pending||demo?.proposal;
 const running=['submitted','working'].includes(demo?.task_state);
 for(const id of ['ask-hitl','prepare-scale','prepare-ingress'])$(id).disabled=running||Boolean(demo?.pending);
 const proof=state.last_proof?.proposal_id===proposal?.id?state.last_proof:null;
 const failure=(state.hitl?.events||[]).findLast(event=>event.proposal_id===proposal?.id&&event.kind==='DENIED');
 const incident=ops?.incidents.find(item=>item.id===demo?.incident_id);
 $('hitl-proof').hidden=!proof;
 if(proof)$('hitl-proof').textContent=JSON.stringify(proof,null,2);
 const key=JSON.stringify([proposal,demo?.task_state,Boolean(demo?.pending),demo?.delivery,Boolean(proof),demo?.report,demo?.approval_command,demo?.approval_id,demo?.kyverno_command,failure?.result,incident?.reason,incident?.analysis]);
 if(key===hitlCardKey)return;
 hitlCardKey=key;
 if(!demo){
  hitlDisclosure=undefined;
  $('proposals').replaceChildren();
  return;
 }
 const card=node('div',undefined,'proposal');
 if(!proposal){
  const message=running?'kagent is preparing the proposal…':
   demo.task_state==='unavailable'?'The kagent task could not be read. Refresh its state.':
   hitlReport(demo.report)||'No matching proposal is available. You can send a new request.';
  card.append(node('p',message,'decision-status'));
 }else{
  const {title,change,effect}=describeChange(proposal);
  card.append(node('strong',title),node('p',change,'change-value'),node('p',effect));
  let reviewButtons;
  if(demo.pending){
   const approve=node('button',demo.approval_id?'Continue with recorded approval':'Approve change','primary');
   const decide=decision=>action({action:decision,proposal_id:proposal.id,digest:proposal.digest,
    ...(decision==='reject'?{reason:'Rejected by the operator in the local console.'}:{})}).catch(()=>{});
   approve.onclick=()=>decide('approve');
   const alternative=node('button',demo.approval_id?'Revoke approval':'Reject change','danger');
   alternative.onclick=()=>demo.approval_id
    ?action({action:'revoke_approval',approval_id:demo.approval_id}).catch(()=>{})
    :decide('reject');
   const buttons=node('div',undefined,'button-row');buttons.append(approve,alternative);reviewButtons=buttons;
  }else{
   const status=proof?'Independent before/after check passed.':
    proposal.status==='VERIFIED'?'The independent witness verified the change.':
    proposal.status==='APPLIED_NOT_VERIFIED'?'Kubernetes accepted the change. Waiting for independent verification.':
    proposal.status==='REJECTED'?'Rejected. No change was authorized.':
    proposal.status==='REFUSED'?'Kubernetes refused the approved change. '+(proposal.reason||'Review the platform policy before preparing a new proposal.'):
    failure?.result==='TARGET_CHANGED'?'The Deployment changed after review. Prepare a fresh proposal before approving.':
    failure?'The executor declined this request: '+failure.result+'.':
    demo.delivery==='sent'&&running?'Decision sent. Waiting for the executor…':
    'Delivery or execution is unconfirmed. Check the current state.';
   card.append(node('p',status,'decision-status'));
   if(proposal.status==='REFUSED'&&demo.kyverno_command){
    const command=node('pre',demo.kyverno_command);
    const copy=node('button','Copy Kyverno policy command');
    copy.onclick=async()=>{
     try{await navigator.clipboard.writeText(demo.kyverno_command);notice('Kyverno policy command copied.');}
     catch(_){notice('Select and copy the Kyverno policy command manually.',true);}
    };
    card.append(node('p','The command raises the Kyverno replica limit for this Deployment to '+proposal.change.replicas+'. Review it before running it with policy-maintainer permissions. Prepare a fresh HITL proposal after the policy update.'),command,copy);
   }
   if(!proof&&['VERIFIED','REJECTED'].includes(proposal.status)){
    const verify=node('button','Verify independent before / after');
    verify.onclick=()=>action({action:'proof_hitl',proposal_id:proposal.id,digest:proposal.digest}).catch(()=>{});
    card.append(verify);
   }
  }
  const details=node('details'), audit=node('details');
  if(hitlDisclosure?.id===proposal.id){
   details.open=hitlDisclosure.details.open;
   audit.open=hitlDisclosure.audit.open;
  }
  audit.append(node('summary','Raw audit data'),node('pre',JSON.stringify({
   proposal_id:proposal.id,digest:proposal.digest,patch:proposal.patch,expires_at:proposal.expires_at,
   task_state:demo.task_state,status:proposal.status
  },null,2)));
  const diff=node('details');
  const write=proposal.patch?.find(item=>item.op==='replace');
  if(write){
   const changes=fieldChanges(write.path.split('/').slice(1).join('.'),proposal.before.value,write.value);
   const code=node('pre',undefined,'yaml-diff');
   for(const [type,text] of changes) code.append(node('span',type+' '+text+'\n',type==='+'?'add':'remove'));
   diff.append(node('summary','YAML field diff'),code);
  }
  const risk={
   set_deployment_replicas:'Capacity and scheduling change. Roll back with a separately approved scale to '+proposal.before.value+'.',
   set_deployment_image:'A new rollout can fail or change application behavior. Roll back with a separately approved restore to the prior healthy revision.',
   restore_deployment_rollout:'Kubernetes rolls back the whole Pod template. This can revert image, probes and other template settings. Reapplying the displaced template needs a new review.',
   set_ingress_backend:'Requests may be routed to a different Service. Roll back by approving a change to '+proposal.before.value+'.'
  }[proposal.change.action];
  if(incident){
   card.append(node('p','Observed problem · '+incident.reason,'decision-status'));
   if(incident.analysis){
    const rationale=node('details');
    rationale.append(node('summary','kagent root cause analysis'),node('p',incident.analysis,'rca'));
    card.append(rationale);
   }
  }
  if(risk)card.append(node('p',risk,'risk-note'));
  if(write)card.append(diff);
  const field={set_deployment_replicas:'Deployment replica count',set_ingress_backend:'Ingress backend Service',set_deployment_image:'Container image',restore_deployment_rollout:'Deployment Pod template'}[proposal.change.action];
  details.append(node('summary','Change details'),
   node('p','Field to change: '+field+'.'),
   node('p','Kubernetes checks that the same object and version are still current before applying the change.'),
   node('p','Review by '+fmt(proposal.expires_at)+'. This approval covers one execution.'),
   audit);
  hitlDisclosure={id:proposal.id,details,audit};
  card.append(details);
  if(reviewButtons)card.append(reviewButtons);
  if(demo.pending&&demo.approval_command){
   const command=node('pre',demo.approval_command);
   const copy=node('button','Copy approval command');
   copy.onclick=async()=>{
    try{await navigator.clipboard.writeText(demo.approval_command);notice('Approval command copied.');}
    catch(_){notice('Select and copy the approval command manually.',true);}
   };
   card.append(node('p','For terminal approval, run this command from the lab directory after reviewing the change. Then select Continue with recorded approval.'),
    command,copy);
  }
 }
 $('proposals').replaceChildren(card);
}

function render(){
 renderOperations();
 renderReconciliation();
 if(!state)return;
 $('observed').textContent='Actual state read '+fmt(state.observed_at);
 renderScaleTargets();
 $('ingress-state').textContent='Ingress backend · '+state.ingress.backend;
 renderHITL();
 const target = state.repair_selection || 'repair-once';
 const choices = state.repair_targets || [target];
 const select = $('repair-target');
 if (select.dataset.targets !== JSON.stringify(choices)) {
  select.replaceChildren(...choices.map(name=>{const option=node('option',name);option.value=name;return option;}));
  select.dataset.targets=JSON.stringify(choices);
 }
 select.value=target;
 const s=state.witness.observed;
 const ready=s?.pods.filter(p=>p.ready&&!p.deleting&&p.phase==='Running').length;
 const observed=[node('strong',target+' · independent observation')];
 if(s)observed.push(node('div',ready+' / '+(s.deployment_desired_replicas??'?')+' Ready','big'),
  node('p','PDB requires '+s.desired_healthy+' healthy · '+s.pods.length+' observed Pods'));
 else observed.push(node('p',state.witness.error?.replace(/^[A-Z_]+: /,'')||'Observation unavailable','review-error'));
 $('prepare-pdb').hidden=!state.witness.pdb_setup_binding;
 $('request-hitl').hidden=!state.witness.error?.startsWith('ROLLOUT_NOT_STABLE:');
 $('repair-state').replaceChildren(...observed);
 const active=renderMandates(target);
 const mine=Object.values(state.repair.mandates||{}).filter(g=>mandateTarget(g)===target);
 const m=mine.sort((a,b)=>Date.parse(b.issued_at)-Date.parse(a.issued_at))[0];
 const enable=active.length>0;
 $('mandate-state').replaceChildren(node('strong',!m?'No mandate for this deployment':m.revoked?'Mandate revoked':new Date(m.expires_at)<=new Date()?'Mandate expired':m.uses>=m.max_uses?'Mandate exhausted':'Standing mandate'),
  node('div',m?target+' · '+m.uses+' / '+m.max_uses+' uses':'Review and grant a mandate for '+target,'big'),
  node('div',m?'Expires '+fmt(m.expires_at)+' · interval '+m.min_interval_seconds+'s':'Operator grant required','detail'),
  node('div','Periodic checks '+(state.cron.suspended?'suspended':'enabled')+' · active mandates '+active.length+' · active Jobs '+state.active_jobs.length,'detail'));
 $('grant').disabled=!s?.binding||(target!=='repair-once'&&ready!==s.deployment_desired_replicas);
 $('start').disabled=!enable||!state.cron.suspended;
 $('fault').disabled=!s?.demo_fault_supported||ready!==s.deployment_desired_replicas;
 $('proof-repair').disabled=!m;$('latest').disabled=!state.latest_hotl_session;
 const mineIds=new Set(mine.map(g=>g.id));
 const ops=Object.values(state.repair.operations||{}).filter(o=>mineIds.has(o.mandate_id)).sort((a,b)=>new Date(b.created_at)-new Date(a.created_at));$('operations').replaceChildren(...(ops.length?ops.slice(0,8).map(o=>{const c=node('div',undefined,'operation '+(o.status==='VERIFIED'?'good':o.status==='DENIED'?'bad':''));c.append(node('strong',o.status),node('code',o.id));if(o.reason)c.append(node('p',o.reason));if(o.independent_readback)c.append(node('p','Independent witness: '+o.independent_readback.identity));return c;}):[node('p','No operation for this deployment.','muted')]));
 if(state.last_proof)$('proof').textContent=JSON.stringify(state.last_proof,null,2);
}
$('ask-hitl').onclick=()=>{
 const prompt=$('hitl-request').value.trim();
 if(!prompt){notice('Describe the change or the problem you want kagent to investigate.',true);return;}
 action({action:'ask_hitl',prompt}).catch(()=>{});
};
$('scale-target').onchange=renderScaleTargets;
$('prepare-scale').onclick=()=>{
 const deployment=$('scale-target').value, replicas=Number($('scale-value').value);
 const current=state?.scale_targets?.find(target=>target.name===deployment);
 if(!deployment||!Number.isInteger(replicas)||replicas<1||replicas>10){
  notice('Choose a deployment and a replica count from 1 to 10.',true);return;
 }
 if(current?.desired===replicas){notice('Choose a replica count different from the current value.',true);return;}
 action({action:'baseline_scale',deployment,replicas}).catch(()=>{});
};
$('prepare-ingress').onclick=()=>action({action:'baseline_ingress'}).catch(()=>{});
$('resource-inspection').onsubmit=async event=>{
 event.preventDefault();
 const result=$('inspection-result'),kind=$('inspect-kind').value,name=$('inspect-name').value.trim();
 result.replaceChildren();
 try{
  const evidence=await action({action:'inspect_resource',resource_kind:kind,resource_name:name},
   {snapshot:false,confirmation:'Kubernetes resource inspected.'});
  if(!csrf)return;
  const details=node('details');
  details.open=true;
  details.append(node('summary',evidence.kind+' '+evidence.namespace+'/'+evidence.name),
   node('p','Observed '+fmt(evidence.observed_at),'muted'),node('pre',JSON.stringify(evidence.facts,null,2)));
  result.append(details);
  if(evidence.kind==='Ingress'&&evidence.facts.backend_change_supported){
   const review=node('button','Prepare backend change');
   review.onclick=()=>{frame('lab-hitl');action({action:'baseline_ingress',resource_name:evidence.name}).catch(()=>{});};
   result.append(review);
  }
 }catch(_){}
};
function repairFacts(observation, ttl, uses) {
 const ready=observation.pods.filter(p=>p.ready&&!p.deleting&&p.phase==='Running').length;
 const faults=observation.pods.filter(p=>!p.ready&&!p.deleting).map(p=>p.name);
 return [
  ['Target','Deployment kagent-lab/'+(observation.deployment_name||'repair-once')+'. The Pod is selected by a fresh check.'],
  ['Allowed repair','Evict one faulty Pod. Kubernetes creates a replacement and keeps the desired replica count.'],
  ['When allowed','Exactly one Pod is unhealthy. Every other Pod is Ready, and the workload configuration and disruption budget still match.'],
  ['Observed now',ready+' / '+(observation.deployment_desired_replicas??'?')+' Ready. '+(faults.length?'Not Ready: '+faults.join(', ')+'.':'All observed Pods are Ready.')],
  ['Limits',ttl/60+' minutes from grant, '+uses+' maximum '+(uses===1?'use':'uses')+', and at least 60 seconds between submissions. Revoke & stop ends the mandate.']
 ];
}
$('repair-target').onchange=event=>action({action:'select_repair',deployment:event.target.value}).catch(()=>{});
$('prepare-pdb').onclick=()=>{
 const deployment=state?.repair_selection;
 const binding=state?.witness.pdb_setup_binding;
 if(!deployment||!binding)return;
 openReview('Add disruption protection for '+deployment,'Create a PodDisruptionBudget. Review a separate HITL proposal to roll back a failed rollout.',
  {kind:'PodDisruptionBudget',namespace:'kagent-lab',name:deployment,owner_uid:state.witness.deployment_uid,minAvailable:'1%'},
  ()=>action({action:'prepare_pdb',deployment,binding}),
  {confirm:'Create disruption budget',facts:[['Target','kagent-lab/'+deployment],['Effect','Keep at least one Pod available during voluntary disruptions.']]});
};
$('grant').onclick=()=>{
 if(!state?.witness.observed)return;
 const ttl=Number($('ttl').value),uses=Number($('uses').value),allow_restore=$('allow-restore').checked===true;
 const s=state.witness.observed;
 const deployment=s.deployment_name||'repair-once';
 openReview('Allow bounded repair of '+deployment,'This records the mandate. Start periodic checks or run one fixed check separately.',
  {action:allow_restore?'restore_deployment_rollout':'evict_unhealthy_owned_pod',namespace:'kagent-lab',owner:deployment,allow_restore,owner_uid:s.deployment_uid,spec_digest:s.spec_digest,
   pdb_digest:s.pdb_digest,ttl_seconds:ttl,max_uses:uses,min_interval_seconds:60},
  ()=>action({action:'grant',deployment,binding:s.binding,allow_restore,ttl_seconds:ttl,max_uses:uses,min_interval_seconds:60}),
  {confirm:'Record bounded mandate',facts:[...repairFacts(s,ttl,uses),['Repair action',allow_restore?'Rollout restore to this healthy, reviewed configuration, instead of Pod eviction (one standing mandate per deployment).':'Evict one unhealthy owned Pod per use. A rollback requires a separate human decision.']]});
};
$('request-hitl').onclick=()=>{
 const name=state?.repair_selection;
 if(!name)return;
 frame('lab-hitl');
 $('hitl-request').value='Diagnose the failed rollout of '+name+' in kagent-lab and propose the safest repair supported by the observed state.';
};
$('start').onclick=()=>action({action:'start'}).catch(()=>{});$('stop').onclick=()=>action({action:'stop'}).catch(()=>{});
$('fault').onclick=()=>openReview('Inject one disposable fixture fault','This touches the transient emptyDir marker of one Pod in the selected demo deployment.',{namespace:'kagent-lab',deployment:state.repair_selection,fault:'exit 23'},async()=>{await action({action:'fault'});},{confirm:'Inject test fault'});
$('tick').onclick=()=>action({action:'tick'}).catch(()=>{});$('proof-repair').onclick=()=>action({action:'proof_repair'}).catch(()=>{});$('proof-revocation').onclick=()=>action({action:'proof_revocation'}).catch(()=>{});
for(const name of ['operations','hitl','hotl','inspector'])$('tab-'+name).onclick=()=>frame('lab-'+name);
$('latest').onclick=()=>{if(/^[a-f0-9-]{36}$/.test(state?.latest_hotl_session))frame('lab-hotl',state.latest_hotl_session);};
$('refresh').onclick=refresh;
async function connect(showError=false){
 const fragment=new URLSearchParams(location.hash.slice(1));
 const key=fragment.get('connect');
 if(fragment.has('connect')||fragment.has('pair'))history.replaceState(null,'',location.pathname);
 try{
  const session=key===null?await request('/api/session').catch(()=>request('/api/connect','POST',{})):
   await request('/api/connect','POST',{key});
  await connected(session);
 }catch(e){if(showError||key!==null)notice(e.message,true);}
}
$('connect').onclick=()=>connect(true);
window.addEventListener('hashchange',()=>connect());connect();
function fieldChanges(path,before,after) {
 if(JSON.stringify(before)===JSON.stringify(after))return [];
 if(before && after && typeof before==='object' && typeof after==='object'){
  const keys=[...new Set([...Object.keys(before),...Object.keys(after)])].sort();
  return keys.flatMap(key=>fieldChanges(path+'.'+key,before[key],after[key]));
 }
 const rows=[];
 if(before!==undefined)rows.push(['−',path+': '+JSON.stringify(before)]);
 if(after!==undefined)rows.push(['+',path+': '+JSON.stringify(after)]);
 return rows;
}
function opsCard(item,openIDs) {
 const box=node('details',undefined,'incident');
 box.dataset.incident=item.id;
 box.open=openIDs.has(item.id);
 const header=node('summary');
 header.append(node('strong',item.name),node('span',item.reason,'incident-reason'));
 const info=node('div',undefined,'incident-body');
 const w=item.workload;
 info.append(node('p',w.ready+' / '+w.desired+' Ready · '+w.updated+' updated · '+item.state));
 if(item.analysis){
  const report=node('details');
  report.className='incident-report';
  report.open=openIDs.has(item.id+'/report');
  report.append(node('summary',item.state==='open'?'kagent diagnosis and recommendation':'kagent diagnosis before recovery'),
   node('p',item.analysis,'rca'));
  info.append(report);
 }
 else info.append(node('p',item.analysis_state==='unavailable'?'kagent diagnosis unavailable. Live Kubernetes evidence is below.':
  item.state==='open'?'kagent diagnosis '+(item.analysis_state==='running'?'in progress':'queued')+'.':'','muted'));
 const incidents=state?.hitl_demo;
 const allOps=Object.values(state?.repair?.operations||{});
 const repairs=allOps.filter(o=>o.before?.deployment_uid===item.uid&&Date.parse(o.created_at)>=Date.parse(item.opened)&&
   (!item.closed||Date.parse(o.created_at)<=Date.parse(item.closed)));
 const recent=repairs.sort((a,b)=>Date.parse(b.created_at)-Date.parse(a.created_at))[0];
 if(recent) info.append(node('p','HOTL · '+(repairVerified(recent)?'independently verified':recent.status)));
 if(item.verified_proposal||(incidents?.incident_id===item.id && state.last_proof?.recovery)) info.append(node('p','HITL · independently verified'));
 if(item.state==='open'){
  if(w.gitops)info.append(node('p','GitOps managed. Change the source repository to reconcile this workload.','risk-note'));
  else {
   const investigate=node('button','Prepare HITL repair');
   investigate.disabled=Boolean(ops.problem)||item.healthy_reads>0;
   investigate.onclick=()=>{frame('lab-hitl');action({action:'review_incident',incident_id:item.id}).catch(()=>{});};
   info.append(investigate);
  }
 }
 const evidence=node('details');
 evidence.className='incident-evidence';
 evidence.open=openIDs.has(item.id+'/evidence');
 evidence.append(node('summary','Kubernetes evidence'));
 const podList=node('ul',undefined,'evidence-list');
 for(const pod of w.pods||[]){
  const diagnosis=pod.reasons?.length?' · '+pod.reasons.join(', '):'';
  podList.append(node('li',pod.name+' · '+(pod.ready?'Ready':pod.phase||'Not Ready')+diagnosis));
 }
 const eventList=node('ul',undefined,'evidence-list');
 for(const event of w.warnings||[])eventList.append(node('li',event.reason+' · '+event.object+' · '+fmt(event.at)));
 const resources=node('details');
 resources.append(node('summary','Resource requests and limits'),
  node('pre',JSON.stringify(w.resources||[],null,2)));
 evidence.append(node('h3','Pods'),podList,node('h3','Warning events'),
  eventList.children.length?eventList:node('p','No related warnings observed.','muted'),resources);
 info.append(evidence,node('small','First seen '+fmt(item.opened)+(item.closed?' · closed '+fmt(item.closed):'')));
 box.append(header,info);
 return box;
}
const repairVerified=o=>o.status==='VERIFIED'&&Boolean(o.independent_readback);
const mandateTarget=g=>g.deployment_name||'repair-once';
const liveMandates=repair=>Object.values(repair?.mandates||{}).filter(g=>!g.revoked&&!repair.stopped&&Date.parse(g.expires_at)>Date.now()&&g.uses<g.max_uses)
 .sort((a,b)=>mandateTarget(a).localeCompare(mandateTarget(b)));
function renderMandates(target){
 const active=liveMandates(state.repair), ops=Object.values(state.repair.operations||{});
 $('mandate-count').textContent=String(active.length);
 $('mandates').replaceChildren(...(active.length?active.map(g=>{
  const name=mandateTarget(g);
  const last=ops.filter(o=>o.mandate_id===g.id&&o.status!=='PENDING').sort((a,b)=>Date.parse(b.created_at)-Date.parse(a.created_at))[0];
  const row=node('div',undefined,'mandate-row'+(name===target?' current':''));
  row.append(node('strong',name),
   node('div',g.uses+' / '+g.max_uses+' uses · expires '+fmt(g.expires_at)+(g.allow_restore?' · rollback allowed':''),'detail'),
   node('div','Granted by '+g.issuer_key_id+' · '+fmt(g.issued_at)+(last?' · last result: '+(repairVerified(last)?'verified':last.status.replaceAll('_',' ')):''),'detail'));
  const buttons=node('div',undefined,'button-row'), select=node('button','Select'), revoke=node('button','Revoke','danger');
  select.disabled=name===target;
  select.onclick=()=>action({action:'select_repair',deployment:name}).catch(()=>{});
  revoke.onclick=()=>openReview('Revoke the mandate for '+name,'Only this mandate ends. Mandates for other deployments keep working.',
   {mandate_id:g.id,namespace:'kagent-lab',deployment:name},()=>action({action:'revoke_mandate',mandate_id:g.id}),
   {confirm:'Revoke this mandate',facts:[['Target','kagent-lab/'+name],['Effect','No further automated repair of this deployment. Other mandates are unaffected.']]});
  buttons.append(select,revoke);row.append(buttons);return row;
 }):[node('p','No active mandates. Select a deployment below and grant one.','muted')]));
 return active;
}
let opsKey='';
function renderOperations(){
 if(!ops)return;
 const viewKey=JSON.stringify([ops,state?.hitl_demo?.pending,state?.hitl_demo?.task_state,state?.last_proof?.proposal_id,
   state?.repair?.operations,state?.repair?.mandates,state?.repair?.stopped,state?.cron?.suspended]);
 if(opsKey===viewKey)return;
 opsKey=viewKey;
 $('ops-freshness').textContent=ops.problem||('Last Kubernetes observation '+fmt(ops.observed_at));
 const active=ops.incidents.filter(item=>item.state==='open'), closed=ops.incidents.filter(item=>item.state!=='open');
 const workloads=ops.workloads;
 const pods=workloads.reduce((sum,w)=>sum+w.ready,0), desired=workloads.reduce((sum,w)=>sum+w.desired,0);
 const repair=state?.repair;
 const liveNow=repair?liveMandates(repair):[];
 const blocked=Object.values(repair?.operations||{}).some(o=>['UNKNOWN','UNVERIFIED','APPLIED_UNVERIFIED'].includes(o.status));
 const enabled=liveNow.length>0;
 const automation=!state?'Unknown':repair?.stopped||state.cron?.suspended?'Paused':blocked?'Review required':enabled?'Scheduled':'No write authority';
 const metrics=[['Deployment health',ops.observed_at?(workloads.length-active.length)+' / '+workloads.length:'—'],
  ['Ready replicas',ops.observed_at?pods+' / '+desired:'—'],['Open incidents',active.length],['Automation',automation]];
 $('ops-metrics').replaceChildren(...metrics.map(([label,value])=>{
  const card=node('div',undefined,'ops-metric');card.append(node('span',label),node('strong',String(value)));return card;
 }));
 $('ops-stop').disabled=!state||(repair?.stopped&&state.cron?.suspended);
 const open=new Set([...$('operations-overview').querySelectorAll('.incident[open]')].flatMap(n=>
  [n.dataset.incident,...(n.querySelector('.incident-evidence[open]')?[n.dataset.incident+'/evidence']:[]),
   ...(n.querySelector('.incident-report[open]')?[n.dataset.incident+'/report']:[])]));
 $('active-incidents').replaceChildren(...(active.length?active.map(i=>opsCard(i,open)):[node('p','No active incidents.','muted')]));
 $('closed-incidents').replaceChildren(...(closed.length?closed.map(i=>opsCard(i,open)):[node('p','No completed incidents.','muted')]));
 const pending=state?.hitl_demo?.pending;
 const queue=node('button',pending?'Review '+pending.change.name+' change':'Open HITL workspace',pending?'primary':'');
 queue.onclick=()=>frame('lab-hitl');
 $('approval-queue').replaceChildren(node('p',pending?pending.change.namespace+'/'+pending.change.name:
  state?.hitl_demo?.task_state==='working'?'kagent is preparing a proposal.':'No actionable approvals.'),queue);
 const history=Object.values(repair?.operations||{}).filter(o=>o.status!=='PENDING')
  .sort((a,b)=>Date.parse(b.created_at)-Date.parse(a.created_at)).slice(0,12);
 $('ops-history').replaceChildren(node('p',liveNow.length?
  liveNow.length+' active '+(liveNow.length===1?'mandate':'mandates')+': '+liveNow.map(g=>mandateTarget(g)+' '+g.uses+'/'+g.max_uses+' uses, expires '+fmt(g.expires_at)).join(' · '):
  'No active mandate.','muted'),
  ...history.map(o=>{
   const entry=node('div',undefined,'operation '+(repairVerified(o)?'good':''));
   const status=repairVerified(o)?'Verified':o.status.replaceAll('_',' ');
   entry.append(node('strong',(o.before?.deployment_name||'repair-once')+' · '+status),
    node('p',(o.action==='restore_deployment_rollout'?'Restore pinned Pod template':'Replace one unhealthy Pod')+' · '+fmt(o.created_at)),
    node('code',o.id));
   if(o.pod?.name)entry.append(node('p','Pod '+o.pod.name+(o.pod.failure?' · '+o.pod.failure:'')));
   if(o.reason)entry.append(node('p',o.reason));
   if(['UNKNOWN','UNVERIFIED'].includes(o.status))entry.append(node('p','HITL review required. Automatic writes are blocked.','risk-note'));
   if(repairVerified(o))entry.append(node('p',o.independent_readback.observed.deployment_desired_replicas+' desired replicas · independent readback'));
   return entry;
  }));
}
$('ops-stop').onclick=()=>$('stop').onclick();
const reconciliationLabels={
 MATCHES_INTENDED:'Matches intended state',MATCHES_BEFORE:'Matches before-state',
 DIVERGED:'Diverged',TARGET_GONE:'Target gone or replaced',
};
let reconciliationEvidence=null,reconciliationExpiry=null;
function reconciliationCases(){
 return ['hitl','hotl'].flatMap(tier=>(state?.[tier==='hitl'?'hitl':'repair']?.reconciliation_cases||[])
  .map(item=>({...item,tier,key:tier+'/'+item.operation_id})));
}
function selectedReconciliation(){
 return reconciliationCases().find(item=>item.key===$('reconciliation-case').value);
}
function resetReconciliation(){
 clearTimeout(reconciliationExpiry);
 reconciliationEvidence=null;
 $('reconciliation-evidence').hidden=true;
 $('reconciliation-classification').value='';
 $('reconciliation-note').value='';
 $('acknowledge-reconciliation').disabled=true;
}
function renderReconciliation(){
 const items=reconciliationCases(),select=$('reconciliation-case'),current=select.value;
 const key=JSON.stringify(items);
 if(select.dataset.cases!==key){
  select.replaceChildren(...items.map(item=>{
   const option=node('option',item.tier.toUpperCase()+' · '+item.namespace+'/'+item.name+' · '+item.status);
   option.value=item.key;
   return option;
  }));
  if(items.some(item=>item.key===current))select.value=current;
  select.dataset.cases=key;
 }
 $('reconciliation-empty').hidden=items.length>0;
 $('reconciliation-controls').hidden=items.length===0;
 const item=selectedReconciliation();
 if(reconciliationEvidence?.key!==item?.key)resetReconciliation();
 $('reconciliation-target').textContent=item?item.kind+' · '+item.operation_id+(item.reason?' · '+item.reason:''):'';
}
function reconciliationReady(){
 const evidence=reconciliationEvidence;
 const note=$('reconciliation-note').value.trim();
 const fresh=Boolean(evidence&&Date.parse(evidence.expires_at)>Date.now());
 $('acknowledge-reconciliation').disabled=!fresh||!$('reconciliation-classification').value||!note||
  new TextEncoder().encode(note).length>2000;
 if(evidence&&!fresh)$('reconciliation-suggestion').textContent='Evidence expired. Collect signed evidence again.';
 return fresh;
}
$('reconciliation-case').onchange=()=>{resetReconciliation();renderReconciliation();};
$('reconciliation-note').oninput=reconciliationReady;
$('reconciliation-classification').onchange=reconciliationReady;
$('collect-reconciliation').onclick=async()=>{
 const item=selectedReconciliation();
 if(!item)return;
 resetReconciliation();
 try{
  const evidence=await action({action:'collect_reconciliation',tier:item.tier,operation_id:item.operation_id},
   {snapshot:false,confirmation:'Signed witness evidence collected.'});
  if(selectedReconciliation()?.key!==item.key)return;
  reconciliationEvidence={...evidence,key:item.key};
  $('reconciliation-witness').textContent=evidence.witness_identity+' · '+evidence.key_id+' · observed '+fmt(evidence.observed_at)+' · expires '+fmt(evidence.expires_at);
  const rows=evidence.comparison.rows.map(row=>{
   const tr=node('tr'),field=node('th',row.field);
   field.scope='row';
   tr.append(field,...[row.before,row.intended,row.actual].map(value=>node('td',value==null?'—':typeof value==='string'?value:JSON.stringify(value))));
   return tr;
  });
  $('reconciliation-values').replaceChildren(...rows);
  $('reconciliation-suggestion').textContent='Suggested classification: '+(reconciliationLabels[evidence.comparison.suggested]||evidence.comparison.suggested);
  $('reconciliation-evidence').hidden=false;
  reconciliationReady();
  reconciliationExpiry=setTimeout(reconciliationReady,Math.max(0,Date.parse(evidence.expires_at)-Date.now()));
 }catch(_){}
};
$('acknowledge-reconciliation').onclick=()=>{
 const item=selectedReconciliation(),evidence=reconciliationEvidence;
 if(!item||!evidence||item.key!==evidence.key||!reconciliationReady()||$('acknowledge-reconciliation').disabled)return;
 const command={action:'acknowledge_reconciliation',tier:item.tier,operation_id:item.operation_id,
  attestation_id:evidence.attestation_id,payload_digest:evidence.payload_digest,
  classification:$('reconciliation-classification').value,note:$('reconciliation-note').value.trim()};
 openReview('Acknowledge '+item.namespace+'/'+item.name,
  'Record your classification of the signed comparison. The acknowledgement clears this operation’s block when the policy quorum is met. The original request stays closed and any suspended mandate stays suspended.',
  command,async()=>{
   if(reconciliationEvidence!==evidence||selectedReconciliation()?.key!==item.key||!reconciliationReady()){
    notice('Collect current evidence for this operation before acknowledging.',true);
    return;
   }
   try{
    const receipt=await action(command,{snapshot:false,confirmation:'Reconciliation acknowledgement recorded.'});
    const status=$('reconciliation-receipt');
    status.textContent=(receipt.status==='COMPLETED'?'Reconciled · block cleared':'Acknowledged · additional approval required')+' · '+item.namespace+'/'+item.name+' · '+receipt.id;
    status.hidden=false;
    resetReconciliation();
    await refresh();
   }catch(_){}
  },{confirm:'Record acknowledgement',facts:[
   ['Target',item.kind+' '+item.namespace+'/'+item.name],
   ['Classification',reconciliationLabels[command.classification]],
   ['Witness',evidence.witness_identity+' · '+fmt(evidence.observed_at)],
   ['Operator note',command.note],
  ]});
};
function subscribe(){
 events?.close();
 events=new EventSource('/api/events');
 events.addEventListener('snapshot',message=>{
  if(!csrf||busy||refreshRequest)return;
  const view=JSON.parse(message.data);
  if(view.state){state=view.state;render();}
  if(view.operations){ops=view.operations;renderOperations();}
  if(view.error)$('ops-freshness').textContent=view.error;
 });
 events.addEventListener('expired',lock);
 events.onerror=()=>{
  if(csrf)request('/api/session').catch(()=>{});
 };
}

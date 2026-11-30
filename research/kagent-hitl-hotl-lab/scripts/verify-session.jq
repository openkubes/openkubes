(.data.events | map(.data | fromjson)) as $events |
([$events[].Content.parts[]?.functionCall? | select(. != null)] | unique_by(.id)) as $calls |
([$events[].Content.parts[]?.functionResponse? | select(. != null)]) as $responses |
([$calls[] | select(.name == "propose_change")]) as $propose |
([$calls[] | select(.name == "execute_change")]) as $execute |
([$calls[] | select(.name == "get_proposal")]) as $get |
([$events[].Content | select(.role == "model") | .parts[]?.text? | select(. != null)] | last) as $final |
if ($tasks[0].data | length) > 0 and all($tasks[0].data[]; .status.state == "completed") and
 ($propose|length) == 1 and ($execute|length) == 1 and $execute[0].args.proposal_id == $proposal and
 ($get|length) == 1 and $get[0].args.proposal_id == $proposal and
 any($responses[]; .name == "execute_change" and ((.response.result? // "") | contains($reason))) and
 any($responses[]; .name == "get_proposal" and
   ((.response.output? // "{}" | fromjson) | .id == $proposal and .terminal == true and .status == "REJECTED" and .reason == $reason))
then {result:"PASS",session:$session,proposal_id:$proposal,reason_received:$reason,
 unique_proposal_calls:($propose|length),unique_execution_calls:($execute|length),unique_final_decision_reads:($get|length),
 no_identical_retry:true,final_response:$final,final_response_requires_manual_semantic_review:true}
else error("native rejection trace did not prove final decision, reason and absence of retry") end

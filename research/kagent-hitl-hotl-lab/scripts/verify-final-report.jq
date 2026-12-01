# Additional grounding check. Existing authorization/readback checks still apply.
def body:
  if .output? then .output | fromjson
  elif .error? and (.error | startswith("Tool execution failed. Details: ")) then
    .error | ltrimstr("Tool execution failed. Details: ") | fromjson
  else null end;
def trim: sub("^[\\s]+"; "") | sub("[\\s]+$"; "");
[.data.events[].data | fromjson] as $events |
([$events[].Content.parts[]?.functionCall? | select(. != null)] | unique_by(.id)) as $calls |
[$calls[] | select(.name==$tool)] as $reads |
[$events[].Content.parts[]?.functionResponse? | select(.name==$tool and .id==$reads[0].id)] as $responses |
([$events[].Content | select(.role=="model") | .parts[]?.text? | select(.!=null)] | last) as $final |
if ($tasks[0].data|length)>0 and all($tasks[0].data[]; .status.state=="completed") and
  ($reads|length)==1 and ($responses|length)>0
then ($responses[-1].response | body) as $source |
  if ($source.final_report|type)=="string" and ($source.final_report|length)>0 and
     ($final|type)=="string" and ($final|trim)==($source.final_report|trim)
  then {result:"PASS",source_tool:$tool,exact_recorded_report:true,final_response:$final,
        outcome:$source.outcome,proposal_status:$source.status}
  else error("final answer differs from actual tool report") end
else error("missing unique final source read or incomplete native task") end

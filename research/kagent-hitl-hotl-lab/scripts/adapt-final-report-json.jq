# json-report-v1: one JSON string field, optionally inside one complete json fence.
# Only delivery is decoded. The original source tool records are untouched.
def trim: sub("^[\\s]+"; "") | sub("[\\s]+$"; "");
def decode:
  trim |
  (if startswith("```json\n") and endswith("\n```") then .[8:-4] | trim else . end) |
  if length<=65536 and test("^\\{\\s*\"final_report\"\\s*:\\s*\"([^\"\\\\]|\\\\.)*\"\\s*\\}$")
  then fromjson | .final_report
  else error("invalid single-field JSON report envelope") end;
([.data.events|to_entries[]|select((.value.data|fromjson|.Content.role)=="model" and
  any(.value.data|fromjson|.Content.parts[]?; .text?!=null))|.key]|last) as $last |
if $last==null then error("missing final model text") else
 (.data.events[$last].data|fromjson|.Content) as $c |
 if ([$c.parts[]|select(.text?!=null)]|length)!=1 or any($c.parts[]; .functionCall?!=null)
 then error("ambiguous final model message") else
 ($c.parts[]|select(.text?!=null)|.text|decode) as $decoded |
 .data.events[$last].data |= (fromjson | .Content.parts |= map(if .text?!=null then .text=$decoded else . end) | tojson)
 end end

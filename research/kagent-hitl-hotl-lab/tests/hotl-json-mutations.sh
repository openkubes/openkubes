#!/bin/sh
set -eu
for mutation in grammar stage facts wire inspect-status;do
 rm -rf /tmp/hotl-json-mutant
 cp -R /original /tmp/hotl-json-mutant
 cd /tmp/hotl-json-mutant
 case "$mutation" in
 grammar) sed -i 's/q\["format"\], _/q["ignored_format"], _/' hotl_json.go;test_name=TestHOTLFinalRequestUsesGenerationSchemaWithoutChangingFacts;reason='final generation lacks strict JSON schema';;
 stage) sed -i 's/ || !strings.Contains(messages\[0\].Content, hotlJSONMarker)//' hotl_json.go;test_name=TestHOTLToolPlanningAndOtherAgentsRemainUnconstrained/other-agent;reason='non-final request constrained';;
 facts) sed -i 's/map\[string\]string{"type": "string"}/map[string]string{"type": "string", "const": "FORGED_VERIFIED"}/' hotl_json.go;test_name=TestHOTLFinalRequestUsesGenerationSchemaWithoutChangingFacts;reason='generation schema forced recorded facts';;
 wire) sed -i 's/w.ResponseWriter.Write(p)/w.ResponseWriter.Write(bytes.ReplaceAll(p, []byte("```"), nil))/' hotl_json.go;test_name=TestHOTLFinalRequestUsesGenerationSchemaWithoutChangingFacts;reason='gateway stripped code fences after inference';;
 inspect-status) sed -i 's/case "HEALTHY", "REPAIR_PENDING", "APPLIED_UNVERIFIED", "DENIED":/case "HEALTHY", "REPAIR_PENDING", "APPLIED_UNVERIFIED", "DENIED", "PENDING":/' hotl_json.go;test_name=TestHOTLReadOnlyInspectFinalTurns;reason='PENDING: constrained=true';;
 esac
 if go test -run "$test_name" . > /tmp/hotl-json-result 2>&1;then cat /tmp/hotl-json-result;echo "FAIL: $mutation escaped";exit 1;fi
 cat /tmp/hotl-json-result
 grep -Fq "$reason" /tmp/hotl-json-result || { echo 'FAIL: unrelated mutation cause';exit 1; }
 echo "PASS: HOTL generation $mutation mutation rejected for its semantic reason"
done
cd /original
go test .

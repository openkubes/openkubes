#!/bin/sh
# Isolated mutations of the host human boundary; never weaken the running UI.
set -eu
for mutation in origin csrf expiry browser-proof native-origin limits duplicates make-data; do
 rm -rf /tmp/operator-ui-mutant
 cp -R /original /tmp/operator-ui-mutant
 cd /tmp/operator-ui-mutant
 case "$mutation" in
  origin)
   sed -i 's/origin != s.config.Origin/false/g' operatorui/server.go
   test_name=TestNativeAgentOriginAndForgedActionsCannotAuthorize/native_iframe
   reason='untrusted operator request accepted'
   ;;
  csrf)
   sed -i 's/if subtle.ConstantTimeCompare(\[\]byte(r.Header.Get("X-Operator-CSRF")), \[\]byte(sess.csrf)) != 1 {/if false {/' operatorui/server.go
   test_name=TestNativeAgentOriginAndForgedActionsCannotAuthorize/no_CSRF
   reason='untrusted operator request accepted'
   ;;
  expiry)
   sed -i 's/!s.config.Now().Before(sess.expires)/false/' operatorui/server.go
   test_name=TestReusableLinkAndOperatorSessionExpiry
   reason='expired operator session accepted'
   ;;
  browser-proof)
   sed -i 's/\[\]byte(s.rememberSignature(payload))/[]byte(sig)/' operatorui/server.go
   test_name=TestBrowserReconnectAcrossRestartRequiresValidProof
   reason='unexpected reconnect decision: got 200 want 401'
   ;;
  native-origin)
   sed -i 's/n.Hostname() != "localhost"/false/' operatorui/server.go
   test_name=TestOperatorHostAndFramingBoundary
   reason='native iframe shares operator cookie host'
   ;;
  limits)
   sed -i 's/c.TTL > 3600/c.TTL > 7200/' operatorui/server.go
   test_name=TestMandateLimitsAndTypedCommandsCannotWiden
   reason='out-of-scope console command accepted'
   ;;
  duplicates)
   sed -i 's/|| keys\[key\]/|| false/' operatorui/server.go
   test_name=TestMandateLimitsAndTypedCommandsCannotWiden
   reason='out-of-scope console command accepted'
   ;;
  make-data)
   sed -i 's/"UI_REQUEST_ID="+id)/"UI_REQUEST_ID="+id, "REASON="+c.Reason)/' operatorui/backend.go
   test_name=TestPrivateJSONProtocolNeverInterpolatesReasonIntoMake
   reason='untrusted text interpolated into make'
   ;;
 esac
 if go test -run "$test_name" ./operatorui > /tmp/operator-ui-mutation-result 2>&1;then cat /tmp/operator-ui-mutation-result;echo "FAIL: $mutation UI mutation escaped";exit 1;fi
 cat /tmp/operator-ui-mutation-result
 grep -Fq "$reason" /tmp/operator-ui-mutation-result || { echo 'FAIL: unrelated operator UI mutation failure';exit 1; }
 echo "PASS: operator UI $mutation mutation failed for its semantic reason"
done
cd /original
go test ./operatorui

# 05 – Hostregistrierung

Nur vertrauenswürdige Linux-Hosts registrieren, die die Infrastruktur‑Bereitschaftsprüfungen bestehen. Ein registrierter Host liefert Kapazität; er ist noch kein Kubernetes‑Knoten. Verwenden Sie im gesamten Leitfaden einen dedizierten Namespace und einen expliziten Management‑Kontext.

## Agent vorbereiten

Beschaffen Sie das OpenKubes‑Agent‑Paket oder die Binärdatei aus dem genehmigten Artefakt‑Set für die Host‑Architektur. Protokollieren Sie den Quell‑Commit, SHA‑256 und die installierte ausführbare Identität. Nutzen Sie die OpenKubes‑Downstream‑Agent‑Release – den Provider und Agent, die aus einer genehmigten OpenKubes‑Revision (Release‑Prozess in [../release.md](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/release.md)) gebaut wurden – und ersetzen Sie keine reine Upstream‑Superbrothers‑Agent‑Build, wenn OpenKubes‑Erweiterungen erforderlich sind. Beachten Sie, dass `v0.6.0` eine OpenKubes‑Release‑Version ist, kein Upstream‑Tag: die festgepinte Upstream‑Basis ist ein Commit, `5ea71bf` (siehe [../../UPSTREAM.md](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/UPSTREAM.md)). Der genaue Downstream‑Verteilungs‑Pfad bleibt der Paketvalidierung unterworfen. Für ein verifiziertes DEB prüfen Sie es mit `dpkg-deb --info "$AGENT_DEB"`, vergleichen Sie dessen SHA‑256 mit dem genehmigten Lock, und installieren Sie es mit `sudo apt install "$AGENT_DEB"` (absoluter Pfad). Starten Sie den Dienst erst, wenn die Einschreibung vorbereitet ist.

## Bootstrap‑Zugangsdaten festlegen

Verwenden Sie Bash und setzen Sie `MGMT_KUBECONFIG`, `MGMT_CONTEXT`, `NS`, `HOST` explizit. Der Namespace muss bereits existieren und der Hostname muss dem vorgesehenen Host entsprechen. Definieren Sie eine Komfortfunktion:

```bash
mg() { kubectl --kubeconfig "$MGMT_KUBECONFIG" --context "$MGMT_CONTEXT" "$@"; }
mg get namespace "$NS"
```

API‑Endpunkt und CA gegen unabhängig genehmigte Werte prüfen. Setzen Sie `APISERVER` auf den host‑erreichbaren TLS‑Endpunkt und `CA_CERT` auf die base64‑kodierten, vertrauenswürdigen CA‑Zertifikatsdaten. Deaktivieren Sie die TLS‑Verifikation nicht. Rendern und prüfen Sie ein Ressourcen‑Objekt pro Host:

```bash
cat <<YAML
apiVersion: infrastructure.cluster.x-k8s.io/v1beta1
kind: BootstrapKubeconfig
metadata:
  name: bootstrap-kubeconfig-${HOST}
  namespace: ${NS}
spec:
  apiserver: "${APISERVER}"
  certificate-authority-data: "${CA_CERT}"
YAML
```

Nach Prüfung das gerenderte Manifest mit dem expliziten Management‑Kontext anwenden. Der Controller erstellt ein Bootstrap‑Token, das 30 Minuten gültig ist. Das Token ist nicht an den vorgesehenen Host oder Namespace gebunden; behandeln Sie es als sensibles Bearer‑Credential.

```bash
umask 077
mg -n "$NS" get bootstrapkubeconfig "bootstrap-kubeconfig-$HOST" \
  -o jsonpath='{.status.bootstrapKubeconfigData}' > bootstrap.conf
test -s bootstrap.conf
```

Übertragen Sie die Datei nur sicher zum vorgesehenen Host, unter Verwendung einer verifizierten SSH‑Host‑Identität oder eines gleichwertigen vertrauenswürdigen Kanals. Committen Sie sie niemals oder fügen Sie sie in Logs ein. Auf dem Host installieren Sie sie mit Modus 0600 unter `/etc/byoh-hostagent/bootstrap-kubeconfig`. Konfigurieren Sie `/etc/default/byoh-hostagent` mit dem vorgesehenen Namespace und der Rolle, z. B. `BYOH_HOSTAGENT_ARGS="--namespace=lab --label=role=worker"`. Aktivieren/starten Sie dann `byoh-hostagent` erst, nachdem der Operator die Einschreibung autorisiert hat.

## Manuelle CSR‑Genehmigung

Wählen Sie `MANUAL_CSR_APPROVAL=enable` bei der Konfiguration des Providers. Prüfen Sie dieses Verhalten vor der Einschreibung. Der CSR‑Name ist `byoh-csr-<namespace>.<hostname>`.

```bash
CSR="byoh-csr-${NS}.${HOST}"
mg get csr "$CSR" -o jsonpath='{.spec.username}{"\n"}{.spec.groups}{"\n"}{.spec.signerName}{"\n"}{.spec.usages}{"\n"}'
mg get csr "$CSR" -o jsonpath='{.spec.request}' | base64 -d | openssl req -noout -text -verify
```

Überprüfen Sie den Anforderer gegen das ausgestellte Bootstrap‑Token, Signierer `kubernetes.io/kube-apiserver-client`, Client‑Authentifizierungs‑Verwendungen, signierte Anfrage, exakten CN `byoh:host:<namespace>:<hostname>`, Organisation `byoh:hosts`, das Fehlen von SANs und die erwartete physische/virtuelle Host‑Identität. Verweigern Sie unerwartete Anfragen. Erst nach dem expliziten Genehmigungs‑Gate darf der autorisierte Administrator `mg certificate approve "$CSR"` ausführen. Kubernetes signiert die genehmigte Anfrage; der Agent speichert seinen privaten Schlüssel und das Zertifikat in `/root/.byoh/config`.

## Kapazität prüfen und Bootstrap‑Zugangsdaten zurückziehen

```bash
mg -n "$NS" get byohosts
mg -n "$NS" describe byohost "$HOST"
```

Bestätigen Sie Namespace, Hostname, Labels, Agent‑Informationen und Netzwerkadressen. Ein nicht zugewiesener Host hat kein `spec.byoMachineRef`. Entfernen Sie die temporäre Bootstrap‑Kubeconfig vom Host und vom Operator‑Staging‑Bereich, wenn sie nicht mehr benötigt wird; löschen Sie sie über die autorisierte Lebenszyklus‑Verwaltung und verifizieren Sie die Token‑Secret‑Widerrufung sowie die Abschluss‑Finalizer. Überspringen Sie keinen hängenden Finalizer. Eine Verlängerung erfordert neue Bootstrap‑Zugangsdaten und einen Agent‑Neustart gemäß dem dokumentierten aktuellen Modell.

## Fehlerbehebung und Sicherheitsgrenzen

Untersuchen Sie `systemctl status byoh-hostagent`, `journalctl -u byoh-hostagent`, CSR-Bedingungen und ByoHost-Ereignisse. Prüfen Sie die Uhrzeitsynchronisation, den TLS-Endpunkt, die Einzigartigkeit des Hostnamens und die Ablaufzeit des Tokens, bevor Sie einen erneuten Versuch starten. Löschen Sie keine bestehenden Host-Anmeldeinformationen und melden Sie einen angeschlossenen Host nicht als Routine-Reparatur erneut an. Host-Agenten laufen als root und die derzeit dokumentierte RBAC erlaubt umfangreiche Secret-Lesezugriffe; Namespaces stellen keine Mandanten-Sicherheitsgrenzen dar. Das Entfernen lokaler Anmeldeinformationen widerruft kein zuvor ausgestelltes Zertifikat. Verwenden Sie ausschließlich vertrauenswürdige Hosts.

Referenz: [Host-Registrierung und Berechtigungen](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/host_registration.md).

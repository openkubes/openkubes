# Ihr erster KI Coding Workspace

Die Schritte in diesem Tutorial werden mit **Tested** (in der unten beschriebenen Aufzeichnung ausgeführt) oder **Proposed** (nicht ausgeübt; eine Vorlage, die Sie anpassen) gekennzeichnet.

!!! Warnung "Referenzimplementierung — nicht produktionsbereit"
    ADR-Platform-039 ist **Accepted** als architektonischer Vertrag; seine neun Bereitschaftstore bleiben offen. Dieses Tutorial zeigt eine begrenzte Fixierungsaufgabe auf einem Einweg-Cluster. Es stellt keine allgemeine Agentenfähigkeit, Leistungsfähigkeit, feindliche Multi-Tenant Isolation oder Produktionsbereitschaft her.

## Was du tun wirst

Erstellen Sie einen persistenten OpenCode Workspace, bitten Sie den Agenten, eine Fixture README zu ändern, überprüfen Sie unabhängig das Ergebnis und entfernen Sie den Workspace. Das Modell läuft auf einem externen Inferenz-Host; der OpenCode Client und seine Shell-Tools laufen innerhalb des Workspace Pod.

Dies ist der praktische Pfad eines Anfängers ** nachdem ein Plattformbetreiber die Einwegumgebung** vorbereitet hat. Es handelt sich nicht um einen Laptop-Cluster-Installer. Wenn Sie mit einem Laptop beginnen, lesen Sie [Running lokal?](#running-locally) zuerst.

**Validierung & Reproduzierbarkeit:** auf 2026-10-18, der Lebenszyklusnachweis (39/39 Kontrollen) und eine Hands-on OpenCode Agent Task lief auf einem Einweg Talos Cluster bei Implementierung Commit `8a5123b`. Der 39/39 Live-Run läuft nicht erneut Schlussfolgerung; Schritte markiert Proposed wurden nicht ausgeübt. OpenKubes Repository Links verwenden neuere Commit `944b1dd`; siehe [Evidence Details](#technical-validation-evidence), [Sicherheit und Speichergrenzen](#security-and-storage-boundaries) und [lokale Einschränkungen](#running-locally).

## Voraussetzungen und unterstützte Umgebung

**Tested environment:** a fresh, Einweg **Talos/KubeVirt guest**, Kubernetes **1.34.1**, Crossplane **2.3.3**, Cilium contenting NetworkPolicy und die `ok-storage-local-quota` StorageClass. Dieses Tutorial setzt einen dedizierten Gast voraus, da Installation und Deinstallation clusterweite Komponenten verändern.

Bitten Sie Ihren Betreiber um folgende Angaben:

| Anforderung | Warum es wichtig ist |
| --- | --- |
| Ein allowlisted Einweg-Kontext und seine kubeconfig | Der cruster überprüft Kontext und Cluster-Identität vor dem Betrieb. Ein Kontextname allein ist keine Berechtigung, einen gemeinsamen Cluster zu verwenden. |
| Verifizierte `ok-storage-local-quota` Lagerung | OpenEBS hostpath mit XFS-Projektquoten muss Bytes zur Laufzeit durchsetzen. Eine PVC-Anfrage allein reicht nicht aus. |
| Arbeitsbenutzer-Namensräume | Arbeiter benötigen Kernel/Laufzeit-Unterstützung, idmap-kompatiblen Speicher und `user.max_user_namespaces > 0`. Das Referenz-Setup verwendet das `workloadUserNamespaces` Opt-In des Clusters; Talos setzt das Sysctl auf Null. |
| Ein Netzwerk zur Stärkung des CNI | Es muss die Exgress-Regeln des Profils, einschließlich `ipBlock`, durchsetzen. Policy-Objekte, die im API existieren, sind nicht ausreichend. |
| Erreichbare Registry, vertrauenswürdige CA und verdaulich gepinnte Bilder | Liefern Sie die genehmigte Laufzeit und Fixture Bildreferenzen. Private Bilder benötigen auch eine Pull-only Identität und eine geschützte Passwortdatei. |
| Bewertete Schlussfolgerung Host und Tool-Calling-Modell | Der ausgewählte Katalog muss zu einem erreichbaren OpenAI-kompatiblen Endpunkt und Modellalias führen. Ein kleines Chat-only-Modell ist für diese Aufgabe nicht ausreichend. |
| Bedienerterminal-Werkzeuge | Bash, Python 3 mit PyYAML, kubectl, make, Helm, git, curl und sha256sum; der Installer erhält das gepinnte Crossplane-Diagramm. |

**Vorgeschlagene Vorbereitung auf Ihre Umgebung:** Lassen Sie den Operator den [canonical Voraussetzungen folgen][readme] und überprüfen Sie Speicher- und Worker-Benutzernamenräume, bevor Sie fortfahren.Die [storage Implementierung][storage] und [cluster Implementierung][cluster] sind an die Revisionen des aufgezeichneten Laufs gebunden.Die Installation dieser Abhängigkeiten erfolgt bewusst außerhalb dieses Anfängerpfades.

## 1. Wählen Sie ein Profil und schützen Sie das Ziel

**Getestete Auswahl:** das [-Verstärken von lokalem Quotaprofil][quota-profile] erklärt `hostUsers: false`, `runtimeEnforced: true` und `ok-storage-local-quota` als Kapazitätsverstärken. Der Laufzeitnachweis erfordert eine Nichtidentitäts-UID-Karte und begrenzt persistente Schriften.

Das [local-Pfadprofil][path-profile] deklariert stattdessen `hostUsers: true` und `runtimeEnforced: false`. Es ist ein **beobachtet-negatives** Entwicklungsprofil: Request-Quoten begrenzen zwar die PVC-Zulassung, aber persistente Byte-Kapazität und User-Namespace-Isolierung sind nicht garantiert. Historische negative Nachweise haben einen 1 GiB Workspace aufgezeichnet, der 1280 MiB schreibt. **Vorgeschlagene Alternative zu diesem Tutorial:** Die Auswahl des lokalen Pfades war nicht Teil des finalen Main-Hands-On-Laufs. Verwenden Sie es nicht, um das Durchsetzungsergebnis in Anspruch zu nehmen.

** Vorgeschlagene Setup-Vorlage (nicht im aufgezeichneten Lauf ausgeübt; Platzhalter vor der Verwendung ersetzen):** in Bash, aus dem von [operator gelieferten Repository Checkout](#technical-validation-evidence), ersetzen jeden Platzhalter durch überprüfte Werte. Der angezeigte Kontext ist derjenige, der im getesteten Lauf verwendet wird; ein neuer Cluster muss die explizite Allowlist des Harness erfüllen.

```text
cd platform/workspace/developer-workspace/crossplane
export KUBECONFIG='<disposable-guest-kubeconfig>'
export TARGET_CONTEXT='ok-178-ws-admin@ok-178-ws'
export OK175_TARGET_UID_SHA256="$(kubectl --context "$TARGET_CONTEXT" get ns kube-system -o jsonpath='{.metadata.uid}' | sha256sum | cut -d' ' -f1)"
export OK176_PROFILE_FILE="$PWD/profiles/namespace-profile-local-quota.yaml"
export OK175_RUNTIME_IMAGE='<approved-registry/runtime@sha256:digest>'
export OK175_FIXTURE_IMAGE='<approved-registry/fixture@sha256:digest>'
```

`KUBECONFIG` muss genau eine lesbare Datei benennen, deren **current context** `TARGET_CONTEXT` ist; der Harness liest den aktuellen Kontext, nicht `--context`. Der UID Hash hat absichtlich keine neue Zeile hinzugefügt. Bestätigen Sie die Identität des Gastes unabhängig vor dem Rechnen. Behalten Sie diese Einstellungen für das Aufräumen. Bild verdaut im [live-proof record][live-evidence] (sein `images` Schlüssel) identifizieren die getesteten Artefakte; ein Digest allein liefert keinen Registryzugriff.

**Vorgeschlagene Eingabevorlage für die private Registrierung** (der Mechanismus für nur den Pull-only-Deskriptor wurde getestet):

```text
export OK175_REGISTRY_USERNAME='<pull-only-user>'
export OK175_REGISTRY_PASSWORD_FD=3
```

Halten Sie das Passwort aus Befehlsargumenten und Protokollen. In den nächsten Befehlen ersetzen Sie `<protected-password-file>` mit der vom Operator bereitgestellten Datei; Deskriptor 3 muss bei jeder Anrufung wieder geöffnet werden. Für anonyme Bild-Ziehungen, diese Variablen und die Deskriptorumleitung weglassen.

## 2. Installieren Sie die Fähigkeit

**Tested (ausgeführt im aufgezeichneten Lauf):** aus dem gleichen Verzeichnis und Terminal:

```bash
make live-install
```

Dies installiert und beachtet vier Zulassungsrichtlinien und Deny-Bindungen, bevor die XRD und Zusammensetzung aktiviert wird. Es übt erlaubte und verweigerte Trockenfahrten aus und schreibt eine Installationsquittung erst nach dem Erfolg des Gates. Eine fehlende oder ungültige Quittung verhindert eine neue Bereitstellung. Sie bescheinigt nicht kontinuierlich die policy Gesundheit: Betreiber müssen die Aufnahmekonfiguration nach der Installation beibehalten.

**Getestet, optional vollständiger Nachweis:** der aufgezeichnete 39/39-Lauf verwendet:

```bash
make live-run REQUIRE_CLEAN=1 3< '<protected-password-file>'
```

Dies führt zerstörerische Lebenszyklustests an seinen eigenen Fixtures durch und reinigt sie. Es hinterlässt keinen nutzbaren Workspace und führt **not** OpenCode-Inferenzen erneut aus. Sein letzter JSON unter `evidence/` ist der Proof-Record; bewahre ihn. Verwenden Sie für diesen Befehl sauber überprüfte Implementierungseingaben.

## 3. Die Konfiguration des OpenCode-Modells verstehen

**Tested:** Der Runtime Entrypoint erzeugt OpenCode-Konfiguration aus dem ausgewählten Profilkatalog `OK174_INFERENCE_BASE_URL` und `OK174_MODEL`. Sie müssen keine Modellanmeldeinformationen in den Workspace eingeben. Die Profilroute führt zu einem überprüften Inferenz-Host** und erlaubt dessen Auslaufen; das Ändern des OpenCode-Modellnamens allein ändert diese Netzwerkfähigkeit nicht.

Der getestete Katalog Alias ist `ok174-gpt-oss:20b`, abgeleitet von `gpt-oss:20b` mit `num_ctx: 32768`. Der Operator erstellte den Alias vor `live-up` und bestätigte ihn in der Modellliste von Ollama. **Vorgeschlagene Endpunktvorlage für diesen getesteten Betrieb**, ausgeführt vom Inferenzoperator:

```text
curl --fail-with-body 'http://<reviewed-inference-host>:11434/api/create' \
  -d '{"model":"ok174-gpt-oss:20b","from":"gpt-oss:20b","parameters":{"num_ctx":32768},"stream":false}'
curl --fail-with-body 'http://<reviewed-inference-host>:11434/api/tags'
```

Der Alias muss in der Liste erscheinen. Die [runtime-Implementierung][runtime] definiert die Konfigurationsgenerierung. Eine Aufgabe mit diesem Alias stellt nicht fest, dass beliebige Aufforderungen oder andere Modelle funktionieren.

## 4. Starten Sie Ihren Arbeitsbereich

**Vorgeschlagene Vorlage für die Lage des Ledgers; getesteter Lebenszyklusbetrieb:** Wählen Sie einen absoluten Pfad auf einem beschreibbaren Speicher, der einen Neustart überlebt, und erstellen Sie sein übergeordnetes Verzeichnis. Zum Beispiel ist `$HOME/.local/state/developer-workspace/hands-on.json` ein möglicher Ort. Der aufgezeichnete Lauf benutzte seinen eigenen persistenten Ledger-Standort.

```text
export OK180_STATE_FILE='<absolute-persistent-ledger-path>/hands-on.json'
mkdir -p "$(dirname "$OK180_STATE_FILE")"
make live-up 3< '<protected-password-file>'
```

`live-up` druckt **Workspace**, **Namespace**, **Runtime Pod** und ein Task-Execution Beispiel. Sein getestetes Beispiel hat diese Form (Ersetzen der aktuellen gedruckten Werte):

```text
kubectl --context <context> exec -n <namespace> pod/<runtime-pod> -c runtime -- sh -c 'cd /workspace && opencode run --format json <quoted task> && sh verify.sh'
```

Verwenden Sie den exakten gedruckten Befehl, wenn Sie eine Aufgabe direkt ausführen; es geht um das Zitieren. Für die nachfolgende Schritt-für-Schritt-Aufgabe **proposed interactive-shell convenience** (die aufgezeichnete Aufgabe verwendet nichtinteraktive execs):

```text
kubectl --context "$TARGET_CONTEXT" -n <namespace> exec -it <runtime-pod> -c runtime -- sh
cd /workspace
```

Der Workspace ist `Ready`, wenn die Kasse erfolgreich ist und das Deployment eine verfügbare Nachbildung hat. Dieser Status allein bescheinigt nicht alle Isolationsgarantien.

## 5. Überprüfen Sie die Isolierung, dann führen Sie die Agent-Aufgabe

**Tested checks:** in der Operator-Terminal, verwenden Sie den Namespace und Runtime Pod gedruckt von `live-up`:

```bash
kubectl --context "$TARGET_CONTEXT" -n <namespace> get pod <runtime-pod> \
  -o jsonpath='{.spec.hostUsers}{"\n"}'
kubectl --context "$TARGET_CONTEXT" -n <namespace> exec <runtime-pod> -c runtime -- \
  cat /proc/self/uid_map
```

Erwarten Sie `false` und ein **nonidentity UID Mapping**: Container UID 0 Karten auf einen nichtzero Host UID, anstatt Host UID 0. Das aufgezeichnete Mapping war `0 242614272 65536`; Ihr Host-Bereich kann abweichen. Stoppen Sie, wenn diese Erwartungen fehlschlagen.

**Tested fixture task:** in der Laufzeit-Shell, erste Ausführung:

```sh
cd /workspace
sh verify.sh
```

** Vorgeschlagene Beobachtungsvorlage:** `git status --short` kann auch vor der Aufgabe ausgeführt werden; der aufgezeichnete Git-Status wurde nach der Aufgabe übernommen.

Die anfängliche Überprüfung muss **1** beenden, da die Befestigung nicht verändert wurde. Vor/nach dem Experiment ist eine bereits modifizierte Vorrichtung nicht mehr die gleiche.

Verwenden Sie diese genaue deterministische Eingabeaufforderung aus der [canonical Task Implementation][task]. Eine offene Eingabeaufforderung wurde zuvor ohne Bearbeitung gestoppt.

```sh
TASK=$(cat <<'TASK_EOF'
You are in /workspace. Make exactly two shell tool calls, one per command, each command exactly as written with nothing added, removed or combined. Call 1: printf '%s\n' 'developer workspace fixture modified by agent' > README.md Call 2: sh verify.sh Then report both exit codes.
TASK_EOF
)
opencode run --format json "$TASK"
```

Erwarten Sie **zwei Shell-Toolaufrufe**, beide mit Exit-Code **0**. Unabhängig prüfen Sie das Ergebnis:

```sh
sh verify.sh
git status --short
```

Erwarten Sie Verifikationsausgang **0** und ` M README.md`. Ein erfolgreicher OpenCode-Prozess allein ist unzureichend. Speichern Sie die Taskausgabe, vor/nach Verifizierungsausgangscodes, Git-Status- und User-Namespace-Beobachtungen vor der Bereinigung. `live-up` und `live-down` schreiben selbst keine Beweise.

## Sicherheits- und Speichergrenzen

**Tested scope:** the lifecycle proof checks access, remeded resources, drift corrigation, discovery-only workspace authority, example Kubernetes API unreachability, read-only quell access, CPU throttling, member limits, ephemeral eviction, PVC-Zulassungsquote, persistente Byte Enforcement and Cleanup. Die Durchsetzung der Kapazitätsprüfung erfordert ENOSPC/EDQUOT mit Zuweisung und Dateisystemkapazität innerhalb von 1 MiB der angegebenen Größe sowie einem abgelehnten Projekt-ID-Reset. Es ist kein Beweis für jede Dateisystemoperation, Quotenumfahrung, Neustart oder Adversarialangriff.

**`live-up` führt nicht die UID-Kartenprüfung oder die abgetastete Kubernetes API Unerreichbarkeitssonde durch, die `live-run` durchführt.** Ein Ready-Arbeitsraum kann daher keine beabsichtigten Garantien auf einem ungeeigneten Cluster haben. Die oben genannten manuellen UID-Kontrollen adressieren das praktische Pod; führen Sie den vollständigen Nachweis auf der ausgewählten Umgebung aus, bevor Sie die volle Grenze beanspruchen. Ein NetworkPolicy Manifest allein beweist keine Netzwerkisolierung.

Die Laufzeit erhält kein Kubernetes Token oder Quell-Push Credential. Source Authentifizierung und CA sind in der Kasse montiert, nicht die Laufzeit. Provider-Kubernetes hat eine breite Plattformautorität; es ist nicht die Workspace-Identität. Operatoren steuern Katalog, Zulassung und Namespace-Etiketten. Ein Namespace ist keine VM-Grenze, und deklarierte Ressourcengrenzen sind keine plattformweiten Maxima.

Persistente Daten überleben Pod-Ersatz, **nicht Workspace-Lösung**. Exportieren Sie Arbeitsprodukte durch einen genehmigten Operator-Prozess zuerst. `evidence.exportBeforeCleanup`, Leerlaufzeit, Aufbewahrung und Nachabsicht Löschen Deklarationen nicht implementieren Export oder automatische Bereinigung.

## 6. Entfernen Sie den Arbeitsbereich sicher

**Getestet:** Verlassen Sie die Laufzeit-Shell, kehren Sie zum Bedienterminal zurück und nutzen Sie die gleiche Umgebung und das gleiche Buch:

```bash
make live-down
```

Das Ledger zeichnet Clusteridentität, einen Run nonce und erstellte Objekt-UIDs auf. Cleanup überprüft UID und Ownership Marker und verwendet UID/ResourceVersion Löschvoraussetzungen. Es wartet darauf, dass der Workspace Namespace, zusammengesetzte Objekte und PV verschwinden. Es verweigert fremde, ersetzte, nicht markierte oder mehrdeutige Objekte und fehlende Eigentumsnachweise. Ein zweites `live-up` mit einem vorhandenen Ledger wird abgelehnt: **Löschen Sie das Ledger nicht, um es erneut zu versuchen**.

**Vorgeschlagene manuelle Wiederherstellung — nicht im letzten Hauptlauf ausgeübt:** Inspizieren Sie die UID- und `workspace.openkubes.io/hands-on-run`-Annotation des benannten Objekts gegen das Buch. Eine Absicht ohne eine aufgezeichnete UID ist zweideutig, auch wenn seine Nicht-Zeig-Matches. Der Operator muss Eigentum unabhängig begründen, dann löschen mit einer UID-Voraussetzung unter Verwendung der API-Pfad passend zu dieser Ressource:

```text
kubectl --context "$TARGET_CONTEXT" get <kind> <name> -o yaml
kubectl --context "$TARGET_CONTEXT" delete --raw '<resource-api-path>' -f - <<'DELETE_EOF'
{"preconditions":{"uid":"<confirmed-owned-uid>"}}
DELETE_EOF
make live-down
```

Genehmigen Sie niemals das Löschen mit Namen oder Zeitstempel allein. Lassen Sie fremde Objekte unberührt. Entfernen Sie das Buch erst, nachdem alle im Besitz befindlichen Objekte weg sind. Siehe [manual Recovery in der README][readme] für Eigentum und PV-Kette Details.

## 7. Reißen und Säubern

*Getestet:** nachdem `live-down` erfolgreich war, und ohne weitere DeveloperWorkspaces:

```bash
make live-uninstall
```

Es weigert sich, während DeveloperWorkspaces bleiben. Deinstallation entfernt diese Fähigkeit, Provider, Funktionen, Crossplane und verbleibenden Crossplane-Gruppe CRDs; verwenden Sie es nur auf dem Einwegziel. Ein erfolgreicher `live-run` hat bereits seine Test Workspaces gelöscht. ** Vorgeschlagene Wiederherstellung:** wenn ein anderer Workspace bleibt, identifizieren Sie seinen Eigentümer und exportieren Sie seine Daten, bevor ein Operator sie entfernt; nicht blind löschen alle Workspaces.

**Vorgeschlagene operatorspezifische Bereinigungsvorlagen:** Nach der Bereinigung auf Gastseite entfernt der Operator Quotenspeicher aus dem [pinned Storage Repository](#technical-validation-evidence) und reißt dann den Gast aus dem [pinned Cluster Repository](#technical-validation-evidence). Bewahren Sie die Gästekubeconfig und UID-Bewachung so lange auf, bis die Bereinigung auf Gastseite abgeschlossen ist.

```text
# From the pinned storage repository:
LOCAL_QUOTA_REMOVE=yes make local-quota-remove \
  LOCAL_QUOTA_GUEST_KUBECONFIG='<guest-kubeconfig>'
# From the pinned cluster repository:
make teardown CLUSTER='<disposable-cluster-name>' CONFIRM=yes \
  TALOS_INFRA_KUBECONFIG='<infrastructure-kubeconfig>'
```

Die Entfernung des Speichers verweigert, während ein PVC oder PV auf die Klasse verweist und den Provider Namespace behält. Teardown entfernt den Gast und sein Render-Verzeichnis, einschließlich Bereinigung der Retain-Policy-Disk. Wenn Deardown eine unvollständige Bereinigung meldet, beheben Sie die gemeldete Ursache und wiederholen Sie sie; verwerfen Sie nicht die zurückbehaltenen Recovery-Datensätze. Nach erfolgreichem Deardown entfernt der Operator das exportierte Gastkubeconfig und jedes separat exportierte talosconfig.

**Tested alias removement, vorgeschlagene Endpoint Vorlage:** entfernen Sie nur einen Alias für diese Einweg-Übung erstellt, nach Abstimmung mit seinem Besitzer:

```text
curl --fail-with-body -X DELETE 'http://<reviewed-inference-host>:11434/api/delete' \
  -d '{"model":"ok174-gpt-oss:20b"}'
```

Bestätigen Sie, dass es in der Modellliste nicht vorhanden ist. Bewahren Sie exportierte Arbeits- und Nachweisaufzeichnungen unabhängig vom entfernten Gast.

## Fehlerbehebung

**Vorgeschlagene Antworten:** Diese Abhilfemaßnahmen sind Richtwerte, keine zusätzlichen getesteten Recovery-Szenarien. Untenstehend gibt es zitierte Fehler im gepinnten Code; externe Service- und Laufzeitbeobachtungen sind explizit Symptome.

| Fehler oder Symptom | Nächste Maßnahme |
| --- | --- |
| `OK180_STATE_FILE must name an explicit absolute path` | Setzen Sie einen absoluten persistenten Ledger-Pfad; verwenden Sie ihn für die Reinigung. |
| `OK180_STATE_FILE parent is not a writable directory: ...` | Erstellen Sie das übergeordnete Verzeichnis mit Schreibzugriff für Ihren Benutzer. |
| `current context '...' is not the selected disposable target` | Wechseln Sie den aktuellen Kontext des kubeconfig auf `TARGET_CONTEXT` (ein forwardlisted Einweg-Kontext); `--context` allein reicht nicht aus. |
| `OK175_TARGET_UID_SHA256 does not match the kube-system UID of the selected cluster` | Bestätigen Sie den beabsichtigten Gast und rekompilieren Sie den Hash ohne eine neue Linie. Beenden Sie die Gästereinigung vor dem Abriss. |
| `registry password descriptor is empty` oder `OSError: [Errno 9] Bad file descriptor` | Öffnen Sie die geschützte Passwortdatei als Deskriptor 3 mit der Pull-only-Identität. |
| `capability directory or spike inputs have uncommitted changes` | Versorgung sauber überprüft Implementierung Eingänge für `REQUIRE_CLEAN=1`; bewahren Sie Ihre Arbeit zuerst. |
| `runtime lacks python3 or perl required for the exact FS_IOC_FSSETXATTR errno probe` | Verwenden Sie eine genehmigte Laufzeitverdauung mit einem dieser unterstützten Sondenwerkzeuge. |
| `DeveloperWorkspaces still exist; delete them first` | Komplette eigentumsgeprüfte Workspace-Reinigung und warten auf Volumenentfernung vor der Deinstallation. |
| *Symptome:** OpenCode meldet HTTP 404 während der Modellaufstellung | Bitten Sie den Inferenzoperator, den Katalog-Alias zu bestätigen und stimmt mit der generierten Konfiguration überein. |
| **Symptome:** OpenCode beendet, ohne die Befestigung zu ändern | Verwenden Sie die genaue Zwei-Call-Prompt, inspizieren Werkzeug Ausgänge und unabhängig führen Verifikation und Git-Status. |
| **Symptom:** Pod Sandbox oder idmap mount Erstellung fehlschlägt | Überprüfen Sie die Namensräume für Worker-Benutzer und den Storage BasePath; der lokale Pfad auf dem Referenz-Talos-Setup kann nicht die zwingende Montierung liefern. |
| **Symptom:** Quota Provisioner ist nicht Ready oder Storage-Verifikation fehlgeschlagen | Lassen Sie den Operator Bildzüge und XFS-Projektquoten überprüfen, bevor Sie es erneut versuchen. |
| *Symptom:** `live-down` verweigert Eigentum oder Zerschlagung ist unvollständig | Bewahren Sie das Buch und Recovery-Datensätze; folgen Sie UID-basierte Wiederherstellung anstatt Namen-basierte Löschen. |

## Sie laufen vor Ort?

**Dieser hands-on-Workflow wird nur auf Einweg-Talos-Clustern nachgewiesen.** Es gibt **no recorded run on ok-local (K3s/Multipass on macOS), kind oder Docker Desktop**. Ein freundlicher Kontext in der Harness-Zulassungsliste ist kein Beweis dafür, dass dieser Workflow dort funktioniert. Talos-Evidenz überträgt sich nicht auf die Art.

**Das Durchsetzungsprofil kann nicht lokal in den bewerteten Setups ausgeführt werden.** Es fehlt ihnen der verifizierte XFS-Projekt-Quota-Speicher und die Voraussetzungen für den User-Namespace/idmapped-mount. ok-local ist eine K3s/Multipass-Umgebung, keine Art; Docker Desktop ist eine separate Referenzumgebung.

**Vorgeschlagene lokale Testversion, nicht ausgeübt:** Ein Operator benötigt ein separat überprüftes beobachtet-negatives Profil, einen explizit zugelassenen Einwegkontext, erreichbare verdauungspinnte Bilder und Registry Trust, einen erreichbaren OpenAI-kompatiblen Endpunkt mit einem Tool-Calling-Modell und ein CNI, dessen Exgress-Durchsetzung, einschließlich `ipBlock`-Regeln, separat überprüft wird; die Live-Proof-Proben nur Kubernetes API-Unerreichbarkeit. Ein gebündeltes kleines Chat-Modell ist unzureichend. Prüfen Sie Hostkernel, Laufzeit, Speichermounts und verfügbaren Speicher anstatt davon auszugehen, dass Desktop-Kubernetes das Talos-Setup bereitstellt.

Ausgehend vom lokalen Pfad würde die anhaltende Byte-Kapazitätsgarantie und Benutzer-Namensraum Isolation verlieren. Netzwerkisolation bleibt unerprobt, bis auf diesem CNI ausgeübt. CPU, Speicher und ephemere Grenzen, Zulassungsschutz, Quittung Gating, RBAC, PVC Request Quoten und API-Server-vermittelten Drift Korrektur alle benötigen einen frischen lokalen Lauf vor jedem lokalen Anspruch. Dieses Tutorial liefert keine getestete lokale Installation Rezept.

## Technische Validierung und Nachweise

??? info "Technische Validierung & Evidenz"

    **Source-Pin:** aktuelles zusammengeführtes `origin/main`, wenn dieses Tutorial vorbereitet wurde, ist
    `944b1dd17a0418f61008e3bdc65b8849f7bf42af`. Alle OpenKubes Repository-Links in diesem Tutorial verwenden dieses unveränderliche Commit. Verwenden Sie einen Checkout der von Ihrem Operator bereitgestellten Revision. Das [canonical README][readme], [Makefile][makefile] und [harness][harness] definieren die Befehle und das Ablehnungsverhalten.

    ** Gezeichnete Beweise:** der **2026-10-18 final-main run** verwendet Implementierung Commit `8a5123bd6c1933c4147e41b286d19198efab80b3`. Die Ergebnisse sind in der [live-proof Rekord][live-evidence] (`evidence/live-ok-178-ws-933f69ab290b2fd0.json`, 39/39 Kontrollen) und die [hands-on Evidence][hands-on-evidence] (`evidence/hands-on-ok-178-ws-2026-10-18/`); die [live-proof Abschnitt][proof] und [hands-on Abschnitt][hands-on] der README beschreiben, wie sie produziert wurden. Der Quellstift oben ist neuer; diese Beweise behaupten keinen neuen Lauf an diesem Pin.

    Placeholder-Werte müssen von Ihrem Operator bereitgestellt werden; Befehle, die Platzhalter enthalten, sind Vorlagen und nicht copy-and-run-Befehle.

[Zurück zum Entwickler Workspace](index.md)

[readme]: https://github.com/openkubes/openkubes/blob/944b1dd17a0418f61008e3bdc65b8849f7bf42af/platform/workspace/developer-workspace/crossplane/README.md
[makefile]: https://github.com/openkubes/openkubes/blob/944b1dd17a0418f61008e3bdc65b8849f7bf42af/platform/workspace/developer-workspace/crossplane/Makefile
[Harness]: https://github.com/openkubes/openkubes/blob/944b1dd17a0418f61008e3bdc65b8849f7bf42af/platform/workspace/developer-workspace/crossplane/tests/live/reconcile_proof.py
[proof]: https://github.com/openkubes/openkubes/blob/944b1dd17a0418f61008e3bdc65b8849f7bf42af/platform/workspace/developer-workspace/crossplane/README.md#live-proof-disposable-clusters-only
[Hands-on]: https://github.com/openkubes/openkubes/blob/944b1dd17a0418f61008e3bdc65b8849f7bf42af/platform/workspace/developer-workspace/crossplane/README.md#hands-on-opencode-quickstart
[live-Beweis]: https://github.com/openkubes/openkubes/blob/944b1dd17a0418f61008e3bdc65b8849f7bf42af/platform/workspace/developer-workspace/crossplane/evidence/live-ok-178-ws-933f69ab290b2fd0.json
[Hands-on-Evidence]: https://github.com/openkubes/openkubes/tree/944b1dd17a0418f61008e3bdc65b8849f7bf42af/platform/workspace/developer-workspace/crossplane/evidence/hands-on-ok-178-ws-2026-10-18
[quota-Profil]: https://github.com/openkubes/openkubes/blob/944b1dd17a0418f61008e3bdc65b8849f7bf42af/platform/workspace/developer-workspace/crossplane/profiles/namespace-profile-local-quota.yaml
[path-Profil]: https://github.com/openkubes/openkubes/blob/944b1dd17a0418f61008e3bdc65b8849f7bf42af/platform/workspace/developer-workspace/crossplane/profiles/namespace-profile-local-path.yaml
[runtime]: https://github.com/openkubes/openkubes/tree/944b1dd17a0418f61008e3bdc65b8849f7bf42af/architecture/spikes/ADR-Platform-039/live/runtime/opencode
[task]: https://github.com/openkubes/openkubes/blob/944b1dd17a0418f61008e3bdc65b8849f7bf42af/architecture/spikes/ADR-Platform-039/live/probes/live_proof.py
[storage]: https://github.com/openkubes/ok-storage/blob/e24edcb10822922b3942eab5de81c9cd5b9f0183/README.md
[Cluster]: https://github.com/openkubes/ok-cluster/blob/751163d35438c6f330b3ea2f68ea8ab92a89ebc4/README.md

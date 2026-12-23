# OK-81 — Central Keycloak: technisches Bereitstellungsdokument (Phase 1)

> **Sprachenkonvention:** EN ist maßgeblich für dieses Projektarchiv, passend
> `docs/ok-shared-onboarding-guideline.md`.

**Status:** Phase 1 wurde auf `ok-shared` ausgeführt. Dieses Dokument enthält die **Entscheidungen und ihre
Gründe**; maßgeblich für alles andere, unter `platform/identity/keycloak/`,
**`PHASE1-RUNLOG.md`** (was lief, was es zurückgab, jeder Fehler gefunden, indem es läuft), die **`Makefile` +
`tooling/`** (die Prozedur — jeder Schritt unterhalb von Karten zu einem Ziel) und **`values-ok-shared.yaml`**.

**Scope:** erhalten Keycloak läuft und verifiziert auf `ok-shared`. Kein Eintritt, kein TLS, keine cert Entscheidung, kein Reich
für einen echten Verbraucher. Dieses Dokument trifft keine architektonischen Entscheidungen — diejenigen, die in **ADR-Platform-020** leben
(Shared Platform Services) und **ADR-Platform-019** (Profil-lokale Identität Präzedenzfall); es liegt auf einer Ebene
unten bei Implementierungsprofil und Provider-Werten. **Aufgaben:** Jira **OK-81**.

---

## 0. Arbeitsabläufe kopieren und ändern

Alle Änderungen werden in lokalen Klonen auf einem Zweig vorgenommen und von PR geliefert: Nichts wird auf einem Cluster von Hand bearbeitet,
Nichts ist direkt an `main` gebunden, und wer eine Änderung schreibt, ist nicht die Person, die es genehmigt.
repos wichtig: **`openkubes`** (Eigentümer der Fähigkeit: Werte, Datenbank, Vertrag, Gate, Tooling, Runbooks) und
*`ok-cluster`** (Verbraucher: der Installer und sein `ok-keycloak.ref` Pin, nur Phase 2).

**Das Keycloak-Diagramm ist eine lokal angepinnte Arbeitskopie** bei `<workspace>/keycloak`, **abgelöst am Tag
`keycloakx-7.2.2`** (verifizierte `name: keycloakx`, `version: 7.2.2`, `appVersion: 26.6.4`), also Werte sind
erstellt gegen die realen Vorlagen und jedes gerenderte Feld ist inspizierbar, bevor etwas erreicht ein
cluster; `require-chart` erzwingt das genaue Tag und lehnt ein geändertes Laufzeitdiagramm ab.
und es muss von Bulk-Update-Routinen ausgeschlossen werden, und auf einem Windows-Montage es braucht
`git config core.filemode false`.

**Der Klon ist beschnitten, und nicht für Ordnung:** vorgelagerte Schiffe die **legacy Wildfly Chart** neben dem aktuellen
eins, also `helm install ./keycloak/charts/keycloak` ist ein Wort entfernt von dem Diagramm, das wir absichtlich abgelehnt haben.
Es geht, mit `charts/mailhog` und vorgelagerten CI/Governance/Release Sanitär. **Tept:** `values.schema.json`
(helm validiert unsere Werte gegen sie auf jeder `template`/`install` — eine kostenlose Korrektheitsprüfung), `LICENSE`,
und `.git`, die das Tag ansteckt und Provenienz beweist. Der Klon liest sich daher per Design verschmutzt.

**Unsere Änderungen sind Werte, keine Diagrammbearbeitungen**, und kein Diagramm wird verkauft — weder vorhandene Fähigkeit tut dies
(`VaultInstance` Pins `vault` 0.30.1, `OpenWebUIInstance` Pins `open-webui` 15.2.0, beide als Referenz).
Vorlage, die wirklich nicht ausdrücken kann, was wir brauchen, wird zu einem expliziten minimalen Gabeldelta, getrennt argumentiert,
zu den Kosten ADR-019's "Fork Maintenance"-Dokumente.

---

## 1. Ziel — Cluster und Namespace

| | Wert | Warum? |
|---|---|---|
| **Cluster** | **`ok-shared`** | Behoben durch ADR-020 §2. ok-mgmt steuert Cluster, ok-shared dient ihnen; Teil A.1 der Richtlinie verbietet gemeinsame Dienste auf ok-mgmt. Verifiziert live: 4/4-Knoten Ready, Talos v1.9.5, k8s v1.34.1. |
| *Namensraum** | *`keycloak`** für Keycloak und seine Datenbank | De facto convention ist *namespace = service name* (`vault`, `ingress`, `cert-manager`, `monitoring`, `open-webui`); `NAMING.md` setzt keine Namensraum-Regel, so dass das bestehende Muster regiert. Die DB ist Keycloaks Privatstaat, kein gemeinsamer Service, also hält Co-Locating Secret, PVC und Pods unter einem Explosionsradius und später ein NetworkPolicy. Der CNPG *operator* bleibt in `cnpg-system` – einem Cluster-Skopierer, lassen Sie seine eigene Konvention in Ruhe. |
| ** Explizit NICHT** | der Namespace `vault` | Es enthält Live-ADR-025-Material (`vault-server-tls`, die CA-Emittenten, die `IngressRouteTCP`). Das Schreiben von Identitätsobjekten war Risiko #7 und wird durch Aufschieben von Eindringen vermieden. |

---

## 2. Versionen — gepinnt, gegen die Quelle repo verifiziert

| Bauteil | Stift | Verifiziert |
|---|---|---|
| Helm-Diagramm | `keycloakx` **7.2.2** | Letztes Tag in `codecentric/helm-charts` (Standard-Zweig `master`, nicht archiviert, aktualisiert 2026-07-20). |
| Keycloak-Bild | `quay.io/keycloak/keycloak` **26.6.4**, gebunden **durch Verdauung** | Diagramm `appVersion: 26.6.4`; `image.digest` ist ein erstklassiges Diagrammwert, so dass das Verdauen des Pinnings keine Vorlagenhacks erforderte. Behoben und in den Werten übergeben, so dass sich das Tag nicht bewegen kann. |
| Abbildungsquelle | **Ortspfad** `<workspace>/keycloak/charts/keycloakx` | Aus der beschnittenen Arbeitskopie am Tag `keycloakx-7.2.2` installiert, zum Zeitpunkt der Installation nicht abgeholt — der Baum wird gerendert und überprüft, der Baum wird angewendet. |
| PostgreSQL | *16.10**, durch Verdauen, über CloudNativePG | Nicht `16.2` (Version des RMF-Komparators). CNPG 1.30 unterstützt **14–18**, also ist 17 verfügbar, wenn wir weniger zukünftige größere Upgrades bevorzugen; 16 ist der konservative Pick gegen Keycloak 26. Eine bewusste Wahl, nicht driften. |
| CNPG-Betreiber | **1.30.x** | Unterstützt Kubernetes **1.34** (unsere), 1.35, 1.36 und PostgreSQL 14–18. Herausgegeben 2026-06-29, EOL ~Dez 2026 – benötigt innerhalb von sechs Monaten einen Upgradeplan. 1.29.x deckt auch 1.34 ab, altert aber 2026-09-29 aus. |

* Abgelehnt, mit Gründen aufgezeichnet, so dass es nicht wieder besucht wird:** `codecentric/keycloak` (Legacy Chart — README Staaten
*"Es wird nicht mehr gepflegt"*, AppVersion `17.0.1-legacy`, hängt von Bitnami PostgreSQL 10.16.2); Bitnami
Diagramme im Allgemeinen (nach Aug-2025 `bitnamilegacy` Bildhosting); der Keycloak Operator für v1
(`KeycloakRealmImport` erzeugt nur, versöhnt sich nie und ist hier nicht mehr lieferbar, da `provider-kubernetes`
kein ok-shared ProviderConfig); rohe Manifeste.

---

## 3. Diagrammwerte — die Voreinstellungen, die überschrieben werden müssen

Lesen Sie von `keycloakx` 7.2.2 `values.yaml` und seine `statefulset.yaml`, nicht aus dem Speicher; die angewandte Datei ist
`values-ok-shared.yaml` und was folgt, ist *warum* jedes Override existiert.

| Wert | Voreinstellung des Diagramms | Unsere, und warum |
|---|---|---|
| `http.relativePath` | `/auth` (*"für Rückwärtskompatibilität"*) | **`/`** — allein gelassen erben wir das Präfix der RMF-Ära `/auth` in einen brandneuen Plattformendpunkt |
| `proxy.mode` | `forwarded` → `KC_PROXY_HEADERS` | **`xforwarded`** — `forwarded` ist der RFC 7239 Header; **Traefik sendet `X-Forwarded-*`**. Harmlos während wir portieren, falsch der Moment eintritt landet, so beheben Sie es jetzt |
| `dbchecker.enabled` | `false` | **`true`** — warten Sie auf PostgreSQL statt Crash-Looping in Bereitschaft; die Reihenfolge Disziplin ADR-025 Kriterium 7 explizit für VSO-before-Helm |
| `command` | `[]`, also gibt der StatefulSet **no `command` und kein `args` an allen** | **`kc.sh start --http-port=8080`** — ansonsten läuft der Container den bloßen Eintrag des Bildes aus und startet nie den Server. Erforderlich, nicht optional. Wir lassen die `--hostname-strict=false` von README weg, da `KC_HOSTNAME` explizit ist und die Voreinstellung die sicherere Haltung ist; sein `KEYCLOAK_ADMIN*`-Beispiel ist veraltet und prädiert den `KC_BOOTSTRAP_ADMIN_*`-Umname |
| `serviceAccount.automountServiceAccountToken` | `true` | *`false`** – Keycloak ruft die Kubernetes API nie auf |

**Zwei Bilder Schiff hier und beide sind durch Verdauung pinned:** `quay.io/keycloak/keycloak` und die `dbchecker` init
container `docker.io/busybox` - Pinning nur das erste würde ein ungepinntes Bild in der Veröffentlichung hinterlassen.
`helm template` gegen den lokalen Pfad ist ein exakter Trockenlauf; führen Sie ihn vor jeder Installation aus.
Sache, die ADR-024 interessiert: **`KC_DB_PASSWORD` als `secretKeyRef`, nie ein wörtliches**.

* Zwei Ports, nicht austauschbar:** `http` **8080** dient der Realm- und Adminkonsole, `http-internal` **9000**
Gesundheit und Metriken (auf einen Management-Port in Keycloak 25+ verschoben); Weiterleitung des falschen liest sich als "Keycloak is
"gebrochen".

**Kapazität — fester als es aussieht.** Jeder Ok-Shared Node weist **1950m CPU und ~3.3–3.4 GiB Speicher** und
Drei der vier haben auch eine Vault Raft-Pod, so dass die gewählten Grenzen nehmen etwa ** Hälfte eines Knotens CPU und 45% von
sein Gedächtnis** — einmal akzeptabel, *nicht* dreimal über, was der praktische Fall gegen drei CNPG-Instanzen ist
unabhängig vom ADR-019-Argument. **Kapieren Sie den JVM-Heap explizit:** Keycloak sizes it as a percentage of the
Container-Grenze, also ein fehlendes Limit bedeutet Größe gegen Knotenspeicher und ein OOM-Kill unter Last. Postgres bekommt
explizite Requests/Limits; unset auf einem 3.4 GiB-Knoten ist, wie das Vault Quorum ausgeräumt wird.

**Admin Bootstrap — das Diagramm drahtet nichts für Sie.** Es hat keinen Admin-Block überhaupt, also mit nur Datenbank und
hostname Werte setzen die StatefulSet Renders **keine Admin-Umgebungsvariable jeglicher Art** und "loggen Sie sich ein als
Bootstrap admin" wäre unmöglich. Beglaubigungen gehen durch `extraEnv` (die voll akzeptiert
`valueFrom`/`secretKeyRef`-Einträge) oder `extraEnvFrom`; das Konto wird **once, aus einer leeren Datenbank** erstellt.

### 3.1 Der temporäre Admin, und warum er tatsächlich ersetzt werden muss

Loggen Sie sich ein, während der Bootstrap admin die Konsole sagt: *"Sie sind als temporärer Administrator angemeldet.
Sicherheit, erstellen Sie ein permanentes Admin-Konto und löschen Sie das temporäre."* Dieses Banner ist die Annahme
Signal — unmittelbar nach der Installation vorhanden, **gone** am Ende von Schritt 5.

**Was treibt es - verifiziert, nicht abgeleitet.** Keycloak stempelt das Bootstrap-Konto mit dem Benutzerattribut
**`is_temporary_admin: ["true"]`** und rendert das Banner für jeden, der es hält; live lesen, `master` genau gehalten
ein Benutzer, `admin`, trägt es. So **das Löschen des markierten Kontos ist der einzige ehrliche Fix**: das Attribut ist
Keycloaks eigener Bericht über die Herkunft dieses Glaubensbekenntnisses und das Abstreifen dämpft das Banner beim Wechsel.
nichts anderes — der Server hört auf, eine wahre Tatsache über sich selbst zu melden, und der Trail liest sich als Bootstrap-Konto
mit einer handbearbeiteten Flagge. Berücksichtigt und abgelehnt aus diesen Gründen. Eine Umbenennung macht es auch nicht klar — die
Attribut folgt dem Konto, nicht dem Namen.

**Benutzernamen — das permanente Konto ist `admin`, und der temporäre besitzt bereits diesen Namen.**
`KEYCLOAK_ADMIN_USERNAME` fährt sowohl den gesäten `username` als auch `KC_BOOTSTRAP_ADMIN_USERNAME`, so dass die temporäre
admin wird erstellt *as* `admin`. Benutzername sind einzigartig pro Reich, und die sichere Reihenfolge (erstelle permanent → verifizieren →
*dann* temporär löschen) muss beides auf einmal existieren — so dass die Cutover befreit den Namen durch Umbenennung der temporären
für die Sekunden vor dem Löschen auf `bootstrap-admin`. Diese Umbenennung benötigt `editUsernameAllowed`, die
`master` Schiffe als `false` und die `username` schreibgeschützt markiert ** auch im admin REST API**, nicht nur
self-service: ein umbenennen gibt `400 error-user-attribute-read-only` zurück, bis es eingeschaltet ist.
Umbenennungen, dann stellt und liest es wieder – auch auf dem Misserfolgspfad, so dass ein abgebrochener Lauf das Reich nicht mehr verlassen kann
permissiv, als es gefunden wurde.

**Die Nutzung des vorhandenen KV-Pfads ist beabsichtigt.** Ein separater `…/keycloak/admin-permanent`-Pfad war der erste
Design und ist schlimmer: das Konto heißt `admin` in jeder Weise, und die `VaultStaticSecret` →
`keycloak-admin` → `make verify`-Kette liest bereits `…/keycloak/admin`. Schreibt das permanente Credential
Es stößt seine Version und lässt jeden Verbraucher arbeiten; ein zweiter Weg bedeutete eine zweite VSS und eine veraltete
Erster.

**Rotation — die beiden Anmeldeinformationen verhalten sich anders, und Vault kann überhaupt keine von ihnen drehen.** Das **admin
account** ändert sich nur durch Keycloaks eigene API oder Konsole, Vault aktualisierte danach als Escrow: **changing
Der Vault-Wert allein ändert niemals ein vorhandenes Keycloak-Konto**, weil es in der Datenbank und dem
bootstrap Variablen werden nur gelesen, wenn kein Admin existiert. Die **Datenbankrolle** ist das Gegenteil — aber nur
weil `spec.managed.roles[].passwordSecret` verdrahtet ist; **ohne** bedeutet Drehen quiescing Keycloak,
`ALTER ROLE … PASSWORD`, schreiben den gleichen Wert auf Vault, dann neu starten. Schritt 5 Elemente 5–6 üben beide.

### 3.2 TLS-Form – entschieden: Passthrough, Keycloak dient seinem eigenen Zertifikat

Gestellt statt offen gelassen, weil es Werte bestimmt und daher welche Phase 2 Pins.
Erreichbarkeit für Ok-Shared ist **192.168.100.207:443** (MetallLB auf dem *infra* Cluster) → Traefik →
**TLS passthrough** an den Dienst. Keycloak folgt diesem Pfad, genau wie Vault es bereits tut: TLS ist
Ende-zu-Ende, ohne Klartext Hop in ok-shared. Drei Folgen, keine davon kosmetische:

**Getestet auf ok-shared, nicht nur entschieden** (2026-08-03). Ein Zertifikat wurde ausgestellt von
`ClusterIssuer/ok-shared-internal-ca`, montiert und Keycloak aufgezogen
`http://0.0.0.0:8080` ** und** `https://0.0.0.0:8443`. Ein Client, der SNI `keycloak.ok-shared.internal` verwendet
und die interne CA erhielt `http=200` auf dem Entdeckungsdokument mit `ssl_verify_result=0` /
`Verify return code: 0 (ok)`. So funktioniert ein Passthrough-Backend, und die Zertifikatsgeschichte ist gelöst.
Die Konfiguration wurde anschließend zurückgerollt, weil Phase 1 keinen Ingress hat; drei Befunde überleben es:

- ** Server aktivieren TLS kippt den MANAGEMENT-Port auch auf HTTPS** — das Protokoll sagt
  `Management interface listening on https://0.0.0.0:9000`. Die Gesundheitssonden des Diagramms sprechen HTTP zu
  dieser Port, so dass sie scheitern und die Kapsel wird nie bereit. `http.internalScheme: HTTPS` ist der Knopf,
  und es ist leicht zu vermissen, weil nichts davon Sonden erwähnt.
- **Discovery beworben `issuer: http://localhost:8080/realms/master` während der Bedienung über HTTPS.**
  Das ist die `KC_HOSTNAME` Kupplung sichtbar gemacht: kein OIDC Client würde es akzeptieren.
  obligatorisch, nicht kosmetische.
- **Keycloak dient beiden Protokollen auf einmal**, so dass die Migration statt zu schneiden inszeniert werden kann:
  HTTPS hinzufügen, dann `KC_HOSTNAME` umdrehen und den Konformitäts-Ursprung neu bearbeiten, dann die Route hinzufügen.

1. **Keycloak braucht ein eigenes Serverzertifikat** — jetzt trivial, von
   `ClusterIssuer/ok-shared-internal-ca`, mit SAN `keycloak.ok-shared.internal`. Das Diagramm hat keine
   `tlsSecret`-Wert, so ist es wie Vault verdrahtet: Montieren Sie das Zertifikat Secret durch `extraVolumes` und
   Punkt `KC_HTTPS_CERTIFICATE_FILE`/`KC_HTTPS_CERTIFICATE_KEY_FILE` darauf. `service.httpsPort` ist
   bereits `8443`.
2. **`proxy.mode: xforwarded` muss REMOVED werden, und diese ist sicherheitsrelevant.** §3 setzt es, weil
   Eine *zerstörende* Kante sendet `X-Forwarded-*`. Unter Passthrough tut nichts – also vertraut denen
   Header lassen jeden Client seine eigene scheinbare Quelle IP, Protokoll und Host. Die Phase-1
   Überbrückung ist korrekt für Phase 1 und falsch der Moment Passthrough Lands; es invertiert.
3. *`KC_HOSTNAME` wird `https://keycloak.ok-shared.internal`**, was mit dem
   Port-Forward Ursprung der Phase-1-Konformität Suite hängt von. `require-values-contract` behauptet, dass
   Kopplung bewusst, so ändert es sich damit, nicht vorher.

**Nicht in der Phase 1** angewendet, und das ist der Punkt, um es niederzuschreiben: Phase 1 hat keinen Eintritt durch
Entscheidung, und der aktuelle verifizierte Fluss hängt von `http://localhost:8080` ab. Umsetzung TLS jetzt würde
ein funktionierendes, verifiziertes System ohne Nutzen zu brechen.

** Eine Spannung, die in einem ADR gelöst werden soll, nicht hier.** ADR-010s "Standard `Ingress` +
`ingressClassName: ok-ingress`" liest sich als Kante *Termination*, während die tatsächliche Erreichbarkeit der Plattform
ist passthrough — das braucht einen Traefik `IngressRouteTCP`, genau die Sache ADR-019 §5 zeichnet als
Übergangsprofil Schulden. Vault ist bereits in dieser Position. Entweder ADR-010 beherbergt Passthrough
für TLS-empfindliche Backends, oder Keycloak endet am Rand und divergiert von Vault. Das ist ein
architektonische Entscheidung und dieses Dokument macht keine.

---

## 4. Reihenfolge

Jeder Schritt ist ein Makefile-Target (`make help`), jeder benannt seine eigene Überprüfung. Stoppen Sie beim ersten Fehler.
order ist nicht ordenbar — jeder Schritt verbraucht, was der vorherige produziert. **Step 0** (`baseline`) fängt
Vault's Gesundheit und Zertifikat als eine bekannte gute Referenz; nichts in der Phase 1 sollte Vault berühren, das ist
Genau, warum es sich lohnt zu haben. **Step 1** (`install-vso`) *erzählt zuerst* — jedes vorhandene
`VaultConnection`/`VaultAuth`/`VaultStaticSecret` — weil der Start des Bedieners alles auf einmal versöhnt
und eine nicht leere Liste ändert den Plan.

**Wem das PostgreSQL-Passwort gehört — aufgelöst. Vault besitzt den gewünschten Wert; PostgreSQL bleibt die Laufzeit
Behörde, die es validiert.** Ein Geheimnis, `keycloak-db`, materialisiert von VSO als `kubernetes.io/basic-auth`,
an drei Stellen und nirgendwo sonst verdrahtet: CNPG Bootstrap (`initdb.owner`/`initdb.secret.name`), CNPG laufend
(`spec.managed.roles[keycloak].passwordSecret` — **ohne dies, Änderung des Vault-Wertes später nicht
Drehen Sie die Rolle**), und Keycloak (`database.existingSecret`). Verwenden Sie **not** auch CNPG erzeugt
Anwendung Secret, und tun **nicht** lassen CNPG und VSO beide verwalten es — VSO besitzt es, CNPG liest es; wenn sie
Das Symptom ist `password authentication failed` und `CrashLoopBackOff`. Daher ist der CNPG-Cluster
erstellt *nach* existiert das Geheimnis: sein Bootstrap verbraucht es.

**Schritt 2 — Anmeldeinformationen über den Vault-Pfad (entschieden).** Keine Handeinstellung: Keycloak ist die erste echte
Verbraucher der scoped sading Identität OK-115 geliefert, und Hand-Saatung würde eine unberücksichtigte verlassen
Der Präsident. - Nach der Tagesordnung folgt die gemeinsame Aussprache über:

* Zwei Identitäten, nicht eine.** `seedRoles` gewährt ** nur schreiben**, absichtlich, so VSO kann nicht lesen, was die
seeder schreibt — ein `VaultStaticSecret`, der vom Sämann unterstützt wird, synchronisiert sich nie. Der `VaultConfig` muss *auch*
mit einem normalen `roles[]`-Eintrag versehen, der **read** auf `secret/data/ok-shared/keycloak/*`, gebunden an eine
dedizierte VSO-Lesegerät SA. Diese Spiegelung der geteilten `ok-obs-verify` verwendet (`sa-obs` liest, `vault-seed-obs`
zur Erzeugung der Ausgangsdaten).

1. **Identitäten zuerst:** Namespace, ein dedizierter **Reviewer** SA mit `system:auth-delegator`, der **Saater**
   SA und einen separaten **VSO-Reader** SA — vor dem XR, so TokenReview Fähigkeit und Identitäten existieren, und
   mit VSO bereits läuft, so dass kein CR sitzt inert. Verwenden Sie **nicht** die Vault-Diagramm `vault-server-binding` als
   der Gutachter: ADR-025 will eine dedizierte Kategorie-A Identität. **Der Gutachter JWT ist nicht automatisch** —
   Kubernetes 1.34 erzeugt kein langlebiges SA-Token Secret und ohne einen **jeden** Seher und VSO-Login
   bei TokenReview fehlschlägt und als politisches Problem darstellt, ist es nicht; erstellen Sie eine explizite
   `kubernetes.io/service-account-token` Secret kommentiert `kubernetes.io/service-account.name`. Eine projizierte
   stattdessen Token? Dieser Cluster setzt ein **10-Mindestminimum** durch: `--duration=300s` liefert ein leeres Token,
   vorher als verlorene Politik falsch gelesen.
2. ** Anwenden der `VaultConfig` XR** auf ok-mgmt mit der ok-shared CA, dem Rezensenten JWT ref, **und beide** a
   `seedRoles`-Eintrag für `appName: keycloak` und den obigen gelesenen `roles[]`-Eintrag. **Dieser Zielwert ist ok-mgmt und
   ist privilegiert: `--dry-run=server` zuerst, Überprüfung, ausdrückliche Genehmigung vor der realen Anwendung – jedes Mal.**
   Es ist der eine Schritt, der in die Live-Vault andere Cluster bereits abhängig von schreibt.
   Konvergenz, nicht für den Antrag auf Rückkehr**: die XR *und* der Anbieter-Vault verwalteten Ressourcen müssen berichten
   `Ready=True` **und** `Synced=True`, weil das Säen gegen eine unkonvergente Auth-Halterung verwirrend fehlschlägt.
3. *Säge wie der Seher SA**, nie in argv, mit einem Create/Update-Write — **nie `kv patch`**, das ist
   read-modify-write und der Seher hat keine gelesen. Verwenden Sie `options.cas=0`, so dass das Schreiben ist ein atomares erstellen eher
   dann erzeugen Sie `VaultConnection`/`VaultAuth` und beide `VaultStaticSecret`-Objekte und
   warten Sie auf einen **current** erfolgreichen Sync (siehe das Gate unten).

   > **Der abgeleitete Policy-Glob erfordert einen Subpfad.** Die Zusammensetzung emittiert
   > `path "secret/data/<cluster>/<app>/*"` und `…/keycloak/*` stimmen nicht mit `…/keycloak` überein.
   > ersten Versuch schrieb an die App root und bekam eine flache `permission denied`, die identisch mit einem aussieht
   > falsch konfigurierte Rolle. Ein Sub-Pfad pro Consumer Secret, Mapping 1:1 auf die Kubernetes Secrets:
   > `…/keycloak/admin` → `keycloak-admin`, `…/keycloak/db` → `keycloak-db`.

* Schritt 3's Datenbank** ist eine `Cluster`, `instances: 1`, PostgreSQL 16, `storageClass: local-path`, explizit
Lagerung/Anfragen/Grenzen, Bootstrapping aus dem bereits materialisierten** `keycloak-db` Secret. `local-path` ist
`WaitForFirstConsumer` mit Rückforderung **`Delete`** — ein gelöschtes PVC zerstört den Reichzustand, weshalb das Backup
Schritt ist nicht optional. **Schritt 4 installiert aus dem lokalen Diagramm Pfad**, nie eine Registrierung holen, so dass der genaue Baum
gerendert und überprüft wird der Baum angewendet; Herkunft ist das Tag `keycloakx-7.2.2` erzwungen durch
`require-chart`, plus die in den Werten gebundenen Verdauungen.

**Das Tor zwischen ihnen — behaupten die richtige Bedingung auf dem rechten Objekt**, weil ein Warten auf das falsche
Zustand ist schlimmer als keine Wartezeit. Jeder `VaultStaticSecret`: `SecretSynced=True` **für den aktuellen
`metadata.generation`**, mit dem erwarteten Ziel Geheimnis und Schlüssel — nicht nur geheime Existenz, und nicht ein
Stale Erfolg einer früheren Generation. Dann die CNPG `Cluster`: `Ready=True`, nicht pod Bereitschaft.

**Die drei Start-Order-Ausfälle sind alle wiederherstellbar**, und entscheidend keine schafft einen Admin gegen die
Falsches Credential. Ein **missing** Secret gibt `CreateContainerConfigError` — kein Keycloak-Code läuft, Datenbank
unberührt. Ein **falsches Passwort** startet, versagt DB-Auth und Crash-Loops; es kann weder migrieren noch erstellen
Bootstrap-Admin, weil es nie eine Sitzung bekommt, und Erholung braucht die Pod **recreated**, da
Secret-backed env vars aktualisieren nicht in einem laufenden Container. **Postgres akzeptieren noch keine Verbindungen**
Selbstheilung auf CNPG Bereitschaft. Eine halb angewandte Migration ist ein anderer Modus – sie braucht eine Verbindung, um erfolgreich zu sein
und *dann* versagen die Migrationsmitte — und deshalb existiert der Backup-Schritt.

**Step 5 — Funktionsverifizierung über `kubectl port-forward`** (das eigene Muster der Richtlinie für
Central Grafana: *"Port-Forward für jetzt; Ingress pro ADR-010 ist ein Follow-up"*):

1. Entdecker-Dokument diente und seine `issuer` entspricht `KC_HOSTNAME` genau — die Kontrolle, dass eine
   falsche Hostname/Proxy-Konfiguration früh. In Phase 1 ist dieser Wert *is* `http://localhost:8080`, weil
   der Hafenvorwärts ist der einzige Weg, und ein unter einem anderen Ursprung ausgestelltes Zeichen wäre eine Lüge;
   `require-values-contract` behauptet die Werte und das Port-Forward-Abkommen, und `verify` weigert sich zu laufen, wenn
   etwas anderes hält bereits den Port. Ändern dieses auf den realen Hostnamen ist Teil der ingress Arbeit,
   Hier gibt es keine Lösung.
2. Admin-Konsole erreichbar; melden Sie sich mit dem Bootstrap-Admin an und **erfassen Sie, dass das temporäre Admin-Banner
   angezeigt** — es ist der Vorzustand des Elements 5 und kann nicht als entfernt behauptet werden, wenn nie beobachtet vorhanden.
3. Ein **neutraler Conformance-Reich** und vertraulicher Client — nicht `ok2-rmf`, dessen Kubeconfig TLS fehlschlägt
   Verifizierung heute, und eine Repo-Vorlage ist keine Bestätigung der Umleitungs-URIs eines Live-Clusters.
4. **Zulassungscode + PKCE** enden mit erwarteten Forderungen — die Garantie, die ein zentrales IdP rechtfertigt,
   die Kunden-Zertifikate allein nicht beweisen — dann gewährt ein Kunde-Zertifikate, deren JWT prüft gegen
   die angekündigte JWKS. Dann starten Sie die Keycloak pod, und die Datenbank pod: Reich und Client überleben beides.
5. **Permanent-Admin-Cutover – das Banner muss weg sein** (`make admin-cutover`).
   trägt `is_temporary_admin` und besitzt den gewünschten Namen; benennt ihn um (§3.1); erstellt `admin` mit dem `master`
   die Rolle des Bereichs `admin`; **verifizieren vor allem destruktiv** — authentifiziert, kann Reiche auflisten, trägt keine
   temporäre Flagge; **escrow zu `…/keycloak/admin` und melden Sie sich mit dem materialisierten Secret** an; nur dann
   das temporäre Konto mit dem eigenen Token des ständigen Admins zu löschen, damit seine Macht durch den Akt bewiesen wird;
   Schließlich `master`-Benutzer durchsetzen == `[admin]`, kein Konto trägt die Flagge, und das alte Passwort wird abgelehnt.

   **Escrow vor dem Löschen, nicht nach** — tragend. Die erste Implementierung escrowed zuletzt; eine falsche
   Behauptung abgebrochen, und das generierte Passwort existierte nirgendwo aber ein Arbeitsverzeichnis des Skripts
   cleanup trap gelöscht, Sperren der Konsole aus. Mit Escrow zuerst, der schlimmste Fall eines späteren Ausfalls ist ein
   Halbfertigschnitt, in dem **beide** Konten noch funktionieren. Zwei Details, die zu Fehlschlägen geführt haben:
   ein abgelehntes Passwort geben Antworten **`400` mit `error=invalid_grant`**, nicht `401` (401 ist *Client*
   Authentifizierungsfehler); und Arbeitsverzeichnisse mit generierten Anmeldeinformationen dürfen nicht
   automatisch gelöscht. **Break-Glas** (`make recover-admin`) ist Keycloaks eigener `kc.sh bootstrap-admin user`-Lauf
   innerhalb der Live-Pod — ein frischer temporärer Admin direkt in die Datenbank geschrieben, kein Neustart, kein Datenverlust,
   password escrowed *before* existiert das Konto. Es benötigt `KC_HTTP_PORT`/`KC_HTTP_MANAGEMENT_PORT` überschrieben
   oder der Teilserver, den er startet, trifft `Address already in use`. Was es erzeugt, ist selbst temporär, also
   Auf die Erholung folgt immer ein Cutover.
6. ** Rotationslebenszyklus — ausgeübt, nicht beschrieben** (`make rotation-test`), weil die §3.1-Asymmetrie ein
   behaupten, bis es einmal gescheitert ist und Erfolg hat. Das **admin-Konto**: drehen Sie durch Keycloak's
   API → neue Werke, frühere abgelehnt; dann die beiden Negative, die das Argument tragen — die Vault-materialisierte
   Secret hält immer noch den **alten** Wert und **nicht mehr authentifiziert**, und einen Wert geschrieben auf **Vault
   allein** authentifiziert sich nicht, während Keycloak nur das akzeptiert, was sein eigener API-Satz ist — dann
   konvergieren und re-verify über das Geheimnis. Die **Datenbank Rolle**: schreiben Sie an `…/keycloak/db` → warten auf die
   Destination Secret → behaupten CNPG mechanisch versöhnt, auf
   `status.managedRolesStatus.passwordStatus.keycloak.resourceVersion` **Advancing** → `psql` akzeptiert die neue
   value und **refuses** das alte → neu erstellen die Keycloak pod → Ready, discovery served, admin login funktioniert.
   Secret-backed env vars ändern sich nicht in einem laufenden Container, so dass der Neustart das Credential beweist
   arbeitet für den *Verbraucher* und nicht nur für `psql`.

   Zwei Tore, die nach rechts schauen und nicht sind: **`SecretSynced=True` kann keine Drehung** — nach einem Vault
   die VSS-Generation zu schreiben ist unverändert, also ist sie *bereits* wahr und sagt nichts über den neuen Wert aus;
   Vergleichen Sie stattdessen den Wert des Ziels Secret (im Vergleich, nie durch Drucken einer Seite).
   **behauptet, der Grund, nicht nur der Fehler** — ein unerreichbarer Server und ein abgelehntes Passwort beide scheitern, so
   die Datenbank negativ erfordert den Fehler, `password authentication failed` zu enthalten.

** Schritt 6 — die Vault-Nachprüfung.** Schritt 0-Sonden erneut ausführen und den Anspruch teilen, da "der Vault-Basiswert
unverändert" ist auf gefährliche Weise zweideutig. **Reachability und TLS müssen unverändert sein** —
`vault.ok-shared.internal` löst immer noch auf Vault's eigenes Zertifikat (nicht Traefik's), SNI Route Matching,
authentifizierte Gesundheitsantwort; Phase 1 fügt keine Route hinzu, also sollte dies ein No-Op sein und ein No-Op eigentlich
ausgeführt ist der einzige Weg, um es anzugeben. Aber **Vault Konfiguration ist bewusst NICHT unverändert**: Schritt 2
fügt die `auth/kubernetes/ok-shared`-Halterung, die `okvc-ok-shared-keycloak-seed`-Richtlinie, einen `AuthBackendRole` hinzu
und KV-Einträge unter `secret/data/ok-shared/keycloak/`. Zählen Sie diese auf und behaupten **nichts anderes** geändert —
Keine bereits bestehende `okvc-*`-Richtlinie, kein anderer Cluster-Mount, keine `ok-admin`/`ok-config-automation`-Richtlinie — Konflattieren der beiden lässt eine echte Regression verbergen
hinter einer grünen Erreichbarkeitsprüfung.

---

## 5. Rückschlag

`helm uninstall`, löschen Sie die CNPG `Cluster`, dann den Namensraum. Das PVC ist `reclaim: Delete`, also **realm
Zustand wird zerstört** — akzeptabel in Phase 1, gerade weil es noch keinen echten Verbraucher gibt.
ok-shared wird berührt: keine CA, kein Emittent, keine Traefik Route, kein Vault Objekt. VSO und der CNPG Operator bleiben
(Additive Controller); VSO erst entfernen, nachdem nichts anderes bestätigt wird, hängt davon ab.
hält den Ok-mgmt-Rezensenten JWT, `VaultConfig` XR, Vault auth/policies/roles und KV-Einträge — so a
rekonstruiert wieder verwendet die bestehende Admin-Credential statt Präge ein, was bedeutet, dass es mit einem
*vorübergehend* admin und benötigt den Step-5 Cutover-Re-Run.

---

## 6. Beabsichtigt nicht in Phase 1

Benannt mit seinem eigentlichen Blocker, weil "nicht in Phase 1" den Unterschied zwischen *kann noch nicht* und *haven't* verbirgt.

| Verleumdet | Blocker — auf Ok-Shared überprüft |
|---|---|
| Ingress + TLS (Standard `Ingress`, `ingressClassName: ok-ingress` pro ADR-010 — **nicht** ein Traefik `IngressRoute`, das ADR-019 §5 als Übergangsprofilschuld registriert) | Der Mechanismus ist bereit: IngressClass `ok-ingress` (Traefik) existiert. Die Zertifikatshälfte ist jetzt **gelöst**: `ClusterIssuer/ok-shared-internal-ca` existiert und ist `Ready` ("Signing CA verifiziert") Wiederverwendung der CA ADR-025 bereits etabliert, anstatt eine zweite Vertrauenswurzel zu prägen, und eine Sonde Zertifikat für `keycloak.ok-shared.internal` wurde von der `keycloak` namespace und verifiziert, um es zu verketten. Was immer noch blockiert ist **DNS nur**: nichts unter `.internal` resolves. Erreichbarkeit selbst ist in Ordnung und ok-shared führt bewusst keine MetalLB für sich – externe Kunden kommen an **192.168.100.207:443** (MetallLB auf dem *infra*-Cluster) → Traefik → TLS Passthrough, so ein `<pending>` LoadBalancer IP auf ok-shared wird eher als gebrochen erwartet. Namen werden für den Moment an diese IP gebunden; die Folge ist **OK-57**, dessen reale Reichweite die Multus/vSwitch-Schnittstelle ist, die `.internal` Namen erreichbar — für die API-server Pfad ein CoreDNS `hosts` Der Eintrag auf ok-mgmt genügt und wartet nicht darauf. Die Durchlaufform und ihre Wertefolgen werden in § geregelt3.2 |
| Metrikenschrotten | Keycloak dient bereits Metriken auf 9000, und es gibt keinen lokalen `monitoring`-Namensraum ** durch Design** — zentrale Überwachung ist die **`ok-observability`** Fähigkeit. Dies ist also eine Registrierung gegen den Vertrag dieser Fähigkeit, nicht ein Stack zum Aufstehen hier, und `ok-observability/AGENTS.md` bindet jede Änderung an sie (`make verify`, `make conformance` **und** `make evidence` bevor Sie etwas vorschlagen) |
| Das OK-Cluster-Installationsprogramm, sein Makefile-Ziel und `ok-keycloak.ref` | Nichts auf der `openkubes`-Seite wird noch zusammengeführt und `.ref` pinnt eine *konsumierte Revision*, so dass dies nicht geschrieben werden kann, bevor die Fähigkeit landet. `ok-observability.ref` ist das zu kopierende Muster. |
| Ein echter Verbraucherbereich | Noch hat kein Konsument gefragt; der Konformitätsbereich beweist die Ströme, ohne einen zu erfinden. |
| Zentrales OIDC-Default-on in einem pro-Cluster-Stack | ADR-020 §4 erfordert Opt-in; Änderung ist ein Vertragskontakt, der eine ADR-Änderung benötigt |

**Undone eher als blockiert — nichts externes fehlt für diese:**

- **`pg_dump`-Backup und ein Wiederherstellungsbohrer** — `pg_dump` ist bereits in der CNPG-Pod, also keine neue Abhängigkeit, und es
  ist die höchste Wertlücke: Das PVC ist `reclaim: Delete` und dieses Dokument nennt das Backup "nicht optional".
- *Die Verkabelung des Bootstraps muss eingestellt werden** — `extraEnv` trägt immer noch `KC_BOOTSTRAP_ADMIN_*` und
  `require-values-contract` behauptet, dass sie vorhanden sind, also würde eine leere Datenbank wieder einen temporären Admin prägen,
  genau das, was §3.1 entfernt hat. Werte + Vertragsänderung + Helm-Upgrade, mit `recover-admin` als Fluchtluke.
- *Brute-force protection** — `master` berichtet über `bruteForceProtected: false`; eine Domäneneinstellung.
- **NetworkPolicy** — Cilium ist vorhanden und der Namespace hat eine Arbeitslast plus seine Datenbank, so dass die Richtlinie ist
  klein, aber es kann lautlos brechen VSO und CNPG-Verkehr und braucht einen eigenen Prüfschritt.

Das Diagramm auch Schiffe Gateway API `HTTPRoute` Unterstützung und eine Konsole-only Route, erinnernswert für ADR-010
v2 — ADR-019 §5 flaggt Gateway API bereits als Cleaner, der für das Pfadumschreiben geeignet ist.

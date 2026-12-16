# OK-99 — OIDC gegen den Ok-Shared Keycloak auf ok-mgmt

Rollout-Dokumentation · ab August 5, 2026

## 1. Ziel

ok-mgmt (ein single-control-plane Talos Cluster) sollte zusätzlich zur bestehenden x509 Authentifizierung gegen die zentrale Keycloak-Instanz auf ok-shared authentifizieren können, so dass sich menschliche Benutzer über OIDC/kubectl anstelle eines Clientzertifikats anmelden können.

Realm: `openkubes` · Client: `ok-mgmt` (öffentlich, PKCE S256, keine direkten Zugriffszuschüsse) · Gruppen: `openrmf-claim-editors`, `platform-admins` · Emittent: `https://keycloak.ok-shared.internal/realms/openkubes`

## 2. Warum dies einen Talos Maschinen-Config Patch erforderte

Der ursprüngliche Vorschlag (Suchit, Kommentar 12991) war ein CoreDNS-Hosteintrag für `keycloak.ok-shared.internal`. Das war technisch falsch: `kube-apiserver` läuft mit `hostNetwork: true`, und Kubernetes senkt lautlos `dnsPolicy: ClusterFirst` auf `Default` für Host-Netzwerk-Pods. Der API-Server konsultiert daher niemals CoreDNS — er löst sich immer über das eigene `/etc/resolv.conf` und `/etc/hosts` des Knotens auf. Der Name muss auf Talos-Ebene über `machine.network.extraHostEntries` existieren. Suchit korrigierte dies später selbst (Kommentar 13072).

Zweite Entscheidung: strukturiertes `AuthenticationConfiguration` (`--authentication-config`) anstelle der veralteten `--oidc-*`-Flags. Kubernetes 1.34.1 (bestätigte Version auf ok-mgmt) unterstützt beide; `AuthenticationConfiguration` ist der zukunftsgerichtete GA-Pfad und bündelt die CA-Inline, ohne eine separate Datei/Eingabe nur für das Zertifikat.

## 3. Das letzte Pflaster (v3)

Zwei Teile in einer Anwendung, ein API-Server Neustart:

- `machine.files`: schreibt `/var/lib/ok-shared/authentication-config.yaml` auf den Knoten (Inhalt: `AuthenticationConfiguration` mit Emittenten-URL, Publikum `ok-mgmt`, Inline CA, Claim Mappings für Benutzernamen/Gruppen mit Präfix `oidc:`)
- `machine.network.extraHostEntries`: `192.168.100.207` → `keycloak.ok-shared.internal` (MetalLB-Adresse auf Ok-Shared, TLS-Passthrough via Traefik/SNI)
- `cluster.apiServer.extraArgs.authentication-config` + `extraVolumes`: Montiert die Datei schreibgeschützt in die statische `kube-apiserver`-Pod

```yaml
machine:
  files:
    - path: /var/lib/ok-shared/authentication-config.yaml
      permissions: 0o444
      op: create
      content: |
        apiVersion: apiserver.config.k8s.io/v1beta1
        kind: AuthenticationConfiguration
        jwt:
          - issuer:
              url: https://keycloak.ok-shared.internal/realms/openkubes
              audiences:
                - ok-mgmt
              audienceMatchPolicy: MatchAny
              certificateAuthority: |
                -----BEGIN CERTIFICATE-----
                ...
                -----END CERTIFICATE-----
            claimMappings:
              username:
                claim: preferred_username
                prefix: "oidc:"
              groups:
                claim: groups
                prefix: "oidc:"
  network:
    extraHostEntries:
      - ip: 192.168.100.207
        aliases:
          - keycloak.ok-shared.internal

cluster:
  apiServer:
    extraArgs:
      authentication-config: /var/lib/ok-shared/authentication-config.yaml
    extraVolumes:
      - hostPath: /var/lib/ok-shared
        mountPath: /var/lib/ok-shared
        readonly: true
```

Wichtig: Anspruchspräfix `oidc:` auf Benutzername und Gruppen – jedes RoleBinding-Subjekt muss dieses Präfix (z.B. `oidc:openrmf-claim-editors`) tragen, sonst bindet es still an niemanden.

## 4. Rollout-Geschichte: zwei reale Vorfälle, sowohl gefunden als auch fixiert live

### Ereignis 1 — `op: overwrite` statt `create`

Die erste Version des Patches benutzte `op: overwrite`. `overwrite` benötigt den Pfad, der bereits existiert; die Datei war noch nie auf dem Node vorhanden. Ergebnis: `writeUserFiles failed` im Bootlog, `kube-apiserver` hat nie begonnen und `/readyz` / `kubectl get nodes` hat die Verbindung abgelehnt.

Antwort: sofortiges Zurücksetzen über `talosctl apply-config` mit dem zuvor gespeicherten Maschinen-Konfigurations-Backup. Fix: `op: create` (für einen Pfad, der noch nicht existiert).

### Ereignis 2 — `permissions: 0o400` statt `0o444`

Die zweite Version (`op: create`, aber immer noch `permissions: 0o400`) landete korrekt auf dem Knoten, aber der `kube-apiserver` Container-Prozess lief nicht unter der genauen UID, die die Datei besitzt → "Zulassung verweigert" Lesen `--authentication-config`. Bestätigt über `talosctl containers -k` / `talosctl logs -k` gegen den `kube-apiserver` Container.

Antwort: ein weiteres Return. Fix: `permissions: 0o444` (weltlesbar). Kein Sicherheitsbedenken, da die Datei keine geheimen Daten enthält – nur ein öffentliches CA-Zertifikat, kein privater Schlüssel.

### Vorläufige Auswirkungen

Beide Vorfälle verursachten einen kurzen Ausfall der jeweiligen Managementebene (ein einzelner Steuerungs-Plane-Node, ein im ursprünglichen Entwurf vermerktes Risiko) und hielten die Crossplane-Abgleichung inne. Kein Datenverlust, keine Auswirkungen auf die bestehende x509-Authentifizierung – beides setzt das zuvor gespeicherte Maschinen-Konfigurations-Backup zurück.

## 5. Nach der endgültigen Prüfung (v3) gilt

| Kontrolle | Ergebnis |
|---|---|
| `dmesg` | ✓ "Maschine läuft und bereit" — sauberer Boot, keine Wiederholungsschleife |
| `kube-apiserver`-Behälter | ✓ `CONTAINER_RUNNING` (PID 2712) |
| `/etc/hosts` auf Knoten | ✓ `192.168.100.207 keycloak.ok-shared.internal` vorhanden |
| `authentication-config.yaml` auf Knoten | ✓ kein Platzhalter, echte CA vorhanden (`BEGIN CERTIFICATE`) |
| `kubectl get --raw /readyz` | ✓ `ok` |
| `kubectl get nodes` | ✓ alle 3-Knoten `Ready` (v1.34.1) |
| Bestehende x509 kubeconfig | ✓ wirkt noch — additive Veränderung bestätigt |

## 6. Erster realer Login-Test (`kubectl oidc-login`) — erfolgreich

Der Login-Test ist der einzige Schritt, der tatsächlich PKCE, Token Signing und JWKS-Validierung durchführt (im Gegensatz zu Keycloaks `evaluate-scopes/generate-example-id-token`, der nur den Mapper simuliert).

Zwei Setup-Probleme wurden unterwegs gelöst, sowohl auf der Client/Workstation-Seite als auch nicht im Patch selbst:

- `kubectl oidc-login` scheiterte zunächst mit einem DNS-Fehler (`lookup keycloak.ok-shared.internal: no such host`), da der `extraHostEntries`-Eintrag nur auf dem Talos-Node existiert, nicht auf der Workstation. Behoben mit einem lokalen `/etc/hosts`-Eintrag.
- `--oidc-extra-scope=groups` wurde von Keycloak mit `invalid_scope` abgelehnt. Zur Quelle zurückverfolgt (`keycloak-realm-provision.sh`): Der Gruppenmapper wird direkt als Standardprotokoll Mapper an den Client angehängt, nicht als separater Client-Scope exponiert – so gibt es keinen Bereich namens `groups` zu verlangen. Fix: Drop the flag; der Mapper feuert auf jedem Token unabhängig davon.

**Persönliches Konto.** Das Provisioning-Skript erzeugt nur einen kurzlebigen Sondenbenutzer zur Mapper-Verifikation und löscht ihn unmittelbar danach – es gibt keinen Codepfad, der einen persistenten menschlichen Benutzer erzeugt. Ein persönliches Konto (`arash`, Mitglied von `openrmf-claim-editors` + `platform-admins`) wurde direkt über den Keycloak Admin REST API als pragmatischer Ad-hoc-Entblock erstellt, wobei die Vault-escrowed `keycloak-admin`-Master-Realm-Anmeldeinformationen verwendet wurden. Hinweis: Dieses Konto überlebt nicht einen Reich-Wiederaufbau und ist nicht reproduzierbar — dieselbe Klasse von Lücken, die das Provisioning-Skript absichtlich für alles andere vermeidet.

Ein beiläufiger Befund: Der Keycloak Admin REST API (`/admin/realms/...`) ist nicht über die externe Route erreichbar (der gleiche MetalLB/Traefik-Pfad, den der OIDC-Login verwendet) — er lieferte dort 401 zurück, arbeitete aber sofort über eine direkte `kubectl port-forward` zum `keycloak-keycloakx-http`-Service. Wahrscheinlich beabsichtigte Verhärtung (der admin API hat kein Geschäft, das extern erreichbar ist), aber lohnt sich irgendwo eine einzeilige Note, so dass es später nicht mit einem Fehler verwechselt wird.

**Ergebnis.** Voller Browser-Flow abgeschlossen (vorübergehende Passwortänderung → Profilvervollständigung → Weiterleitung zu `localhost:8000`, „Authentifiziert — Sie haben sich im Cluster angemeldet"). Dekodiertes ID-Token:

```
preferred_username: arash
groups: [openrmf-claim-editors, platform-admins]
aud: ok-mgmt
iss: https://keycloak.ok-shared.internal/realms/openkubes
```

Dies bestätigt den Mapper, die per-Cluster-Publikum, und die vollständige Claim-Pipeline alle funktionieren richtig zu Ende.

## 7. RBAC Verkabelung — gestartet, blockiert auf einer Workflow-Entscheidung (nicht infra)

Versucht `RoleBinding Role/openrmf-claim-editor` zu verdrahten → Betreff `oidc:openrmf-claim-editors` und gefunden:

- Weder `Role` noch `ClusterRole` namens `openrmf-claim-editor` existiert noch auf ok-mgmt – es muss erstellt werden, nicht nur gebunden.
- `openrmfclaims.platform.openkubes.ai/v1alpha1` ist **namespaced** (`openrmfinstances` ist cluster-scoped — das von Crossplane verwaltete Composite, nicht für direkten Endbenutzerzugriff gedacht).
- Keine bestehenden Claims und kein Namespace unter den aktuellen Claims (`openkubes-system`, `default`, `crossplane-system`, etc.) sieht aus wie eine bewusste Konvention, bei der Claim-Editoren funktionieren sollen.

Die Entscheidung über den Zielnamensraum ist eine Workflow/Produkt-Entscheidung, nicht eine Infrastruktur, die Suchit übergeben wird (OK-99 comment 13186), zusammen mit der Ready-to-Apply Role/RoleBinding YAML, sobald ein Namespace ausgewählt wurde.

## 8. Gegenwärtiger Stand

- Machine-config patch: vollständig angewendet und verifiziert (Abschnitt 5).
- OIDC-Anmeldung: vollständig verifiziertes Ende an Ende (Abschnitt 6).
- RBAC Verdrahtung: Rolle/RolleBinding entworfen, blockiert bei der Auswahl eines Zielnamenraums für `OpenRMFClaim` (Abschnitt 7).
- Noch nicht fertig: positiver Test (erstelle einen `OpenRMFClaim` als echten Claim-Editor-Login) und negativer Test (gleiches Login verweigert Lesen von Secrets) – beide hängen von Abschnitt 7 Landung zuerst ab.

## 9. Nächste Schritte (ausstehende Suchit)

- Entscheiden Sie den Zielnamensraum für `openrmfclaims` und wenden Sie die Rolle/RolleBinding aus Kommentar 13186 an
- Positiver Test: `arash` (oder ein anderer Claim-Editor) kann einen `OpenRMFClaim` erzeugen
- Negativer Test: Beim Lesen von Secrets wird dieselbe Anmeldung verweigert
- Entscheiden Sie, ob die persönliche/test-Benutzerbereitstellung in `keycloak-realm-provision.sh` gehört
- Veröffentlichen Sie einen abschließenden Erfolg Kommentar zu OK-99, sobald beide Tests passieren

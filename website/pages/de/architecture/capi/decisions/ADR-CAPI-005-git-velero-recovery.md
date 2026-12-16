# ADR-CAPI-005: Git-First Konfiguration und Velero Assisted Recovery

- **Status:** angenommen (Architekturentscheidung; Umsetzung nicht impliziert)
- **Datum:** 2026-11-22
- **Geltungsbereich:** CAPI/BYOH-Lebenszyklusarchitektur von OpenKubes
- *Serie:** Unabhängige ADR-CAPI-Architekturentscheidungen

> Management ist austauschbar. Workload-Cluster bleiben erhalten.

## Kontext
Git beschreibt die gewünschte Clusterkonfiguration, kann aber CAPI-Objekte, generierte Maschinenreferenzen, BYOH-Registrierungen oder operative Anmeldeinformationen nicht vollständig reproduzieren.

## Entscheidung
Verwenden Sie Git als primäre deklarative Konfigurationsquelle, mit Velero-Backups der erforderlichen Verwaltung API-Ressourcen und CAPI/BYOH-Betriebszustand außerhalb der Managementfehlerdomäne in **S3-kompatiblem Objektspeicher** gespeichert.Das Scaleway-Labor kann Scaleway Object Storage verwenden; MinIO oder andere unterstützte S3-kompatible Targets bleiben Optionen. <!-- provider-neutrality: allow (existing pinned CAPI lab reference localized from its reviewed English source) -->

Velero ergänzt anstatt Git oder ein separates Eigentumsregister zu ersetzen. Backups sind keine Berechtigung, die Sollzustandsabgleich zu ermöglichen.

## Sicherungsgrenze
Inventory namespaced and cluster-scoped CAPI/Provider resources, CRDs und API conversions, benötigt Secrets, Ownership metadata pointers und BYOH registration state. Validieren Sie, dass alle benötigten Ressourcen und Credentials tatsächlich wiederhergestellt werden können; nie davon ausgehen, dass ein Standard Velero-Scope alles enthält.

Verschlüsselung im Ruhezustand, Zugriffskontrolle, Credential Rotation, Versionierung/Retention und Wiederherstellung von Berechtigungen müssen unabhängig angegeben werden. Betreiben Sie nicht das einzige Sicherungsziel auf der Management-VM.

## Rückgewinnungsmaterial
- Git: gewünschte Cluster-Deklarationen und Infrastrukturcode.
- Externer IaC-Zustand: bestehende Verwaltungsvorkehrungsdaten.
- S3/Velero: gespeicherte Betriebsverwaltungsobjekte.
- Geschütztes Geheimmanagement: aktuelles Vertrauens- und Zugangsmaterial.
- Unabhängiges Eigentum/Audit-Lager: Autorität und Rückforderungsnachweis.
- Infrastruktur-Entdeckung: echte Live-Hosts und Maschinen.

## Handelshemmnisse
Velero bietet einen wiederverwendbaren Wiederherstellungsmechanismus, aber veraltete Backups, CRD/API-Inkongruenzen und Credential Drift erfordern eine Validierung. Git-first ist nicht nur Git-only.

## Validierungsanforderungen
Zeigen Sie komplette Ressourceninventar, Backup-Verifikation, Wiederherstellung in eine schreibgeschützte Umgebung, stale-secret und stale-machine Sollzustandsabgleich und erfolgreiche Recovery-Gate-Bewertung. Definieren Sie RPO/RTO pro Management-Domäne; keine universelle numerische Garantie ist impliziert.

## Anwendungsbereich
Volle Management-Katastrophenwiederherstellung und Aktivierung werden getrennt von ADR-CAPI-007 geregelt.

## Veröffentlichungs- und Beweispolitik
Der **Accepted**-Status der Entscheidung ist keine Behauptung, dass seine Workflows implementiert, E2E-validiert oder produktionsbereit sind. Veröffentlichen Sie einen separaten Implementierungsstatus und reproduzierbare Testnachweise; markieren Sie unerprobte Mechanismen als Architekturziele. Dieser ADR ist unabhängig von früheren plattformspezifischen ADR-Serien.

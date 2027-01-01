# 10 – Sicherheit & Wiederherstellung

Sicherheitsrichtlinien definieren, was die Plattform tun darf; Lebenszyklus-Erweiterungen definieren, was sie tun kann. Keines ersetzt die operative Autorisierung.

[![Forward recovery decision flow](images/recovery.svg)](images/recovery.svg)

## Sicherheitsvertrag

Der Guard bewertet geschützte API-Übergänge und lehnt unautorisierte Ersetzungen ab. Der Schutz hängt vom vertrauenswürdigen Registry, Namespace‑Labels, der Admission‑Konfiguration und den Identitäten ab. Eine fehlende oder inkonsistente Schutzkonfiguration darf nicht als Erlaubnis zum Fortfahren interpretiert werden. Validieren Sie sowohl erlaubte als auch verweigerte Pfade, einschließlich Ausfallverhalten, wo angemessen, in einer isolierten Laborumgebung. Cluster‑Administratoren behalten Break‑Glass‑Fähigkeiten; der Guard ist keine Grenze gegen einen vollständig privilegierten Administrator.

## Weiterleitung der Wiederherstellung

Bei Ausfall stoppen Sie neue Host‑Genehmigungen und bewahren Beweise auf. Untersuchen Sie das Agent‑Journal, den ByoHost‑Status, die Checkpoint‑Phase, die Runtime‑Hook‑Entscheidungen, Admission‑Verweigerungen und die tatsächlichen Host/Node‑Versionen. Diagnostizieren Sie die Ursache und wenden Sie eine minimal geprüfte Weiterleitung an. Der Agent setzt mit persistenten Checkpoints fort; ein expliziter Versuchs‑Inkrement kann nach einem Fehler erforderlich sein. Vergewissern Sie sich, dass kein vorheriger transienter systemd-Befehl noch läuft, bevor Sie einen weiteren Versuch genehmigen. Bearbeiten Sie niemals Checkpoint‑Dateien, entfernen Sie CAPI‑Pending‑Hooks, downgraden Sie Kubernetes oder setzen Sie den Host als Routine‑Wiederherstellung zurück.

Drei Referenzfälle wurden ausgeführt: Agent‑Fehler gefolgt von Checkpoint‑Wiederaufnahme; Extension‑Hook‑Fehler gefolgt von korrigierter Extension und kontrolliertem CAPI‑Neustart; Guard‑Verweigerung legitimer MachineSet‑Label‑Rekonsilierung gefolgt von einer eng gefassten Korrektur. Dies sind dokumentierte Fälle, keine universellen Wiederherstellungsgarantien.

## Katastrophenwiederherstellung

Ein etcd‑Snapshot ist kein transaktionaler Rollback von Kubernetes‑Paketen oder Host‑Zustand. Das Wiederherstellen von etcd kann Schreibvorgänge nach dem Snapshot verwerfen und erfordert einen separaten Kompatibilitäts- und Wiederherstellungsplan. Der Verlust des Management‑Clusters ist ein separates Szenario von Workload‑etcd‑Fehlern. Speichern Sie unabhängige Backups und verifizieren Sie die Wiederherstellung isoliert. Die vollständige Management‑Katastrophenwiederherstellung steht noch zur Validierung aus.

## Beweise und Stoppbedingungen

Sammeln Sie vor/nach Ressourcen‑UIDs, Versionen, etcd‑Mitgliedschaft und -Gesundheit, API‑Probeergebnisse, Netzwerktests, Logs, Grants und Operator‑Entscheidungen. Protokollieren Sie die tatsächlich ausgeführten Skriptbytes und den Git‑Commit statt eine später korrigierte Version zu ersetzen. Versiegeln Sie das Beweismanifest mit SHA-256; halten Sie Geheimnisse und kubeconfigs außen. Automatisches Skript‑Beweiskapturieren ist eine erforderliche Verbesserung, keine universell implementierte Funktion.

Referenzen: [No-Replacement ADR](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/adr/ADR-001-byoh-no-replacement-safety.md), [Runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/inplace-upgrade.md)

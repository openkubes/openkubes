# Wie Sie die Dokumente aktualisieren

**OpenKubes Dokumentation ist Open Source und Git-getrieben.** Jede öffentliche Änderung beginnt mit einer überprüften Pull-Anfrage. Die Website wird mit MkDocs Material gebaut. Preview Builds sind herunterladbare Artefakte aus GitHub Aktionen; GitHub Pages Hosts Produktion.

## Finden Sie die Quelle der Seite

Nicht jede Seite wird im selben Repository erstellt. Bearbeiten Sie die **Originalquelle**, nicht die generierte `.mkdocs-staging/`- oder `.mkdocs-site/`-Ausgabe.

| Inhalt der Website | Quelle der Wahrheit |
| --- | --- |
| [Erster Anfang](/getting-started/) | [`openkubes/openkubes/docs/getting-started/README.md`](https://github.com/openkubes/openkubes/blob/main/docs/getting-started/README.md) |
| [OK AI](/ai/) und [Community](/community/) | [`openkubes/openkubes/website/pages/`](https://github.com/openkubes/openkubes/tree/main/website/pages) |
| Blog und ältere technische Artikel | [`openkubes/openkubes/docs/`](https://github.com/openkubes/openkubes/tree/main/docs) |
| OpenKubes Lokale Tutorials | [`openkubes/ok-local/docs/`](https://github.com/openkubes/ok-local/tree/main/docs) |
| Clusterspezifische Dokumentation | [`openkubes/ok-cluster/docs/`](https://github.com/openkubes/ok-cluster/tree/main/docs) |

** Wichtig:** Externe Tutorials werden selektiv bei gepinnten Revisionen importiert. Eine Änderung in `ok-local` oder `ok-cluster` erscheint nicht automatisch auf dieser Website. Eine separate Website PR muss die gepinnte Revision bzw. importierte Seitenliste aktualisieren.

## 1. Eine Änderung der Dokumentation vorschlagen

Sie können den Dateieditor von GitHub oder Ihren lokalen Klon verwenden:

```bash
git clone https://github.com/openkubes/openkubes.git
cd openkubes
git switch -c docs/update-my-page
# Edit the source Markdown file
git add path/to/your-file.md
git diff --cached --check
git commit -m "docs: improve documentation"
git push -u origin docs/update-my-page
gh pr create --base main --fill
```

Wenn Sie keinen Schreibzugriff haben, geben Sie stattdessen das Repository ab und senden eine Pull-Anfrage von Ihrer Fork. Für Docs, die einem anderen OpenKubes-Repository gehören, reichen Sie die PR dort ein.

Gutachter überprüfen die Richtigkeit, Links, Formatierung und Sicherheit. Sie enthalten niemals Geheimnisse, private Endpunkte, Kundendaten oder unredacted operative Evidenz.

## 2. Überprüfung und Zusammenführung

Ein Betreuer überprüft die PR. Nach der Genehmigung, verschmelzen zu `main`. Die Website veröffentlicht nicht ungeprüfte lokale Änderungen oder Feature-Zweig Entwürfe.

Um die **linke Navigation** zu ändern, aktualisieren Sie [`mkdocs.yml`](https://github.com/openkubes/openkubes/blob/main/mkdocs.yml). Fügen Sie für eine neue Website-Seite die Markdown-Quelle unter `website/pages/` hinzu und stellen Sie sicher, dass [`website/scripts/stage-legacy.py`](https://github.com/openkubes/openkubes/blob/main/website/scripts/stage-legacy.py) diese vor der Verknüpfung aus der Navigation inszeniert.

## 3. Änderungen in der Vorschau

Ein autorisierter Mitarbeiter mit der Berechtigung zum Versand von GitHub-Aktionen kann folgende Workflows ausführen:

```bash
make website-preview
make website-status
```

Die Vorschauausgabe ist ein **downloadables HTML-Artefakt**, das vom erfolgreichen GitHub-Aktionslauf verknüpft wird; es wird kein externes Vorschauhosting benötigt.

Das Publishing-Skript baut auf der überarbeiteten Version **remote `main`** über GitHub-Aktionen auf. Lokale nicht gebundene Bearbeitungen sind nicht enthalten, und es besteht keine Notwendigkeit, sie zu verstauen.

## 4. Freisetzung in die Produktion

Für Betreuer mit Freigabeberechtigungen:

```bash
make website-release
```

Der Befehl validiert den genauen überprüften Commit mit einem Vorschau-Artefakt, führt einen Trockenlauf GitHub Pages aus und fragt dann:

```text
Type OK to continue:
```

Geben Sie **`OK`** ein, um die Produktionsphase zu genehmigen. Der Workflow behält seine interne Revision, Repository-variable und GitHub Pages-Umgebungsschutz vor. Die Eingabe von `OK` ist **nicht** ein Ersatz für die erforderlichen GitHub Berechtigungen oder die Umweltgenehmigung.

Produktion: **[openkubes.org](https://openkubes.org/)**

Sie können auch `make website-publish` verwenden, das die Vorschau- und Trockenlaufprüfungen wiederholt, bevor Sie die Genehmigung anfordern. Mitwirkende ohne Produktionsrechte sollten eine Freigabe von einem Betreuer verlangen, anstatt zu versuchen, die Freigabetore des Projektarchivs zu ändern.

## Brauchst du Hilfe?

Öffnen Sie eine [issue](https://github.com/openkubes/openkubes/issues), starten Sie eine [Diskussion](https://github.com/openkubes/openkubes/discussions) oder schließen Sie sich [Kubernauts Open Hours](https://www.meetup.com/kubernauts/) an.

Siehe auch die Workflow-Dokumentation [Publishing](https://github.com/openkubes/openkubes/blob/main/website/PUBLISH-FLOW.md).

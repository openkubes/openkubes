# Der Vertrag ist die Guardrail

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-07-24">2026-07-24</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-07-27">2026-07-27</time></span></p>

*Von Arash Kaffamanesh · Clouds Sky GmbH & Kubernauts GmbH*

---

In einem kürzlich durchgeführten Pilot auf unserem OpenKubes-Beobachtbarkeitsstack hat ein AI-Agent eine abstürzende Deployment behoben, zwei Fehler genau in dem Test entdeckt, der seine Arbeit bewertete, und eine Änderung abgelehnt, weil er eine Repository-Eigenschaftsgrenze überschritten hat. Keiner dieser Ergebnisse erforderte das Vertrauen in das Modell. Sie verlangten einen Vertrag — und eine Regel:

> KI kann analysieren, vorschlagen, implementieren und argumentieren. Nur Menschen genehmigen und verschmelzen.

Diese Regel funktioniert nur, wenn die Umgebung um sie herum Struktur hat. Drei Ebenen taten die Arbeit. Erstens eine schriftliche Betriebsgrenze: für was das Projektarchiv ist, für welche Entscheidungen es regiert, was außerhalb der Grenzen ist und wann es eskalieren soll. Zweitens werden deterministische ausführbare Kontrollen, die alleine passieren oder scheitern, ohne Modell in der Schleife. Drittens ein vom Menschen kontrolliertes Akzeptanztor: kein Vorschlag wird akzeptiertes Plattformverhalten, bis eine Person es genehmigt und zusammenführt. In OpenKubes sind dies konkrete Artefakte: ein `AGENTS.md`-Führer, ein kleiner Satz von Make Targets (`verify`, `conformance`, `evidence`) und ein Vertragstest, der die Versprechungen der Beobachtungsfähigkeit kodiert.

![Der Agent beteiligt sich an der Schleife – schlägt vor, implementiert und selbst-Korrektur von deterministischen Feedback - aber die endgültige Genehmigung-und-Meere-Gate bleibt mit einem menschlichen.](./the-contract-is-the-guardrail-loop.svg)

**Was der Pilot gezeigt hat.** Eine Prometheus-Pod stürzte mit einer genehmigungsverweigerten Panik ab. Das deterministische Signal war konkret: Eine Dateisystemgruppeneinstellung wurde nicht auf den eingebauten Daten-Subpathen Prometheus angewendet. Der Fix – ein Init-Container, der denselben Subpfad vorbereitet – musste im Commited-Chart leben, nicht in einem einmaligen Patch auf einem einzigen Cluster, oder die nächste saubere Installation würde wieder kaputt gehen. Dieselbe Feedbackschleife zeigte dann falsche Annahmen im Vertragstest selbst auf: wie er das Arbeitspensum auswählte und was er von OpenSearchs Sicherheitsaufbau erwartete. Die Sensoren stellten nicht nur die Implementierung heraus, sondern die Testeinstufung. Mit beiden Korrekturen passierten die Überprüfungen von einer sauberen Installation auf zwei separaten Clustern.

**Wo die Grenze gehalten wurde.** Der Agent lehnte es ab, dem Beobachtungs-Repository ein Deployment-Ziel hinzuzufügen, weil die Installation von Clustern die Aufgabe eines anderen Projektarchivs ist – eine Eigentumslinie, die er erkannt und nicht überschritten hat. Entscheidungen mit realen Konsequenzen — das Anmeldedatenmodell, ein Gate-Timeout, irgendetwas Architektur — wurden zu einem Menschen eskaliert, anstatt sich einseitig niederzulassen.

Die tragbare Lektion ist nicht die Dateinamen. Schreiben Sie die Grenze nach unten. Drehen Sie ihre beobachtbaren Versprechen in deterministische Überprüfungen. Halten Akzeptanz Autorität menschlich. In diesem Pilot, diese Kombination machte KI-unterstützte Engineering sicherer, schneller zu korrigieren und einfacher zu überprüfen. Passenderweise folgte der Piloten eigenen ADOPT Empfehlung der gleichen Regel wie die Ingenieursarbeit: der Agent erstellte und argumentierte den Fall; ein Mensch ratifizierte es.

**Wo der Code lebt.** Die Betriebsgrenze, deterministische Kontrollen und Vertragstests, die hier beschrieben werden, sind konkrete Artefakte im öffentlichen [`openkubes/openkubes`](https://github.com/openkubes/openkubes)-Repository — siehe [Architekturentscheidungen](https://github.com/openkubes/openkubes/tree/main/architecture/decisions) und [Plattform-Engineering-Methode](https://github.com/openkubes/openkubes/blob/main/docs/platform-engineering-method.md).

* Anmerkung des Autors: Der Ingenieurpilot benutzte Claude/Cowork. Dieser Artikel wurde durch einen von Menschen geführten Drei-Wege-Review mit Claude und GPT verfeinert; die endgültigen redaktionellen Entscheidungen wurden vom Autor getroffen.*

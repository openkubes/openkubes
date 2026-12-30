---
title: "Build Your Own Neocloud. Wer darf einen GPU-Host ersetzen?"
description: "Wie Anbieter ihre Kubernetes- und KI-Dienste auf eigener Hardware betreiben könnten und was sich nach einem Upgrade nachweisen lassen muss."
author: "Arash Kaffamanesh"
date: 2026-12-30
lang: de
template: bilingual-article.html
translation:
  lang: en
  url: blog/build-your-own-neocloud/
social_image: blog/byon-de.png
social_image_alt: "Der Anbieter wählt OpenKubes oder prüft NVKE. Die Infrastruktur liefert nur freigegebene Betriebsdaten an das Portal."
---
Ein Kunde bucht für seine Inferenzanwendung einen bestimmten GPU-Server. Während eines Kubernetes-Upgrades reagiert der Knoten nicht mehr. Ein Ersatzserver könnte die gewünschte Zahl der Knoten wiederherstellen und trotzdem gegen die Vereinbarung verstoßen. Hat er die passende GPU? Kann er auf die Modellgewichte zugreifen? Dürfen die Kundendaten dort verarbeitet werden?

Genau solche Entscheidungen wollen wir mit **Build Your Own Neocloud (BYON)** untersuchen. Wir suchen Designpartner, die souveräne Kubernetes-, GPU- oder KI-Dienste auf eigener Infrastruktur anbieten möchten. So stellen wir uns die Cloud eines Anbieters vor.

*Your Hardware. Your Distribution. Your Portal. Your Cloud.*

![Der Anbieter wählt OpenKubes oder prüft NVKE. Die Infrastruktur liefert nur freigegebene Betriebsdaten an das Portal.](./byon-de.svg)

## Was hat der Anbieter zugesagt?

OpenKubes ist ein Open-Source-Framework für eigene Kubernetes-Distributionen. Als Ausgangspunkt dient die Referenzdistribution OpenKubes Platform (OKP). Für einen Anbieter ist entscheidend, welche Zusagen auch bei Änderungen an der Infrastruktur gelten.

Nehmen wir einen Dienst, der an einen bestimmten Host gebunden ist. Vor dem Upgrade dokumentiert das Betriebsteam die Identität des Hosts, die Version der Distribution, die Speicherabhängigkeiten und das Wartungsfenster. Der Kunde erlaubt einen Neustart. Ein Austausch erfordert seine Freigabe. Daraus ergibt sich ein konkreter Ablauf.

1. **Plan prüfen.** Stimmt der Host mit dem Inventar überein? Lassen sich die Workloads verlagern? Wurde die Wiederherstellung getestet? Muss die Inferenz ohne Unterbrechung weiterlaufen und fehlt die Reservekapazität, endet der Vorgang hier.
2. **Zuständigkeit festlegen.** Der Anbieter gibt den Plan außerhalb des Portals frei. Nur die ausgewählte Engine verwaltet den Cluster. Fällt der Host aus, unterbricht das Betriebsteam den Vorgang und holt vor einem Austausch die Freigabe ein.
3. **Dienst überprüfen.** Das Team vergleicht Host-Identität und Speicherzuordnung mit dem Ausgangszustand. Es führt eine vereinbarte Inferenzanfrage mit Testdaten aus und dokumentiert die Unterbrechung. Der Knotenstatus Ready allein sagt wenig darüber aus, ob die Anwendung des Kunden wieder funktioniert.

Das ist ein Vorschlag für einen Abnahmetest. Je nach Fragestellung des Partners könnte sich auch ein dedizierter Kubernetes-Cluster ohne GPUs für einen ersten Pilotversuch eignen.

## Eine Lifecycle-Engine pro Cluster

Für vorhandene Hosts nutzt OpenKubes die OK CLI, Cluster API und Bring Your Own Hosts (BYOH). Für GPU-Anbieter würden wir auch die [NVIDIA Kubernetes Engine (NVKE)](https://docs.nvidia.com/nvke/documentation/overview/what-is-nvke) als Alternative prüfen. [NVKR](https://docs.nvidia.com/nvke/nvkr/overview/what-is-nvkr) erstellt die Release-Artefakte für NVKE.

NVIDIA stellt NVKE als [Public Preview](https://blogs.nvidia.com/blog/open-source-openshell-infrastructure/) bereit und [rät vom produktiven Einsatz ab](https://docs.nvidia.com/nvke/documentation/install-nvke/plan-your-installation). Wir würden prüfen, ob NVKE mit dem Inventar des Anbieters arbeiten, dessen Austauschregeln durchsetzen und einen unterbrochenen Vorgang sicher fortsetzen kann. Eine qualifizierte BYON-Integration mit NVKE liegt bisher nicht vor.

## Was die veröffentlichten Ergebnisse belegen

**Veröffentlichte Version.** [OpenKubes BYOH v1.2.4](https://github.com/openkubes/ok-cluster/releases/tag/v1.2.4) enthält die CLI, die signierte Laufzeitumgebung des Installationsprogramms und Werkzeuge zur Vorbereitung der Hosts. Laut den Versionshinweisen wurde die durchgängige Verfügbarkeit der Kubernetes-API nicht nachgewiesen. Ein erneuter Test des vollständigen Lebenszyklus mit der finalen Distribution war für die Zeit nach der Veröffentlichung vorgesehen.

**Labortest.** Bei einem separaten [Upgrade mit fünf Hosts am 24. November](https://openkubes.org/bring-your-own-host-keep-your-own-host/) blieben die Kennungen aller 20 erfassten Ressourcen erhalten. Das Ergebnis gilt für den getesteten Aufbau. Es belegt keinen vollständigen Durchlauf mit dem finalen Paket v1.2.4.

**Produktionsfreigabe.** Weder die Veröffentlichung noch der Labortest stellen eine Freigabe für den Produktivbetrieb dar. Vor einer verbindlichen Zusage müsste der Anbieter auf seiner Infrastruktur prüfen, wie lange eine Unterbrechung dauert, wie sich die Anwendung verhält und wie sie sich wiederherstellen lässt.

## Welche Daten das Portal anzeigen darf

Mit der OpenKubes Console können Betriebsteams den Zustand ihrer Cluster und die zugehörigen Nachweise prüfen. Mit unseren Designpartnern arbeiten wir an Kubernautic, einem kommerziellen Framework für den Aufbau eigener Cloud-Dienste. Heute bieten wir klar abgegrenzte technische Leistungen an. Dazu gehört etwa die Prüfung, ob sich ein geplanter Dienst auf der vorhandenen Infrastruktur betreiben lässt.

Das Kubernautic-Portal ist ein Bestandteil des Frameworks. Es läuft in der Umgebung des Anbieters. Derzeit ist der Zugriff auf eine Organisation und das Lesen freigegebener Betriebsdaten beschränkt. Zugangsdaten zur Bereitstellung bleiben beim Betriebsteam. Ein Bestellportal unter eigener Marke gehört zur Zukunftsvision.

## Welche Anforderung würden Sie zuerst testen?

Bringen Sie eine konkrete Kundenanfrage und die Wartungsvorgabe mit, die Ihnen dabei Schwierigkeiten bereitet. [Diskutieren Sie die Architektur mit der OpenKubes-Community](https://openkubes.org/de/community/) oder [sprechen Sie mit uns über eine Partnerschaft für BYON](https://kubernautic.com/de/contact/#partners).

**Powered by OpenKubes. Enabled by Kubernautic.**

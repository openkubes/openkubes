#!/usr/bin/env python3
"""Minimal preview acceptance checks for existing homepage URLs and assets."""
from html.parser import HTMLParser
from pathlib import Path
import re

from retired_widgets import check_retired_widgets
from byoh_guide import check_output as check_byoh_output

ROOT = Path(__file__).resolve().parents[2]
SITE = ROOT / ".mkdocs-site"
LEGACY = ROOT / "docs" / "index.html"
ARTICLES = [
    "bring-your-own-host-keep-your-own-host",
    "if-we-built-kubernetes-today",
    "developer-workspace-blog-post",
    "agentic-operations-reference-architecture",
    "vault-secret-contract-blog-post",
    "the-contract-is-the-guardrail-blog-post",
    "openkubes-self-healing-blog-post",
    "openkubes-blog-post",
]
class Refs(HTMLParser):
    def __init__(self):
        super().__init__()
        self.refs = []
    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        for key in ("src", "href", "poster"):
            if attrs.get(key):
                self.refs.append(attrs[key])

def main():
    index = SITE / "index.html"
    html = index.read_text(encoding="utf-8")
    original = LEGACY.read_text(encoding="utf-8")
    lifecycle = SITE / "infrastructure/lifecycle-engine"
    lifecycle_html = (lifecycle / "index.html").read_text(encoding="utf-8")
    if "Architecture preview" not in lifecycle_html or "One Engine. Multiple Interfaces. Any Infrastructure." not in lifecycle_html:
        raise SystemExit("Missing lifecycle architecture scope or headline")
    from xml.etree import ElementTree as ET
    ns = {"s": "http://www.w3.org/2000/svg"}
    for name in ("01-architecture-overview.svg", "02-lifecycle-flow.svg",
                 "03-state-identity-isolation.svg", "04-infrastructure-independence.svg"):
        root = ET.parse(lifecycle / name).getroot()
        if name not in lifecycle_html or root.find("s:title", ns) is None or root.find("s:desc", ns) is None or root.findall(".//s:image", ns):
            raise SystemExit(f"Missing accessible native lifecycle diagram: {name}")
    for source in ("features/index.html", "architecture/index.html"):
        if "infrastructure/lifecycle-engine/" not in (SITE / source).read_text(encoding="utf-8"):
            raise SystemExit(f"Missing lifecycle entry point: {source}")
    check_retired_widgets(SITE)
    if (SITE / "docs/ok-cluster/registry-trust").exists():
        raise SystemExit("Internal Registry Trust runbook must not be published")
    check_byoh_output(SITE)
    byoh_story = (SITE / "bring-your-own-host-keep-your-own-host/index.html").read_text(encoding="utf-8")
    for diagram in ("capi", "replacement", "guard", "execution", "evidence", "lifecycle", "architecture"):
        asset = "bring-your-own-host-keep-your-own-host-" + diagram + ".svg"
        if not (SITE / asset).is_file() or asset not in byoh_story:
            raise SystemExit(f"Missing BYOH engineering diagram: {asset}")
    from xml.etree import ElementTree
    graph_svg = SITE / 'knowledge-graph/brain-preview.svg'
    graph_root = ElementTree.parse(graph_svg).getroot()
    if not graph_root.findall('{http://www.w3.org/2000/svg}line'):
        raise SystemExit('Missing public graph SVG edges')
    immortal = (SITE / 'openkubes-self-healing-blog-post/index.html').read_text(encoding='utf-8')
    for expected in ('/knowledge-graph/brain-preview.svg', 'href="/knowledge-graph/"'):
        if expected not in immortal:
            raise SystemExit('Missing Immortal Platform graph link: ' + expected)
    if 'kubernauts.de/en/openkubes/OpenKubes-Presentation.html' in immortal:
        raise SystemExit('Obsolete presentation link remains in Immortal Platform')
    if (SITE / "docs/ok-local/tutorial-prerequisites").exists():
        raise SystemExit("Retired Local prerequisites must not be published")
    for page in (SITE / "index.html", SITE / "architecture/index.html", SITE / "docs/byoh/advanced-guide/index.html"):
        if '<a href="/docs/">Docs</a>' in page.read_text(encoding="utf-8"):
            raise SystemExit(f"Retired Docs navigation on {page}")
    if "ok-global-nav" not in html or "OpenKubes primary navigation" not in html:
        raise SystemExit("Missing shared homepage navigation")
    if 'class="ok-global-nav__brand ok-global-nav__brand--text"' not in html:
        raise SystemExit("Missing homepage wordmark link")
    if '<img src="/openkubes-logo.png"' in html.split('ok-global-nav__links',1)[0]:
        raise SystemExit("Unexpected logo image in shared homepage navigation")
    wordmark = (ROOT / "website/overrides/partials/openkubes-wordmark.html").read_text(encoding="utf-8").strip()
    if wordmark not in html or 'aria-label="OpenKubes Home"' not in html:
        raise SystemExit("Missing accessible multicolor navigation wordmark")
    if html.count('id="ok-mkdocs-philosophy"') != 1:
        raise SystemExit("Expected exactly one homepage philosophy component")
    if html.index('id="ok-mkdocs-philosophy"') > html.index('<header>'):
        raise SystemExit("Philosophy must precede the existing homepage hero")
    for asset in ("openkubes-branding.css", "openkubes-branding.js"):
        if not (SITE / "assets" / asset).is_file() or f'/assets/{asset}' not in html:
            raise SystemExit(f"Missing homepage branding asset: {asset}")
    # Homepage V2 final polish: one primary onboarding CTA in the hero.
    header_html = html.split("<header>", 1)[1].split("</header>", 1)[0]
    for expected in ("The Sovereign Kubernetes Stack.", "Open Source.", "Intelligent.", "Trustworthy.", 'href="/architecture/series/sovereign-kubernetes-stack/"'):
        if expected not in header_html:
            raise SystemExit("Missing sovereign homepage hero content: " + expected)
    sovereign_article = (SITE / "architecture/series/sovereign-kubernetes-stack/index.html").read_text(encoding="utf-8")
    if sovereign_article.count('src="../sovereign-stack.svg"') != 1 or sovereign_article.index('src="../sovereign-stack.svg"') > sovereign_article.index("Kubernetes gave us an extraordinary foundation"):
        raise SystemExit("Expected sovereign diagram once, above article introduction")
    if header_html.count('href="/getting-started/"') != 1:
        raise SystemExit("Expected one Getting Started link in the homepage header")
    secondary_cta = header_html.split('<div class="cta"', 1)[1]
    if 'href="/architecture/"' not in secondary_cta:
        raise SystemExit("Missing secondary hero action: /architecture/")
    inline_css = html.split("<style>", 1)[1].split("</style>", 1)[0]
    if r"\n" in inline_css:
        raise SystemExit("Literal newline escape in homepage CSS")
    for retired in (".console-launch", ".demo-preview", ".chain", ".principle", ".repo-list", "ol.steps"):
        if retired in inline_css:
            raise SystemExit(f"Retired homepage CSS remains: {retired}")
    # The homepage retains its animated hero and one Console walkthrough.
    if html.count('class="platform-hero"') != 1:
        raise SystemExit("Expected exactly one animated homepage hero")
    if html.count('id="ok-home-console-en"') != 1:
        raise SystemExit("Expected exactly one compact Console section")
    showcase = html.split('<div id="ok-home-console-en"', 1)[1].split("</section>", 1)[0]
    poster = "assets/images/console/openkubes-console-v1.2.5.png"
    if f'src="/{poster}"' not in showcase or not (SITE / poster).is_file():
        raise SystemExit("Missing Console poster")
    if "curl -fsSL https://get.openkubes.ai | sh" in html:
        raise SystemExit("Installer command belongs on the dedicated evaluation page")
    for anchor in ("about", "demos", "universe", "governance", "writing", "repos", "contribute", "supporters", "community"):
        if f'id="{anchor}"' not in html:
            raise SystemExit(f"Homepage legacy anchor lost: {anchor}")
    for href in ("/getting-started/", "/features/", "/console/", "/docs/byoh/advanced-guide/", "/community/"):
        if f'href="{href}"' not in html:
            raise SystemExit(f"Homepage journey link missing: {href}")
    for route in ("getting-started", "features", "console", "docs/byoh/advanced-guide", "community"):
        if not (SITE / route / "index.html").is_file():
            raise SystemExit(f"Homepage journey destination missing: {route}")
    for href in ("/", "/features/", "/architecture/", "/research/", "/blog/", "/tutorials/", "/community/"):
        if f'href="{href}"' not in html:
            raise SystemExit(f"Navigation link missing: {href}")
    for asset in ("media/openkubes-hero-light.webm", "media/openkubes-hero-light.mp4", "media/openkubes-hero-light-poster.webp"):
        if asset not in html or asset not in original:
            raise SystemExit(f"Hero media reference lost: {asset}")
    if not (SITE / "assets" / "openkubes-navigation.css").is_file():
        raise SystemExit("Shared brand stylesheet missing")
    nav_css = (SITE / "assets" / "openkubes-navigation.css").read_text(encoding="utf-8")
    if ".ok-global-nav{" not in nav_css or "position:sticky;top:0;z-index:1000" not in nav_css:
        raise SystemExit("Homepage global navigation is not configured as sticky")
    if ".ok-global-nav--material" not in nav_css or "position:sticky" not in nav_css:
        raise SystemExit("Material global navigation is not configured as sticky")
    for section in ("features", "architecture", "research", "blog", "community"):
        output = SITE / section / "index.html"
        if output.is_file():
            page_html = output.read_text(encoding="utf-8")
            if section == "features" and 'ok-global-nav__brand--text' not in page_html:
                raise SystemExit("OpenKubes text brand missing from Material navigation")
            if wordmark not in page_html:
                raise SystemExit(f"Multicolor navigation wordmark missing on {section}")
            if 'id="ok-mkdocs-philosophy"' in page_html:
                raise SystemExit(f"Homepage philosophy unexpectedly rendered on {section}")
            if "OpenKubes primary navigation" not in page_html:
                raise SystemExit(f"Shared navigation missing on {section}")
    if not (SITE / "assets" / "openkubes-theme.css").is_file():
        raise SystemExit("Shared Material theme asset missing")
    guide_path = SITE / "community" / "how-to-update-docs" / "index.html"
    if not guide_path.is_file():
        raise SystemExit("Missing community documentation contribution guide")
    if "How to update the docs" not in guide_path.read_text(encoding="utf-8"):
        raise SystemExit("Incomplete community contribution guide")
    # Require Knowledge in every primary navigation rendering path.
    for relative in ('index.html', 'architecture/index.html', 'knowledge-graph/index.html', 'openkubes-self-healing-blog-post.html'):
        rendered = (SITE / relative).read_text(encoding='utf-8')
        primary = rendered.split('aria-label="OpenKubes primary navigation"', 1)[1].split('</nav>', 1)[0]
        if primary.count('href="/knowledge-graph/"') != 1 or not primary.index('href="/architecture/"') < primary.index('href="/knowledge-graph/"') < primary.index('href="/research/"'):
            raise SystemExit(f'Missing or misplaced Knowledge navigation: {relative}')
    # Architecture Series: ensure the overview, lead article and native diagram ship.
    for relative in ('architecture/series/index.html', 'architecture/series/sovereign-kubernetes-stack/index.html', 'architecture/series/sovereign-stack.svg'):
        if not (SITE / relative).is_file():
            raise SystemExit('Missing Architecture Series asset: ' + relative)
    series = (SITE / 'architecture/series/index.html').read_text(encoding='utf-8')
    for expected in ('The Sovereign Kubernetes Stack', '/openkubes-self-healing-blog-post/', '/openkubes-ai-immortal-mind-manifesto/', 'Context Grounds'):
        if expected not in series:
            raise SystemExit('Missing Architecture Series reference: ' + expected)
    context_page = SITE / "architecture/series/context-grounds/index.html"
    context_svg = SITE / "architecture/series/context-grounds.svg"
    if not context_page.is_file() or not context_svg.is_file():
        raise SystemExit("Missing Context Grounds chapter or SVG")
    context_html = context_page.read_text(encoding="utf-8")
    for expected in ("Context Engineering", "Context as Code", "Humans Govern", "Evidence Proves", "/knowledge-graph/"):
        if expected not in context_html:
            raise SystemExit("Missing Context Grounds content: " + expected)
    series_html = (SITE / "architecture/series/index.html").read_text(encoding="utf-8")
    if 'href="/architecture/series/context-grounds/"' not in series_html:
        raise SystemExit("Missing active chapter 08 link")
    if "ok-series-card--08 ok-series-card--planned" in series_html:
        raise SystemExit("Published chapter 08 still marked planned")
    # Guard the OK AI navigation and generated capability entry points.
    for ai_path in ("ai/index.html", "ai/open-webui/index.html",
                    "ai/openclaw/index.html", "ai/kagent-platform-diagnostics/index.html",
                    "ai/agentic-operations/index.html", "ai/ai-glossary-newbies/index.html",
                    "ai/ai-roadmap/index.html"):
        if not (SITE / ai_path).is_file():
            raise SystemExit(f"Missing OK AI page: {ai_path}")
    roadmap_html = (SITE / "ai" / "ai-roadmap" / "index.html").read_text(encoding="utf-8")
    for required in ("AI Assistant", "AI Diagnostic Agent", "AI SRE Agent",
                     "AI Security Agent", "HITL", "HOTL", "new accepted normative ADR",
                     "Independent Policy Authority", "ok-ai-roadmap__card",
                     "ai-four-agents-security-architecture.svg",
                     "Capability roadmap and evidence gates", "Security by Contract"):
        if required.lower() not in roadmap_html.lower():
            raise SystemExit(f"OK AI roadmap missing required concept: {required}")
    if roadmap_html.count('class="ok-ai-roadmap__card ') != 4:
        raise SystemExit("OK AI roadmap must render exactly four agent cards")
    for label in ("AI Assistant", "AI Diagnostic Agent", "AI SRE Agent", "AI Security Agent"):
        if label not in roadmap_html:
            raise SystemExit(f"OK AI missing agent card: {label}")
    for anchor in ("ok-ai-oversight", "ok-ai-oversight__item", "ok-ai-roadmap__boundary"):
        if anchor not in roadmap_html:
            raise SystemExit(f"OK AI missing compact UI component: {anchor}")
    roadmap_svg = SITE / "ai" / "ai-four-agents-security-architecture.svg"
    if not roadmap_svg.is_file():
        raise SystemExit("OK AI four-agent architecture SVG not staged")
    roadmap_svg_source = roadmap_svg.read_text(encoding="utf-8")
    if "<svg" not in roadmap_svg_source or "<image" in roadmap_svg_source or "data:image/" in roadmap_svg_source:
        raise SystemExit("OK AI architecture diagram must be native vector SVG")
    for required in ("AI Assistant", "AI Diagnostic Agent", "AI SRE Agent",
                     "AI Security Agent", "FUTURE HOTL NEEDS NEW ADR",
                     "TRUSTED INTAKE", "INDEPENDENT POLICY AUTHORITY"):
        if required not in roadmap_svg_source:
            raise SystemExit(f"OK AI diagram missing security boundary: {required}")
    if re.search(r"\bOK-\d+\b|kubernauts\.atlassian\.net", roadmap_html, re.I):
        raise SystemExit("Private Jira reference in public OK AI roadmap")
    ai_css = (SITE / "assets/openkubes-theme.css").read_text(encoding="utf-8")
    for required in (".ok-ai-oversight", ".ok-ai-roadmap__card h3", "@media(max-width:900px)"):
        if required not in ai_css:
            raise SystemExit(f"OK AI compact responsive CSS missing: {required}")
    glossary_html = (SITE / "ai" / "ai-glossary-newbies" / "index.html")
    if not glossary_html.is_file():
        raise SystemExit("Missing AI Glossary rendered page")
    glossary_text = glossary_html.read_text(encoding="utf-8")
    for heading in ("Stage 1", "Stage 2", "Stage 3", "Stage 4"):
        if heading not in glossary_text:
            raise SystemExit(f"AI Glossary incomplete: {heading}")
    ai_html = (SITE / "ai" / "index.html").read_text(encoding="utf-8")
    if "Open WebUI" not in ai_html or "OpenClaw" not in ai_html:
        raise SystemExit("OK AI overview incomplete")
    # Require all OK Observability pages in the generated preview.
    for observability_path in (
        "observability/index.html",
        "observability/stack/index.html",
        "observability/contract/index.html",
        "observability/installation/index.html",
    ):
        if not (SITE / observability_path).is_file():
            raise SystemExit(f"Missing OK Observability page: {observability_path}")
    observability_html = (SITE / "observability" / "index.html").read_text(encoding="utf-8")
    if "Observability Capability" not in observability_html or "Capability Contract" not in observability_html:
        raise SystemExit("OK Observability overview incomplete")
    console_html = SITE / "console" / "index.html"
    if not console_html.is_file():
        raise SystemExit("Missing OK Console generated page")
    product = console_html.read_text(encoding="utf-8")
    movie = "assets/videos/openkubes-console-v1.2.5.mp4"
    if not (SITE / movie).is_file() or f'src="/{movie}"' not in product:
        raise SystemExit("Missing Console video")
    plain = re.sub(r"<[^>]+>", "", product)
    for reference in ("https://trainer.openkubes.org/", "curl -fsSL https://get.openkubes.ai/ok-console",
                      "oci://ghcr.io/openkubes/charts/ok-console", "--version 1.2.5"):
        if reference not in product and reference not in plain:
            raise SystemExit(f"Missing Console installation reference: {reference}")
    # Ensure the contributor Tutorials section and CAPD diagram are generated.
    for tutorial_path in (
        "tutorials/index.html",
        "tutorials/capd-local-dev-environment/index.html",
        "tutorials/capd-local-network.svg",
        "tutorials/capi-controller-hierarchy.svg",
        "tutorials/capd-vs-byoh-infrastructure.svg",
    ):
        if not (SITE / tutorial_path).is_file():
            raise SystemExit(f"Missing Tutorials output: {tutorial_path}")
    tutorials_html = (SITE / "tutorials" / "index.html").read_text(encoding="utf-8")
    capd_html = (SITE / "tutorials" / "capd-local-dev-environment" / "index.html").read_text(encoding="utf-8")
    if "Build a Local OpenKubes BYOH Development Environment with CAPD" not in tutorials_html:
        raise SystemExit("Tutorials landing page is missing the CAPD contributor tutorial")
    if "capd-local-network.svg" not in capd_html:
        raise SystemExit("CAPD tutorial is missing its network diagram reference")
    for diagram in ("capi-controller-hierarchy.svg", "capd-vs-byoh-infrastructure.svg"):
        if diagram not in capd_html:
            raise SystemExit(f"CAPD tutorial is missing diagram reference: {diagram}")
    if '<a href="/tutorials/">Tutorials</a>' not in capd_html:
        raise SystemExit("Shared Material page navigation is missing Tutorials")
    # Security First must be first in Architecture nav, with a real vector asset.
    security_page = SITE / "architecture" / "security-first" / "index.html"
    security_svg = SITE / "architecture" / "security-first.svg"
    if not security_page.is_file() or not security_svg.is_file():
        raise SystemExit("Missing Security First article or SVG")
    security_html = security_page.read_text(encoding="utf-8")
    if "Security First: Why OpenKubes Starts with Security" not in security_html or "security-first.svg" not in security_html:
        raise SystemExit("Security First article not rendered with diagram")
    svg_source = security_svg.read_text(encoding="utf-8")
    if "<svg" not in svg_source or "<image" in svg_source or "data:image/" in svg_source:
        raise SystemExit("Security First must be native SVG, not embedded raster")
    if "ADR-Platform-000" not in svg_source or "SECURITY FIRST" not in svg_source:
        raise SystemExit("Security First SVG missing foundation labels")
    models_svg = SITE / "architecture" / "kubernetes-models-simple.svg"
    if not models_svg.is_file():
        raise SystemExit("Missing simplified Kubernetes models SVG")
    models_source = models_svg.read_text(encoding="utf-8")
    if "<svg" not in models_source or "<image" in models_source or "data:image/" in models_source:
        raise SystemExit("Kubernetes models diagram must be native vector SVG")
    for label in ("Classic / BYOH", "vCluster", "VNC / KubeVirt", "HCP"):
        if label not in models_source:
            raise SystemExit(f"Kubernetes models diagram missing label: {label}")
    if "kubernetes-models-simple.svg" not in security_html:
        raise SystemExit("Security First article is missing model diagram")
    if "ok-security-models-figure" not in security_html:
        raise SystemExit("Security First model diagram link and responsive wrapper absent")
    if 'href="/architecture/kubernetes-models-simple.svg"' not in security_html:
        raise SystemExit("Kubernetes models diagram does not link to the correct full-size SVG URL")
    if 'src="/architecture/kubernetes-models-simple.svg"' not in security_html:
        raise SystemExit("Kubernetes models image does not use its published root-relative SVG URL")
    if 'href="kubernetes-models-simple.svg"' in security_html or 'src="kubernetes-models-simple.svg"' in security_html:
        raise SystemExit("Relative models SVG links break under /architecture/security-first/")
    styles = (SITE / "assets" / "openkubes-theme.css").read_text(encoding="utf-8")
    if ".ok-security-models-figure" not in styles or "max-width: 768px" not in styles:
        raise SystemExit("Kubernetes models mobile layout CSS missing")
    navigation = (ROOT / "mkdocs.yml").read_text(encoding="utf-8")
    if navigation.index("- Security First: architecture/security-first.md") > navigation.index("- CAPI Overview: architecture/capi/index.md"):
        raise SystemExit("Security First must precede CAPI in Architecture navigation")
    # Research navigation and publication boundaries.
    # Public Research must never expose private Jira ticket IDs or private URLs.
    # Scan source-owned pages and rendered HTML to catch future regressions.
    research_sources = ROOT / "website" / "pages" / "research"
    research_outputs = SITE / "research"
    for candidate in list(research_sources.rglob("*.md")) + list(research_outputs.rglob("*.html")):
        body = candidate.read_text(encoding="utf-8")
        if re.search(r"\bOK-\d+\b|kubernauts\.atlassian\.net", body, flags=re.I):
            raise SystemExit(f"Private Jira reference in public Research: {candidate}")
    for research_path in ("research/index.html", "research/security/index.html",
                          "research/security/hitl-hotl-policy-bounded-autonomy/index.html",
                          "research/experiments/index.html"):
        if not (SITE / research_path).is_file():
            raise SystemExit(f"Missing Research page: {research_path}")
    research_html = (SITE / "research/security/hitl-hotl-policy-bounded-autonomy/index.html").read_text(encoding="utf-8")
    # Verify stable maturity concepts, not a brittle exact editorial sentence.
    research_text = research_html.lower()
    for label in ("research paper 001", "reviewed research", "adr-035",
                  "standing mandate", "production"):
        if label not in research_text:
            raise SystemExit(f"Research maturity concept absent: {label}")
    if not re.search(r"new (?:accepted )?normative adr|new adr", research_text):
        raise SystemExit("Research paper does not explain the future HOTL ADR requirement")
    if not re.search(r"not a (?:deployed system diagram|production deployment)|not.*production[- ]approved", research_text):
        raise SystemExit("Research paper does not distinguish research from production")
    if '<a href="/research/">Research</a>' not in research_html:
        raise SystemExit("Shared Material navigation missing Research")
    lightbox_js = SITE / "assets/openkubes-research-lightbox.js"
    if not lightbox_js.is_file():
        raise SystemExit("Research lightbox JavaScript not staged")
    lightbox_source = lightbox_js.read_text(encoding="utf-8")
    for required in ('showModal()', 'dialog.addEventListener("close"', 'event.preventDefault()'):
        if required not in lightbox_source:
            raise SystemExit(f"Research lightbox missing required behavior: {required}")
    if "openkubes-research-lightbox.js" not in research_html:
        raise SystemExit("Research lightbox JavaScript not loaded on paper")
    # Every diagram-bearing public page must load the shared lightbox script.
    # Overview thumbnails with article destinations retain their normal navigation.
    for marker in ('document.querySelectorAll(".md-content img[src]")',
                   'anchor && !isSvgUrl(anchor.getAttribute("href"))',
                   'event.key === "Enter"', 'event.key === " "',
                   'dialog.showModal()', 'dialog.addEventListener("close"'):
        if marker not in lightbox_source:
            raise SystemExit(f"Sitewide SVG lightbox safety or accessibility rule missing: {marker}")
    svg_diagram_pages = (
        "architecture/index.html",
        "architecture/security-first/index.html",
        "architecture/capi/blueprint/index.html",
        "research/index.html",
        "research/security/hitl-hotl-policy-bounded-autonomy/index.html",
        "open-universe/index.html",
        "tutorials/capd-local-dev-environment/index.html",
        "tutorials/ok-cli-v1.0.1-getting-started/index.html",
        "ai/agentic-operations-hands-on/index.html",
        "kubeception-v2/index.html",
        "nvidia-confidential-containers-agent-authority/index.html",
        "openkubes-byoh-controller/index.html",
        "if-we-built-kubernetes-today/index.html",
        "openshell-meets-openkubes/index.html",
        "agentic-operations-reference-architecture/index.html",
        "vault-secret-contract-blog-post/index.html",
        "the-contract-is-the-guardrail-blog-post/index.html",
    )
    for relative in svg_diagram_pages:
        page = SITE / relative
        if not page.is_file():
            raise SystemExit(f"Diagram page missing: {relative}")
        diagram_html = page.read_text(encoding="utf-8")
        if "openkubes-research-lightbox.js" not in diagram_html:
            raise SystemExit(f"Sitewide SVG lightbox script missing on: {relative}")
        if not re.search(r"<img[^>]+\.svg", diagram_html, re.I):
            raise SystemExit(f"Expected inline SVG diagram missing on: {relative}")
    research_svg = SITE / "research/security/policy-bounded-autonomy.svg"
    if not research_svg.is_file():
        raise SystemExit("Research architecture SVG missing")
    research_source = research_svg.read_text(encoding="utf-8")
    if "<svg" not in research_source or "<image" in research_source or "data:image/" in research_source:
        raise SystemExit("Research architecture must be native SVG, without embedded raster")
    if "FUTURE HOTL" not in research_source or "RESEARCH" not in research_source:
        raise SystemExit("Research diagram is missing future-HOTL maturity labels")
    if not re.search(r'<img[^>]+src="[^"]*policy-bounded-autonomy\.svg"', research_html):
        raise SystemExit("Research paper diagram not embedded")
    research_index_html = (SITE / "research/index.html").read_text(encoding="utf-8")
    if not re.search(r'<img[^>]+src="[^"]*policy-bounded-autonomy\.svg"', research_index_html):
        raise SystemExit("Research landing diagram preview missing")
    # Check imported, pinned CAPI architecture pages, ADRs and SVG assets.
    capi = SITE / "architecture" / "capi"
    for required in ("index.html", "blueprint/index.html", "decisions/index.html"):
        if not (capi / required).is_file():
            raise SystemExit(f"Missing CAPI architecture page: {required}")
    expected_adrs = (
        "ADR-CAPI-001-management-topologies",
        "ADR-CAPI-002-git-source-of-truth",
        "ADR-CAPI-003-ownership-fencing",
        "ADR-CAPI-004-disposable-bootstrap",
        "ADR-CAPI-005-git-velero-recovery",
        "ADR-CAPI-006-blue-green-handover",
        "ADR-CAPI-007-disaster-recovery",
    )
    for slug in expected_adrs:
        if not (capi / "decisions" / slug / "index.html").is_file():
            raise SystemExit(f"Missing imported CAPI ADR: {slug}")
    article = (capi / "blueprint" / "index.html").read_text(encoding="utf-8")
    for name in ("management-topologies.svg", "bootstrap-pivot.svg",
                 "blue-green-handover.svg", "disaster-recovery.svg"):
        if not (capi / "diagrams" / name).is_file() or name not in article:
            raise SystemExit(f"CAPI architecture diagram missing or unlinked: {name}")
    for phrase in ("Management is replaceable", "Workload clusters remain",
                   "production-readiness"):
        if phrase not in article:
            raise SystemExit(f"CAPI blueprint status/principle missing: {phrase}")
    # Ensure Developer Workspace pages are generated and linked in the new nav.
    for workspace_path in (
        "developer-workspace/index.html",
        "developer-workspace/architecture/index.html",
        "developer-workspace/coding-agents/index.html",
        "developer-workspace/status/index.html",
        "developer-workspace/tutorial/index.html",
    ):
        if not (SITE / workspace_path).is_file():
            raise SystemExit(f"Missing Developer Workspace page: {workspace_path}")
    workspace_html = (SITE / "developer-workspace" / "index.html").read_text(encoding="utf-8")
    if "Developer Workspace" not in workspace_html or "OpenCode" not in workspace_html:
        raise SystemExit("Developer Workspace overview incomplete")
    parser = Refs()
    parser.feed(html)
    missing = []
    for href in parser.refs:
        href = href.split("#", 1)[0].split("?", 1)[0]
        if not href or href.startswith(("http:", "https:", "mailto:", "//", "data:")):
            continue
        if href.startswith("/"):
            # Only validate known legacy article URLs; other site routes are out of scope.
            if href.strip("/") in ARTICLES and not (SITE / href.strip("/") / "index.html").is_file():
                missing.append(href)
            continue
        path = (SITE / href).resolve()
        if not path.is_relative_to(SITE.resolve()) or not path.is_file():
            missing.append(href)
    for section in ("features", "architecture", "research", "blog", "community"):
        if not (SITE / section / "index.html").is_file():
            missing.append("/" + section + "/")
    for slug in ARTICLES:
        if not (SITE / slug / "index.html").is_file():
            missing.append("/" + slug + "/")
    for path in ("docs/byoh/advanced-guide/index.html", "search/search_index.json"):
        if not (SITE / path).is_file():
            missing.append(path)
    for source in (ROOT / "docs").rglob("*"):
        if source.is_file():
            relative = source.relative_to(ROOT / "docs")
            if relative.as_posix() in ("CNAME", "index.html"):
                continue
            target = SITE / relative
            if not target.is_file() or target.read_bytes() != source.read_bytes():
                missing.append("/" + relative.as_posix())
    # Published vision article must contain the conceptual architecture diagram and source asset.
    vision_html = (SITE / "if-we-built-kubernetes-today" / "index.html").read_text(encoding="utf-8")
    diagram_rel = "media/human-governance-cmcp-mcp-architecture.svg"
    if "From Human Authority to Verifiable Execution" not in vision_html or diagram_rel not in vision_html:
        missing.append("vision article architecture diagram or caption")
    if not (SITE / diagram_rel).is_file():
        missing.append("/" + diagram_rel)
    if missing:
        raise SystemExit("Preview missing files/links: " + ", ".join(sorted(set(missing))))
    print(f"Homepage, media, {len(ARTICLES)} permalink articles, docs and search checks passed.")

if __name__ == "__main__":
    main()

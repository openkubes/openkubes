#!/usr/bin/env python3
"""Stage selected public articles and media without editing source docs."""
import argparse
from pathlib import Path
import shutil
from blog_editorial_dates import stage_article
from founder_article import stage_founder_article
from public_knowledge_graph import stage_public_graph

ROOT = Path(__file__).resolve().parents[2]
SOURCE = ROOT / "docs"
TARGET = ROOT / ".mkdocs-staging"
ARTICLES = (
    "kubeception-v2.md",
    "nvidia-confidential-containers-agent-authority.md",
    "openkubes-byoh-controller.md",
    "bring-your-own-host-keep-your-own-host.md",
    "if-we-built-kubernetes-today.md",
    "openshell-meets-openkubes.md",
    "developer-workspace-blog-post.md",
    "learn-from-beam-build-on-openkubes.md",
    "agentic-operations-reference-architecture.md",
    "vault-secret-contract-blog-post.md",
    "the-contract-is-the-guardrail-blog-post.md",
    "openkubes-self-healing-blog-post.md",
    "openkubes-blog-post.md",
    "openkubes-ai-immortal-mind-manifesto.md",
)
def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--preview-autonomy", action="store_true",
                        help="Include the bilingual founder article in the review artifact.")
    args = parser.parse_args()
    if not (TARGET / "index.md").exists():
        raise SystemExit("Run build-docs.py first.")
    for name in ARTICLES:
        if not (SOURCE / name).is_file():
            raise SystemExit(f"Missing legacy article: {name}")
        stage_article(SOURCE / name, TARGET / name, ROOT)
    # Keep the historical article intact; add a current guide link in the projection.
    with (TARGET / "openkubes-byoh-controller.md").open("a", encoding="utf-8") as article:
        article.write("\n\n**Documentation update:** See the [BYOH Advanced Guide](docs/byoh/advanced-guide/index.md) for the later lab-validated in-place upgrade results and remaining limitations.\n")
    pages = ROOT / "website" / "pages"
    with (TARGET / "openkubes-byoh-controller.md").open("a", encoding="utf-8") as article:
        article.write("\n\n**Engineering follow-up:** [Bring Your Own Host. Keep Your Own Host.](/bring-your-own-host-keep-your-own-host/) documents the November 24 five-host in-place upgrade and its limitations.\n")
    for section in ("features", "architecture", "blog", "community"):
        source_page = pages / section / "index.md"
        if not source_page.is_file():
            raise SystemExit(f"Missing standalone page: {source_page}")
        destination = TARGET / section
        destination.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source_page, destination / "index.md")
    stage_founder_article(pages / "blog", TARGET / "blog", preview=args.preview_autonomy)
    for asset in ("build-your-own-neocloud.md", "byon-en.svg", "byon-de.svg", "byon-en.png", "byon-de.png"):
        shutil.copy2(pages / "blog" / asset, TARGET / "blog" / asset)
    feature_diagram = pages / "features/platform-capabilities.svg"
    if not feature_diagram.is_file() or feature_diagram.is_symlink():
        raise SystemExit("Missing native Features diagram")
    shutil.copy2(feature_diagram, TARGET / "features/platform-capabilities.svg")
    # Stage the lifecycle engine target architecture and native diagrams.
    lifecycle_source = pages / "infrastructure" / "lifecycle-engine"
    lifecycle_target = TARGET / "infrastructure" / "lifecycle-engine"
    lifecycle_target.mkdir(parents=True, exist_ok=True)
    for filename in ("index.md", "01-architecture-overview.svg", "02-lifecycle-flow.svg",
                     "03-state-identity-isolation.svg", "04-infrastructure-independence.svg"):
        src = lifecycle_source / filename
        if not src.is_file() or src.is_symlink():
            raise SystemExit(f"Missing Lifecycle Engine asset: {src}")
        shutil.copy2(src, lifecycle_target / filename)
    # Architecture Security First article and its native SVG illustration.
    architecture_source = pages / "architecture"
    architecture_target = TARGET / "architecture"
    for filename in ("security-first.md", "security-first.svg", "kubernetes-models-simple.svg", "autonomous-software-engineering.md", "openkubes-ase-architecture.svg"):
        source_page = architecture_source / filename
        if not source_page.is_file() or source_page.is_symlink():
            raise SystemExit(f"Missing Security First page or SVG: {source_page}")
        shutil.copy2(source_page, architecture_target / filename)
    # Architecture Series: stage only the explicitly published source files.
    series_target = architecture_target / "series"
    series_target.mkdir(parents=True, exist_ok=True)
    for filename in ("index.md", "sovereign-kubernetes-stack.md", "sovereign-stack.svg", "context-grounds.md", "context-grounds.svg"):
        source_page = architecture_source / "series" / filename
        if not source_page.is_file() or source_page.is_symlink():
            raise SystemExit(f"Missing Architecture Series source: {source_page}")
        shutil.copy2(source_page, series_target / filename)
    # Stage the Research section without making production-readiness claims.
    research_source = pages / "research"
    research_target = TARGET / "research"
    for relative in ("index.md", "security/index.md",
                     "security/hitl-hotl-policy-bounded-autonomy.md",
                     "experiments/index.md", "security/policy-bounded-autonomy.svg"):
        src = research_source / relative
        if not src.is_file() or src.is_symlink():
            raise SystemExit(f"Missing Research page: {src}")
        dest = research_target / relative
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(src, dest)
    # Stage the Open Universe landing page and vector illustration.
    universe_source = pages / "open-universe"
    universe_target = TARGET / "open-universe"
    universe_target.mkdir(parents=True, exist_ok=True)
    for filename in ("index.md", "family.md", "open-universe-family.svg", "open-universe-radar.svg"):
        src = universe_source / filename
        if not src.is_file():
            raise SystemExit(f"Missing Open Universe source: {src}")
        shutil.copy2(src, universe_target / filename)
    guide = pages / "community" / "how-to-update-docs.md"
    if not guide.is_file():
        raise SystemExit(f"Missing community contribution guide: {guide}")
    shutil.copy2(guide, TARGET / "community" / "how-to-update-docs.md")
    for filename in ("contributors.md", "testing.md", "faq.md", "support.md"):
        page = pages / "community" / filename
        if not page.is_file() or page.is_symlink():
            raise SystemExit(f"Missing Community source: {page}")
        shutil.copy2(page, TARGET / "community" / filename)
    # Stage the dedicated OK AI capability pages from source-owned Markdown.
    ai_source = pages / "ai"
    ai_target = TARGET / "ai"
    ai_target.mkdir(parents=True, exist_ok=True)
    for filename in ("index.md", "chat-preview.md", "open-webui.md", "openclaw.md", "kagent-platform-diagnostics.md", "agentic-operations.md", "ai-glossary-newbies.md", "ai-roadmap.md",
                     "ai-four-agents-security-architecture.svg"):
        source_page = ai_source / filename
        if not source_page.is_file():
            raise SystemExit(f"Missing OK AI page: {source_page}")
        shutil.copy2(source_page, ai_target / filename)
    # The W-JAX landing page is source-owned under docs/ai, with pinned diagrams.
    lab_source = SOURCE / "ai" / "agentic-operations-hands-on.md"
    if not lab_source.is_file():
        raise SystemExit(f"Missing W-JAX hands-on landing page: {lab_source}")
    shutil.copy2(lab_source, ai_target / lab_source.name)
    lab_assets = SOURCE / "ai" / "assets" / "wjax-2026"
    if not lab_assets.is_dir():
        raise SystemExit(f"Missing W-JAX diagram assets: {lab_assets}")
    shutil.copytree(lab_assets, ai_target / "assets" / "wjax-2026", dirs_exist_ok=True)
    # Stage the source-owned OK Observability capability pages.
    observability_source = pages / "observability"
    observability_target = TARGET / "observability"
    observability_target.mkdir(parents=True, exist_ok=True)
    for filename in ("index.md", "stack.md", "contract.md", "installation.md"):
        source_page = observability_source / filename
        if not source_page.is_file():
            raise SystemExit(f"Missing OK Observability page: {source_page}")
        shutil.copy2(source_page, observability_target / filename)
    # Stage OK Console: nav references console/index.md, not its source path.
    console_source = pages / "console" / "index.md"
    if not console_source.is_file():
        raise SystemExit(f"Missing OK Console page: {console_source}")
    console_target = TARGET / "console"
    console_target.mkdir(parents=True, exist_ok=True)
    shutil.copy2(console_source, console_target / "index.md")
    # Stage the source-owned Tutorials section and its local diagram assets.
    tutorials_source = pages / "tutorials"
    tutorials_target = TARGET / "tutorials"
    tutorials_target.mkdir(parents=True, exist_ok=True)
    for filename in ("index.md", "capd-local-dev-environment.md", "ok-cli-v1.0.1-getting-started.md", "hitl-hotl-agentic-recovery.md", "ok-cli-v1.0.1-management-workflow.svg", "capd-local-network.svg", "capi-controller-hierarchy.svg", "capd-vs-byoh-infrastructure.svg"):
        source_page = tutorials_source / filename
        if not source_page.is_file():
            raise SystemExit(f"Missing Tutorials page or asset: {source_page}")
        shutil.copy2(source_page, tutorials_target / filename)
    # Stage the source-owned Developer Workspace capability pages.
    workspace_source = pages / "developer-workspace"
    workspace_target = TARGET / "developer-workspace"
    workspace_target.mkdir(parents=True, exist_ok=True)
    for filename in ("index.md", "architecture.md", "coding-agents.md", "status.md", "tutorial.md"):
        source_page = workspace_source / filename
        if not source_page.is_file():
            raise SystemExit(f"Missing Developer Workspace page: {source_page}")
        shutil.copy2(source_page, workspace_target / filename)
    # Public, bilingual legal pages are authored separately from internal review drafts.
    legal_source = pages / "legal"
    for name in ("imprint", "privacy"):
        src = legal_source / (name + ".md")
        if not src.is_file():
            raise SystemExit(f"Missing public legal source: {src}")
        dest = TARGET / "legal" / name
        dest.mkdir(parents=True, exist_ok=True)
        shutil.copy2(src, dest / "index.md")
    # Preserve the historical getting-started entry point as a rendered page.
    # Relative repository links in its source README point outside docs/.
    getting_started = SOURCE / "getting-started" / "README.md"
    if not getting_started.is_file():
        raise SystemExit("Legacy getting-started README missing")
    page = getting_started.read_text(encoding="utf-8")
    page = page.replace("](../../", "](https://github.com/openkubes/openkubes/blob/main/")
    entrypoint = TARGET / "getting-started"
    entrypoint.mkdir(parents=True, exist_ok=True)
    (entrypoint / "index.md").write_text(page, encoding="utf-8")
    journey = getting_started.parent / "learning-journey.svg"
    if not journey.is_file() or journey.is_symlink():
        raise SystemExit("Missing native Getting Started diagram")
    shutil.copy2(journey, entrypoint / journey.name)
    for source in SOURCE.glob("*.svg"):
        shutil.copy2(source, TARGET / source.name)
    logo = SOURCE / "openkubes-logo.png"
    if not logo.is_file():
        raise SystemExit("Legacy logo is missing.")
    shutil.copy2(logo, TARGET / logo.name)
    shared_css = ROOT / "website" / "assets" / "openkubes-navigation.css"
    if not shared_css.is_file():
        raise SystemExit("Shared navigation CSS missing")
    (TARGET / "assets").mkdir(exist_ok=True)
    shutil.copy2(shared_css, TARGET / "assets" / shared_css.name)
    theme_css = ROOT / "website" / "assets" / "openkubes-theme.css"
    if not theme_css.is_file():
        raise SystemExit("Shared theme CSS missing")
    shutil.copy2(theme_css, TARGET / "assets" / theme_css.name)
    for name in ("openkubes-branding.css", "openkubes-branding.js",
                 "openkubes-console-gallery.css", "openkubes-console-carousel.js",
                 "openkubes-research-lightbox.js"):
        source = ROOT / "website" / "assets" / name
        if not source.is_file():
            raise SystemExit(f"Missing website asset: {source}")
        shutil.copy2(source, TARGET / "assets" / name)
    shutil.copytree(ROOT / "website/assets/images/console",
                    TARGET / "assets/images/console", dirs_exist_ok=True)
    movie = Path("assets/videos/openkubes-console-v1.2.5.mp4")
    (TARGET / movie.parent).mkdir(exist_ok=True)
    shutil.copy2(ROOT / "website" / movie, TARGET / movie)
    media = SOURCE / "media"
    if not media.is_dir():
        raise SystemExit("Legacy media directory not found.")
    shutil.copytree(media, TARGET / "media", dirs_exist_ok=True)
    stage_public_graph(TARGET)
    print(f"Staged {len(ARTICLES)} public articles and homepage assets.")

if __name__ == "__main__":
    main()

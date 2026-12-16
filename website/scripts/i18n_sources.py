"""Project registered German sources into the MkDocs stage and build route pairs."""

from collections import Counter
from hashlib import sha256
import json
from pathlib import Path, PurePosixPath
import re
import shutil
import sys
from urllib.parse import unquote, urlsplit, urlunsplit

ROOT = Path(__file__).resolve().parents[2]
EN_STAGE = ROOT / ".mkdocs-staging"
DE_STAGE = ROOT / ".mkdocs-staging-de"
DE_SOURCE = ROOT / "website/pages/de"
REGISTRY = ROOT / "website/i18n/sources.json"
RUNTIME = DE_STAGE / ".locale-routes.json"
LOCALE_CSS = "assets/openkubes-language-switcher.css"
HOME_TRANSLATION = "home.de.yml"
EN_ARTICLE_SRC = "blog/autonomy-is-earned-not-promised.md"
DE_ARTICLE_SRC = "blog/autonomie-wird-nicht-versprochen-sondern-verdient.md"
LEGACY_ARTICLE = "/blog/autonomie-wird-nicht-versprochen-sondern-verdient/"
RAW_PAGES = (
    "OpenKubes-Presentation.html",
    "aia-at-the-gate-medium-ready.html",
    "knowledge-graph-template.html",
    "openkubes_knowledge_graph_force_layout.html",
    "knowledge-graph/viewer.html",
)
FENCE = re.compile(r"(?m)^[ \t]*(`{3,}|~{3,})[^\n]*\n[\s\S]*?^[ \t]*\1[ \t]*$")
INLINE = re.compile(r"(?<!`)`([^`\n]+)`(?!`)")
VERSION = re.compile(r"\bv\d+(?:\.\d+){1,2}(?:-(?:pre|rc|alpha|beta)(?:\.\d+)?)?\b")
PUBLISH_ARCHIVE = "archive/index.md"
ARCHIVE_LINK = re.compile(r"(\]\()([^\s)]+)(\))")


def page_route(relative):
    path = PurePosixPath(relative)
    parent = "" if path.parent == PurePosixPath(".") else path.parent.as_posix() + "/"
    return "/" + parent + ("" if path.stem.lower() in {"index", "readme"} else path.stem + "/")


def archive_source(relative):
    # README.md has a public legacy permalink, independent of the archive index.
    path = PurePosixPath(relative)
    if path.stem.lower() in {"readme", "index"}:
        path = path.with_name(path.stem.lower() + "-legacy.md")
    return "archive/" + path.as_posix()


def fingerprint(path):
    # Compare source text byte for byte after the same Git newline normalization.
    content = path.read_bytes()
    if path.name == PurePosixPath(EN_ARTICLE_SRC).name:
        content = re.sub(rb"(?m)^draft: (?:true|false)$", b"draft: release-gate", content, count=1)
    return sha256(content).hexdigest()


def source_pairs():
    legacy_aliases = {}
    records = {}
    article_enabled = (EN_STAGE / EN_ARTICLE_SRC).exists()
    for path in sorted(EN_STAGE.rglob("*.md")):
        relative = path.relative_to(EN_STAGE).as_posix()
        if relative in {DE_ARTICLE_SRC, PUBLISH_ARCHIVE}:
            continue
        identity = "staged/" + relative
        source = {
            "index.md": ROOT / "docs/index.html",
            "blog/index.md": ROOT / "website/pages/blog/index.md",
        }.get(relative, path)
        de_relative = DE_ARTICLE_SRC if relative == EN_ARTICLE_SRC else relative
        de_source = HOME_TRANSLATION if relative == "index.md" else de_relative
        records[identity] = (source, de_source, page_route(relative), "/de" + page_route(de_relative))
    for path in sorted((ROOT / "docs").rglob("*.md")):
        relative = path.relative_to(ROOT / "docs")
        html_route = "/" + relative.with_suffix(".html").as_posix()
        projected = {
            "getting-started/README.md": "getting-started/index.md",
            "ai/agentic-operations-hands-on.md": "ai/agentic-operations-hands-on.md",
        }.get(relative.as_posix(), relative.as_posix())
        if "staged/" + projected in records:
            legacy_aliases[html_route] = "/de" + page_route(projected)
            continue
        translated = archive_source(relative)
        records["docs/" + relative.as_posix()] = (
            path, translated, html_route, "/de" + page_route(translated)
        )
    for relative in RAW_PAGES:
        source = ROOT / "docs" / ("knowledge-graph-template.html" if relative == "knowledge-graph/viewer.html" else relative)
        translation = "knowledge-graph/ui.de.yml" if relative in {
            "knowledge-graph-template.html", "knowledge-graph/viewer.html"
        } else relative
        records["raw/" + relative] = (source, translation, "/" + relative, "/de/" + relative)

    return records, legacy_aliases, article_enabled


def diagram_sources():
    for translated in sorted(DE_SOURCE.rglob("*.svg")):
        relative = translated.relative_to(DE_SOURCE).as_posix()
        candidates = [Path(relative), Path(relative).with_suffix(".png")]
        source = next((base / candidate for base in (EN_STAGE, ROOT / "docs") for candidate in candidates
                       if (base / candidate).is_file()), None)
        if source is not None:
            yield relative, source


def sync_registry():
    records, _, _ = source_pairs()
    items = {
        key: {"source_sha256": fingerprint(path), "german": relative}
        for key, (path, relative, _, _) in records.items()
    }
    for relative, source in diagram_sources():
        items["diagram/" + relative] = {"source_sha256": fingerprint(source), "german": relative}
    # Keep the English-side editorial record for the paired article while the
    # published build excludes a coordinated draft withdrawal.
    existing = json.loads(REGISTRY.read_text(encoding="utf-8")) if REGISTRY.is_file() else {}
    key = "staged/" + EN_ARTICLE_SRC
    if key not in items and key in existing:
        items[key] = existing[key]
    REGISTRY.parent.mkdir(parents=True, exist_ok=True)
    REGISTRY.write_text(json.dumps(items, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
                        encoding="utf-8")


def code_blocks(text):
    return [match[0].split("\n", 1)[1] for match in FENCE.finditer(text)]


def project_archive(text, source):
    def rewrite(match):
        target = urlsplit(match[2])
        if target.scheme or target.netloc or target.path.startswith("/") or not target.path:
            return match[0]
        candidate = (source.parent / unquote(target.path)).resolve()
        docs = ROOT / "docs"
        if candidate.is_relative_to(docs) and candidate.is_file():
            published = candidate.with_suffix(".html") if candidate.suffix == ".md" else candidate
            path = "/" + published.relative_to(docs).as_posix()
        elif candidate.is_relative_to(ROOT):
            path = "https://github.com/openkubes/openkubes/blob/main/" + candidate.relative_to(ROOT).as_posix()
        else:
            return match[0]
        parsed = urlsplit(path)
        return match[1] + urlunsplit((parsed.scheme, parsed.netloc, parsed.path, target.query, target.fragment)) + match[3]

    # Code and examples retain literal Markdown syntax.
    pieces = []
    end = 0
    for block in FENCE.finditer(text):
        pieces.append(ARCHIVE_LINK.sub(rewrite, text[end:block.start()]))
        pieces.append(block[0])
        end = block.end()
    pieces.append(ARCHIVE_LINK.sub(rewrite, text[end:]))
    return "".join(pieces)


def stage():
    records, legacy_aliases, article_enabled = source_pairs()
    manifest = json.loads(REGISTRY.read_text(encoding="utf-8"))
    errors = []
    for key, (source, relative, _, _) in records.items():
        translated = EN_STAGE / DE_ARTICLE_SRC if relative == DE_ARTICLE_SRC else DE_SOURCE / relative
        if not translated.is_file():
            errors.append(f"{key}: German source missing ({relative})")
        elif manifest.get(key) != {"source_sha256": fingerprint(source), "german": relative}:
            errors.append(f"{key}: review the translation against the current English source")
        elif source.suffix == ".md" and relative != DE_ARTICLE_SRC:
            english = source.read_text(encoding="utf-8")
            german = translated.read_text(encoding="utf-8")
            if code_blocks(english) != code_blocks(german):
                errors.append(f"{key}: fenced code contents changed in translation")
            if Counter(INLINE.findall(english)) != Counter(INLINE.findall(german)):
                errors.append(f"{key}: inline code contents changed in translation")
            if Counter(VERSION.findall(english)) != Counter(VERSION.findall(german)):
                errors.append(f"{key}: pinned versions changed in translation")
    for relative, source in diagram_sources():
        if manifest.get("diagram/" + relative) != {"source_sha256": fingerprint(source), "german": relative}:
            errors.append(f"{relative}: review the localized diagram against its English source")
    for key in manifest:
        if key.startswith("diagram/") and not (DE_SOURCE / manifest[key]["german"]).is_file():
            errors.append(f"{key}: German diagram missing")
    if errors:
        raise SystemExit("German translation validation failed:\n" + "\n".join(errors))

    if DE_STAGE.exists():
        shutil.rmtree(DE_STAGE)
    shutil.copytree(
        EN_STAGE, DE_STAGE,
        ignore=shutil.ignore_patterns("*.md", "*.html", "*.js", "*.css"),
    )
    for relative in DE_SOURCE.rglob("*.svg"):
        target = DE_STAGE / relative.relative_to(DE_SOURCE)
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(relative, target)
    shutil.copy2(ROOT / "website" / LOCALE_CSS, EN_STAGE / LOCALE_CSS)
    # MkDocs needs an index for navigation. The Pages build replaces its HTML
    # and search entry with the localized shared homepage.
    (DE_STAGE / "index.md").write_text("# Startseite\n", encoding="utf-8")
    for key, (source, relative, _, _) in records.items():
        if relative == DE_ARTICLE_SRC or relative.endswith((".html", ".yml")):
            continue
        target = DE_STAGE / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        translation = DE_SOURCE / relative
        if key.startswith("docs/"):
            target.write_text(project_archive(translation.read_text(encoding="utf-8"), source), encoding="utf-8")
        else:
            shutil.copy2(translation, target)

    archive = DE_STAGE / PUBLISH_ARCHIVE
    archive.parent.mkdir(parents=True, exist_ok=True)
    categories = [
        f"- [{html_link_title(relative)}]({relative.removeprefix('archive/')})"
        for key, (_, relative, _, _) in records.items() if key.startswith("docs/")
    ]
    archive.write_text("# Historisches Archiv\n\n"
                       "Historische Beiträge und Anleitungen aus dem OpenKubes-Projekt. "
                       "Der jeweils dokumentierte Stand und die beschriebenen Grenzen gelten weiterhin.\n\n"
                       + "\n".join(categories) + "\n", encoding="utf-8")

    en_archive = EN_STAGE / PUBLISH_ARCHIVE
    en_archive.parent.mkdir(parents=True, exist_ok=True)
    titles = [
        f"- [{source_heading(source)}]({url})"
        for key, (source, _, url, _) in records.items() if key.startswith("docs/")
    ]
    en_archive.write_text("# Historical archive\n\n"
                          "Earlier OpenKubes articles and guides retain the scope and limitations "
                          "of their original publication.\n\n"
                          + "\n".join(titles) + "\n", encoding="utf-8")

    if article_enabled:
        shutil.move(EN_STAGE / DE_ARTICLE_SRC, DE_STAGE / DE_ARTICLE_SRC)
        en_blog = EN_STAGE / "blog/index.md"
        text = en_blog.read_text(encoding="utf-8")
        old = f"]({PurePosixPath(DE_ARTICLE_SRC).name})"
        if text.count(old) != 1:
            raise ValueError(f"Expected a single German article link in {en_blog}")
        en_blog.write_text(text.replace(old, f" (Deutsch)](/de{LEGACY_ARTICLE})"), encoding="utf-8")
        de_blog = DE_STAGE / "blog/index.md"
        text = de_blog.read_text(encoding="utf-8")
        marker = "## Neueste Beiträge\n"
        entry = (
            "### [Autonomie wird nicht versprochen, sondern verdient.]"
            f"({PurePosixPath(DE_ARTICLE_SRC).name})\n\n"
            "Warum Autonomie im Infrastrukturbetrieb verdient werden muss und welche "
            "Grundlagen OpenKubes und Kubernautic dafür geschaffen haben.\n\n"
        )
        if text.count(marker) != 1:
            raise ValueError(f"Expected a latest-articles heading in {de_blog}")
        de_blog.write_text(text.replace(marker, marker + "\n" + entry, 1), encoding="utf-8")

    pairs = {en: de for _, _, en, de in records.values()}
    pairs["/archive/"] = "/de/archive/"
    pairs["/404.html"] = "/de/404.html"
    pairs["/docs/"] = "/de/docs/"
    RUNTIME.write_text(json.dumps({"pairs": pairs, "aliases": legacy_aliases, "article": article_enabled}),
                       encoding="utf-8")


def html_link_title(relative):
    return source_heading(DE_SOURCE / relative)


def source_heading(path):
    heading = re.search(r"(?m)^# (.*)$", path.read_text(encoding="utf-8"))
    return (heading[1] if heading else path.stem).replace("[", "\\[").replace("]", "\\]")


if __name__ == "__main__":
    {"stage": stage, "record-sources": sync_registry}[sys.argv[1]]()

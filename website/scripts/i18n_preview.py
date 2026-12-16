"""Stage the WP01 preview and provide locale context to the shared templates."""

from pathlib import Path
import shutil
import sys
from urllib.parse import urljoin

from jinja2 import Environment, FileSystemLoader, select_autoescape

ROOT = Path(__file__).resolve().parents[2]
EN_STAGE = ROOT / ".mkdocs-staging"
DE_STAGE = ROOT / ".mkdocs-staging-de"
SITE = ROOT / ".mkdocs-site"
SWITCHER_CSS = "assets/openkubes-language-switcher.css"
EN_ARTICLE = "/blog/autonomy-is-earned-not-promised/"
OLD_DE_ARTICLE = "/blog/autonomie-wird-nicht-versprochen-sondern-verdient/"
DE_ARTICLE = "/de" + OLD_DE_ARTICLE
PAIRS = {
    "/": "/de/",
    "/features/": "/de/features/",
    "/blog/": "/de/blog/",
    EN_ARTICLE: DE_ARTICLE,
}

EN_DESCRIPTIONS = {
    "/features/": "Explore OpenKubes capabilities, Kubernetes deployment models and documented validation.",
    "/blog/": "Architecture decisions, platform engineering lessons and implementation stories from OpenKubes.",
}


def switcher(path, lang):
    if lang == "de":
        peer = {de: en for en, de in PAIRS.items()}.get(path)
        return dict(lang=lang, target=peer or "/", label="English", paired=bool(peer))
    peer = PAIRS.get(path)
    return dict(lang=lang, target=peer or "/de/",
                label="Deutsch" if peer else "Deutsch · Startseite", paired=bool(peer))


def on_config(config):
    # Both builds point to the existing shared OpenKubes CSS and JS at the site root.
    if config.theme.get("language", "en") == "de":
        for key in ("extra_css", "extra_javascript"):
            config[key] = [f"/{asset}" for asset in config[key]]
    config.extra_css.append(f"/{SWITCHER_CSS}")


def on_page_context(context, *, page, config, nav):
    lang = config.theme.get("language", "en")
    if not page:
        return
    path = ("/de/" if lang == "de" else "/") + page.url
    selection = switcher(path, lang)
    context["language_switcher"] = selection
    context["site_root"] = urljoin(config.site_url, "/")
    if selection["paired"]:
        other = "en" if lang == "de" else "de"
        context["language_alternates"] = {
            lang: page.canonical_url,
            other: urljoin(config.site_url, selection["target"]),
        }
    if lang == "en" and path in EN_DESCRIPTIONS:
        page.meta.setdefault("description", EN_DESCRIPTIONS[path])


def on_template_context(context, *, template_name, config):
    if template_name == "404.html":
        context["language_switcher"] = switcher(None, config.theme.get("language", "en"))


def stage():
    if DE_STAGE.exists():
        shutil.rmtree(DE_STAGE)
    shutil.copytree(ROOT / "website/pages/de", DE_STAGE)
    shutil.copy2(ROOT / "website" / SWITCHER_CSS, EN_STAGE / SWITCHER_CSS)

    german = EN_STAGE / "blog/autonomie-wird-nicht-versprochen-sondern-verdient.md"
    shutil.move(german, DE_STAGE / "blog" / german.name)
    # The approved article refers to this diagram relative to its Markdown source.
    # Preserve the old SVG URL in the English/root artifact as well.
    shutil.copy2(EN_STAGE / "blog/kubernautic-autonomy-model-de.svg",
                 DE_STAGE / "blog/kubernautic-autonomy-model-de.svg")
    index = EN_STAGE / "blog/index.md"
    content = index.read_text(encoding="utf-8")
    old_link = f"]({german.name})"
    if content.count(old_link) != 1:
        raise ValueError(f"Expected a single German article link in {index}")
    index.write_text(content.replace(old_link, f" (Deutsch)]({DE_ARTICLE})"), encoding="utf-8")


def finish():
    env = Environment(loader=FileSystemLoader(ROOT / "website/overrides"),
                      autoescape=select_autoescape(("html",)))
    partial = env.get_template("partials/openkubes-language-switcher.html")

    # The separately rendered legacy homepage and historical .html articles
    # already have the global header. Give them the same switcher partial.
    for path in SITE.rglob("*.html"):
        if (SITE / "de") in path.parents:
            continue
        html = path.read_text(encoding="utf-8")
        marker = '<div class="ok-global-nav__socials">'
        if marker not in html or 'class="ok-language-switcher"' in html:
            continue
        route = "/" if path == SITE / "index.html" else "/" + path.relative_to(SITE).as_posix()
        switch = partial.render(language_switcher=switcher(route, "en"))
        html = html.replace(marker, marker + switch, 1)
        html = html.replace("</head>", f'<link rel="stylesheet" href="/{SWITCHER_CSS}">\n</head>', 1)
        if route == "/":
            html = html.replace("</head>", (
                '<link rel="alternate" hreflang="en" href="https://openkubes.org/">\n'
                f'<link rel="alternate" hreflang="de" href="https://openkubes.org{PAIRS[route]}">\n'
                "</head>"
            ), 1)
        path.write_text(html, encoding="utf-8")

    # Pages serves static files. Keep the published German address as a
    # compatibility redirect outside the two search indexes and sitemaps.
    legacy = SITE / OLD_DE_ARTICLE.strip("/") / "index.html"
    legacy.parent.mkdir(parents=True, exist_ok=True)
    legacy.write_text(
        '<!doctype html><html lang="de"><head><meta charset="utf-8">'
        '<meta name="viewport" content="width=device-width, initial-scale=1">'
        '<meta name="robots" content="noindex">'
        f'<link rel="canonical" href="https://openkubes.org{DE_ARTICLE}">'
        f'<meta http-equiv="refresh" content="0; url={DE_ARTICLE}">'
        '<title>Autonomie wird nicht versprochen, sondern verdient.</title></head>'
        f'<body><p>Der Artikel ist umgezogen. <a href="{DE_ARTICLE}">Zum Artikel</a>.</p></body></html>\n',
        encoding="utf-8",
    )
    (SITE / "robots.txt").write_text(
        "User-agent: *\nAllow: /\nSitemap: https://openkubes.org/sitemap.xml\n"
        "Sitemap: https://openkubes.org/de/sitemap.xml\n", encoding="utf-8",
    )


if __name__ == "__main__":
    {"stage": stage, "finish": finish}[sys.argv[1]]()

"""Add locale metadata to legacy HTML and publish localized standalone pages."""

from html import escape, unescape
from html.parser import HTMLParser
import gzip
import json
import re

import yaml
from shutil import copy2
from xml.etree import ElementTree as ET

from jinja2 import Environment, FileSystemLoader, select_autoescape

from i18n_preview import (
    DE_ARTICLE, DE_SOURCE, LOCALE_CSS, OLD_DE_ARTICLE, ORIGIN, ROOT, SITE,
    localize_links, route_path, routes, switcher,
)
from i18n_sources import RAW_PAGES
from localize_homepage import german_homepage

SITEMAP_NS = "http://www.sitemaps.org/schemas/sitemap/0.9"
GRAPH = re.compile(r"^const data\s*=\s*(.+?);\s*^", re.M | re.S)
HOMEPAGE_LANGUAGE_REDIRECT = """<script>
if (location.pathname === "/" && /^de(?:-|$)/i.test(navigator.language)
    && new URLSearchParams(location.search).get("lang") !== "en") {
  location.replace("/de/" + location.search + location.hash);
}
</script>
"""


class PageText(HTMLParser):
    def __init__(self, value):
        super().__init__()
        self.in_title = False
        self.skip = 0
        self.title = ""
        self.body = []
        self.feed(value)

    def handle_starttag(self, tag, attrs):
        if tag in {"script", "style", "nav", "svg", "code", "pre"}:
            self.skip += 1
        if tag == "title":
            self.in_title = True

    def handle_endtag(self, tag):
        if tag in {"script", "style", "nav", "svg", "code", "pre"}:
            self.skip -= 1
        if tag == "title":
            self.in_title = False

    def handle_data(self, data):
        if self.in_title:
            self.title += data
        elif not self.skip and data.strip():
            self.body.append(data.strip())

    def text(self, limit):
        return " ".join(self.body)[:limit].rsplit(" ", 1)[0]


def extend_search(path, additions):
    payload = json.loads(path.read_text(encoding="utf-8"))
    payload["docs"] = [doc for doc in payload["docs"] if doc["location"].partition("#")[0] not in additions]
    for location, file in sorted(additions.items()):
        parsed = PageText(file.read_text(encoding="utf-8"))
        payload["docs"].append({"location": location, "title": parsed.title, "text": parsed.text(5000)})
    path.write_text(json.dumps(payload, ensure_ascii=False), encoding="utf-8")


def alternate_head(en, de):
    return (
        f'<link rel="alternate" hreflang="en" href="{ORIGIN}{en}">\n'
        f'<link rel="alternate" hreflang="de" href="{ORIGIN}{de}">\n'
    )


def canonical(route):
    return f'<link rel="canonical" href="{ORIGIN}{route}">\n'


def redirect(source, target, link):
    path = route_path(source)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(
        '<!doctype html><html lang="de"><head><meta charset="utf-8">'
        '<meta name="viewport" content="width=device-width, initial-scale=1">'
        '<meta name="robots" content="noindex">'
        f'{canonical(target)}<meta http-equiv="refresh" content="0; url={target}">'
        f'<title>{escape(link)}</title></head><body><p><a href="{target}">{escape(link)}</a>.</p></body></html>\n',
        encoding="utf-8",
    )


def enhance(html, path, lang, fragment, wordmark, en=None, de=None):
    control = fragment.render(language_switcher=switcher(path, lang))
    marker = '<div class="ok-global-nav__socials">'
    if marker in html:
        socials_end = html.index("</div>", html.index(marker) + len(marker))
        html = html[:socials_end] + control + html[socials_end:]
    elif '<nav class="ok-global-nav"' not in html:
        homepage = "/" if lang == "en" else "/de/"
        menu = ('<nav class="ok-global-nav" aria-label="OpenKubes">'
                '<div class="ok-global-nav__inner">'
                f'<a class="ok-global-nav__brand" href="{homepage}" aria-label="OpenKubes">{wordmark}</a>'
                f'{control}</div></nav>')
        html = re.sub(r"<body(?:\s[^>]*)?>", lambda match: match[0] + menu, html, count=1)
    head = f'<link rel="stylesheet" href="/{LOCALE_CSS}">\n'
    if "/assets/openkubes-navigation.css" not in html:
        head += '<link rel="stylesheet" href="/assets/openkubes-navigation.css">\n'
    if "/assets/openkubes-branding.css" not in html:
        head += '<link rel="stylesheet" href="/assets/openkubes-branding.css">\n'
    if "/assets/openkubes-branding.js" not in html:
        head += '<script src="/assets/openkubes-branding.js" defer></script>\n'
    if en and de:
        if 'name="description"' not in html:
            excerpt = PageText(html)
            head += f'<meta name="description" content="{escape(excerpt.text(159), quote=True)}">\n'
        if 'rel="canonical"' not in html:
            head += canonical(path)
        head += alternate_head(en, de)
    return html.replace("</head>", head + "</head>", 1)


def update_sitemap(path, additional):
    ET.register_namespace("", SITEMAP_NS)
    tree = ET.parse(path)
    root = tree.getroot()
    seen = {node.text for node in root.findall(f".//{{{SITEMAP_NS}}}loc")}
    for route in sorted(additional):
        if ORIGIN + route not in seen:
            url = ET.SubElement(root, f"{{{SITEMAP_NS}}}url")
            ET.SubElement(url, f"{{{SITEMAP_NS}}}loc").text = ORIGIN + route
    tree.write(path, encoding="utf-8", xml_declaration=True)
    path.with_suffix(".xml.gz").write_bytes(gzip.compress(path.read_bytes(), mtime=0))


def publish_raw(relative, en_path):
    if relative in {"knowledge-graph-template.html", "knowledge-graph/viewer.html"}:
        # Keep the viewer implementation and its graph data in the shared
        # English template. Localize presentation strings before injecting data.
        html = (ROOT / "docs/knowledge-graph-template.html").read_text(encoding="utf-8")
        labels = yaml.safe_load((DE_SOURCE / "knowledge-graph/ui.de.yml").read_text(encoding="utf-8"))
        pattern = re.compile("|".join(re.escape(key) for key in sorted(labels, key=len, reverse=True)))
        html = pattern.sub(lambda match: labels[match[0]], html.replace('lang="en"', 'lang="de"', 1))
        html = html.replace("Entwicklungsverlauf</h3>", "Entwicklungsverlauf (nur lokal)</h3>")
        html = html.replace("Datierte Commits der aktuellen Ansicht (die letzten 20).",
                            "Diese öffentliche Ansicht blendet die Commit-Historie bis zur Veröffentlichungsprüfung aus.")
    else:
        html = (DE_SOURCE / relative).read_text(encoding="utf-8")
    if html.count("/*__GRAPH_DATA__*/") == 1:
        source = en_path
        if relative == "knowledge-graph-template.html":
            source = SITE / "knowledge-graph/viewer.html"
        payload = GRAPH.search(source.read_text(encoding="utf-8"))
        if not payload:
            raise ValueError(f"Unexpected graph payload for {relative}")
        html = html.replace("/*__GRAPH_DATA__*/", payload[1])
    html = html.replace('src="vendor/d3.v7.min.js"', 'src="/vendor/d3.v7.min.js"')
    html = html.replace('src="https://cdnjs.cloudflare.com/ajax/libs/d3/7.9.0/d3.min.js"',
                        'src="/vendor/d3.v7.min.js"')
    return localize_links(html)


def main():
    data = routes()
    pairs = data["pairs"]
    env = Environment(loader=FileSystemLoader(ROOT / "website/overrides"),
                      autoescape=select_autoescape(("html",)))
    fragment = env.get_template("partials/openkubes-language-switcher.html")
    wordmark = (ROOT / "website/overrides/partials/openkubes-wordmark.html").read_text(encoding="utf-8")
    standalone = {"/" + name for name in RAW_PAGES}

    for en, de in pairs.items():
        en_path = route_path(en)
        if en == "/" or en in standalone or en.endswith(".html") and en != "/404.html":
            html = en_path.read_text(encoding="utf-8")
            en_html = enhance(html, en, "en", fragment, wordmark, en, de)
            if en == "/":
                route_path(de).write_text(
                    enhance(german_homepage(html), de, "de", fragment, wordmark, en, de), encoding="utf-8",
                )
                en_html = en_html.replace(
                    "</title>", "</title>\n" + HOMEPAGE_LANGUAGE_REDIRECT, 1,
                )
            en_path.write_text(en_html, encoding="utf-8")
        if en in standalone:
            relative = en.lstrip("/")
            de_path = route_path(de)
            de_path.parent.mkdir(parents=True, exist_ok=True)
            html = publish_raw(relative, en_path)
            de_path.write_text(enhance(html, de, "de", fragment, wordmark, en, de), encoding="utf-8")

    graph_vendor = SITE / "de/knowledge-graph/vendor"
    graph_vendor.mkdir(parents=True, exist_ok=True)
    for name in ("d3.v7.min.js", "D3-LICENSE.txt"):
        copy2(ROOT / "docs/vendor" / name, graph_vendor / name)

    for en, de in data["aliases"].items():
        en_path = route_path(en)
        if en_path.is_file():
            html = en_path.read_text(encoding="utf-8")
            en_path.write_text(enhance(html, en, "en", fragment, wordmark), encoding="utf-8")
        redirect("/de" + en, de, "Zum Artikel")
    redirect("/de/docs/", "/de/architecture/", "Zur Architekturdokumentation")
    if data["article"]:
        redirect(OLD_DE_ARTICLE, DE_ARTICLE, "Zum Artikel")

    historical = {en for en, de in pairs.items() if de.startswith("/de/archive/")}
    update_sitemap(SITE / "sitemap.xml", historical | standalone)
    update_sitemap(SITE / "de/sitemap.xml", {pairs[en] for en in standalone})
    extend_search(SITE / "search/search_index.json", {
        en.lstrip("/"): route_path(en) for en in historical | standalone
    })
    extend_search(SITE / "de/search/search_index.json", {
        pairs[en].removeprefix("/de/"): route_path(pairs[en]) for en in standalone | {"/"}
    })
    (SITE / "robots.txt").write_text(
        "User-agent: *\nAllow: /\nSitemap: https://openkubes.org/sitemap.xml\n"
        "Sitemap: https://openkubes.org/de/sitemap.xml\n", encoding="utf-8",
    )


if __name__ == "__main__":
    main()

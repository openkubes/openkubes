"""Verify the WP01 static output, including route parity with the regular build."""

import argparse
from html.parser import HTMLParser
import json
from pathlib import Path
import sys
from urllib.parse import unquote, urljoin, urlsplit
from xml.etree import ElementTree

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from i18n_preview import DE_ARTICLE, EN_ARTICLE, OLD_DE_ARTICLE, PAIRS, ROOT, SITE

ORIGIN = "https://openkubes.org"


def route_file(site, route):
    path = site / unquote(route).lstrip("/")
    return path / "index.html" if path.is_dir() else path


class Page(HTMLParser):
    def __init__(self, path):
        super().__init__()
        self.tags = []
        self.feed(path.read_text(encoding="utf-8"))

    def handle_starttag(self, tag, attrs):
        self.tags.append((tag, dict(attrs)))

    def find(self, tag, **attrs):
        return [item for name, item in self.tags
                if name == tag and all(item.get(k) == v for k, v in attrs.items())]


def sitemap(path):
    return {entry.text for entry in ElementTree.parse(path).findall(".//{*}loc")}


def check_baseline(site, baseline):
    files = [path.relative_to(baseline) for path in baseline.rglob("*") if path.is_file()]
    # Hosting control files belong to the separate Pages build.
    missing = {path for path in files if path.name != "CNAME" and not (site / path).is_file()}
    assert not missing, sorted(missing)
    before = sitemap(baseline / "sitemap.xml") - {ORIGIN + OLD_DE_ARTICLE}
    assert sitemap(site / "sitemap.xml") == before
    html_count = sum(path.suffix == ".html" for path in files)
    print(f"Preserved all {html_count} baseline HTML files and {len(before)} English sitemap URLs")


def check_local_links(site, route, html):
    for tag, attrs in html.tags:
        key = "href" if tag in {"a", "link"} else "src"
        if key not in attrs:
            continue
        target = urlsplit(urljoin(ORIGIN + route, attrs[key]))
        if target.netloc != "openkubes.org" or target.scheme != "https":
            continue
        path = route_file(site, target.path)
        assert path.is_file(), (route, attrs[key])
        if target.fragment and target.path == route:
            assert any(item.get("id") == unquote(target.fragment) for _, item in html.tags), (route, target.fragment)


def check(site, baseline):
    check_baseline(site, baseline)

    de_routes = set(PAIRS.values())
    de_html = {path.relative_to(site).as_posix() for path in (site / "de").rglob("*.html")}
    assert de_html == {f"{route.strip('/')}/index.html" for route in de_routes} | {"de/404.html"}
    assert sitemap(site / "de/sitemap.xml") == {ORIGIN + route for route in de_routes}
    assert ORIGIN + OLD_DE_ARTICLE not in sitemap(site / "sitemap.xml")

    for en, de in PAIRS.items():
        for lang, route in (("en", en), ("de", de)):
            html = Page(route_file(site, route))
            assert html.find("html", lang=lang), route
            assert [tag["href"] for tag in html.find("link", rel="canonical")] == [ORIGIN + route], route
            alternates = html.find("link", rel="alternate")
            assert len(alternates) == 2, route
            assert {tag["hreflang"]: tag["href"] for tag in alternates} == {
                "en": ORIGIN + en, "de": ORIGIN + de
            }, route
            assert html.find("meta", name="description")[0]["content"], route
            assert html.find("a", rel="alternate", href=de if lang == "en" else en), route
            if lang == "de":
                check_local_links(site, route, html)

    old_de = Page(route_file(site, OLD_DE_ARTICLE))
    assert old_de.find("link", rel="canonical", href=ORIGIN + DE_ARTICLE)
    assert old_de.find("meta", **{"http-equiv": "refresh", "content": f"0; url={DE_ARTICLE}"})
    diagram = Path("blog/kubernautic-autonomy-model-de.svg")
    assert (site / "de" / diagram).read_bytes() == (ROOT / "website/pages" / diagram).read_bytes()

    for lang, subdir in (("en", ""), ("de", "de")):
        index = json.loads((site / subdir / "search/search_index.json").read_text(encoding="utf-8"))
        assert index["config"]["lang"] == [lang]
        locations = {entry["location"].partition("#")[0] for entry in index["docs"]}
        if lang == "de":
            assert {urljoin("/de/", location) for location in locations} == de_routes
        else:
            assert "knowledge-graph/" in locations and "docs/byoh/advanced-guide/" in locations
            assert "architecture/capi/blueprint/" in locations
            assert all(not location.startswith("de/") for location in locations)
            assert EN_ARTICLE.lstrip("/") in locations
            assert OLD_DE_ARTICLE.lstrip("/") not in locations
        print(f"{lang.upper()} search index: {len(locations)} page locations")
    print("Four German routes, reciprocal metadata, local links and approved illustration PASS")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline", type=Path)
    parser.add_argument("--site", type=Path, default=SITE)
    args = parser.parse_args()
    check(args.site, args.baseline)

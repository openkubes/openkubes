"""Verify language coverage, metadata, assets and English route parity."""

import argparse
from functools import lru_cache
from html.parser import HTMLParser
import json
from pathlib import Path
import sys
from urllib.parse import unquote, urljoin, urlsplit
from xml.etree import ElementTree

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from i18n_preview import DE_ARTICLE, EN_ARTICLE, OLD_DE_ARTICLE, ORIGIN, ROOT, SITE, routes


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


@lru_cache(maxsize=None)
def identifiers(path):
    return {value for _, attrs in Page(path).tags for value in (attrs.get("id"), attrs.get("name")) if value}


def check_baseline(site, baseline):
    files = [path.relative_to(baseline) for path in baseline.rglob("*") if path.is_file()]
    # Hosting control files belong to the separate Pages build.
    omitted = {Path("CNAME")}
    before = sitemap(baseline / "sitemap.xml") - {ORIGIN + OLD_DE_ARTICLE}
    if not routes()["article"]:
        omitted.update(Path(route.strip("/") + "/index.html")
                       for route in (EN_ARTICLE, OLD_DE_ARTICLE))
        omitted.update(Path(f"blog/kubernautic-autonomy-model-{lang}.{extension}")
                       for lang in ("en", "de") for extension in ("png", "svg"))
        before.discard(ORIGIN + EN_ARTICLE)
    missing = {path for path in files if path not in omitted and not (site / path).is_file()}
    assert not missing, sorted(missing)
    assert before <= sitemap(site / "sitemap.xml"), before - sitemap(site / "sitemap.xml")
    html_count = sum(path.suffix == ".html" for path in files)
    print(f"Preserved all {html_count} baseline HTML files and {len(before)} English sitemap URLs")


def check_local_links(site, route, html):
    missing = set()
    for tag, attrs in html.tags:
        key = "href" if tag in {"a", "link"} else "src"
        if key not in attrs:
            continue
        target = urlsplit(urljoin(ORIGIN + route, attrs[key]))
        if target.netloc != "openkubes.org" or target.scheme != "https":
            continue
        path = route_file(site, target.path)
        if not path.is_file():
            missing.add(attrs[key])
        elif target.fragment and path.suffix == ".html":
            if unquote(target.fragment) not in identifiers(path):
                missing.add(attrs[key])
    return missing


def check_index(site, url, lang):
    index = json.loads((site / url / "search/search_index.json").read_text(encoding="utf-8"))
    assert index["config"]["lang"] == [lang]
    locations = {entry["location"].partition("#")[0] for entry in index["docs"]}
    linked = {urljoin("/" + url + "/" if url else "/", location) for location in locations}
    assert all(path.startswith("/de/") == (lang == "de") for path in linked)
    assert all(route_file(site, path).is_file() for path in linked)
    for route in ("knowledge-graph/", "docs/byoh/advanced-guide/", "architecture/capi/blueprint/"):
        assert urljoin("/de/" if lang == "de" else "/", route) in linked
    print(f"{lang.upper()} search index: {len(locations)} page locations")
    return linked


def home_layout(home):
    return [(tag, attrs.get("class")) for tag, attrs in home.tags
            if tag in {"nav", "header", "main", "section", "footer", "video"}]


def check(site, baseline):
    if baseline:
        check_baseline(site, baseline)
    data = routes()
    pairs = data["pairs"]
    content = {en: de for en, de in pairs.items() if en not in {"/404.html", "/docs/"}}
    assert sitemap(site / "sitemap.xml") == {ORIGIN + route for route in content}
    assert sitemap(site / "de/sitemap.xml") == {ORIGIN + route for route in content.values()}
    emitted = {"/" + name.relative_to(site).as_posix().removesuffix("index.html")
               for name in (site / "de").rglob("*.html")}
    expected = set(pairs.values()) | {"/de" + alias for alias in data["aliases"]}
    assert emitted == expected, (sorted(emitted - expected), sorted(expected - emitted))
    link_errors = {}
    for en, de in content.items():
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
            assert len(html.find("details", **{"class": "ok-language-switcher"})) == 1, route
            assert html.find("span", lang=lang, **{"aria-current": "true"}), route
            target, other = (de, "de") if lang == "en" else (en, "en")
            switch_target = "/?lang=en" if target == "/" else target
            assert html.find("a", rel="alternate", href=switch_target, hreflang=other), route
            if lang == "de":
                missing = check_local_links(site, route, html)
                if missing:
                    link_errors[route] = sorted(missing)
    assert not link_errors, json.dumps(link_errors, ensure_ascii=False, indent=2)

    homes = [Page(route_file(site, path)) for path in ("/", "/de/")]
    assert home_layout(homes[0]) == home_layout(homes[1])
    assert homes[1].find("meta", property="og:locale", content="de_DE")
    assert homes[1].find("meta", property="og:url", content=ORIGIN + "/de/")
    assert homes[1].find("video", poster="/media/openkubes-hero-light-poster.webp")
    poster = "/assets/images/console/openkubes-console-v1.2.5.png"
    for home, route in zip(homes, ("/console/", "/de/console/")):
        still = home.find("img", src=poster)
        assert len(still) == 1 and still[0]["alt"]
        assert home.find("a", href=route + "#installer-option"), route
        product = Page(route_file(site, route))
        assert sum(attrs.get("id") == "installer-option" for _, attrs in product.tags) == 1
        videos = product.find("video", poster=poster, preload="none")
        assert len(videos) == 1 and "controls" in videos[0] and "autoplay" not in videos[0]
        assert product.find("source", src="/assets/videos/openkubes-console-v1.2.5.mp4", type="video/mp4")
        assert product.find("a", href="https://trainer.openkubes.org/")

    en_index = check_index(site, "", "en")
    de_index = check_index(site, "de", "de")
    assert en_index == set(content), (en_index - set(content), set(content) - en_index)
    assert de_index == set(content.values()), (
        de_index - set(content.values()), set(content.values()) - de_index
    )
    assert OLD_DE_ARTICLE not in en_index
    if data["article"]:
        old_de = Page(route_file(site, OLD_DE_ARTICLE))
        assert old_de.find("link", rel="canonical", href=ORIGIN + DE_ARTICLE)
        assert old_de.find("meta", **{"http-equiv": "refresh", "content": f"0; url={DE_ARTICLE}"})
        diagram = Path("blog/kubernautic-autonomy-model-de.svg")
        assert (site / "de" / diagram).read_bytes() == (ROOT / "website/pages" / diagram).read_bytes()
        assert EN_ARTICLE in en_index and DE_ARTICLE in de_index
    else:
        for route in (EN_ARTICLE, DE_ARTICLE, OLD_DE_ARTICLE):
            assert not route_file(site, route).exists(), route
    print(f"{len(content)} paired content routes, reciprocal metadata, local links and approved illustration PASS")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline", nargs="?", type=Path)
    parser.add_argument("--site", type=Path, default=SITE)
    args = parser.parse_args()
    check(args.site, args.baseline)

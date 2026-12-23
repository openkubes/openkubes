"""Supply contextual locale information to the shared MkDocs theme."""

from functools import lru_cache
from html import escape, unescape
import json
from pathlib import Path
import re
from urllib.parse import urljoin, urlsplit, urlunsplit

import yaml

ROOT = Path(__file__).resolve().parents[2]
SITE = ROOT / ".mkdocs-site"
DE_SOURCE = ROOT / "website/pages/de"
RUNTIME = ROOT / ".mkdocs-staging-de/.locale-routes.json"
LOCALE_CSS = "assets/openkubes-language-switcher.css"
ORIGIN = "https://openkubes.org"
EN_ARTICLE = "/blog/autonomy-is-earned-not-promised/"
OLD_DE_ARTICLE = "/blog/autonomie-wird-nicht-versprochen-sondern-verdient/"
DE_ARTICLE = "/de" + OLD_DE_ARTICLE
HEADINGS = re.compile(r'<h([1-6])\b[^>]*?\bid="([^"]+)"[^>]*>')
LOCAL_URL = re.compile(r'(<(?:a|img|object|iframe|source)\b[^<>]*?\b(?:href|src|data)=)(["\'])([^"\']+)\2')
EN_DESCRIPTIONS = {
    "/features/": "Explore OpenKubes capabilities, Kubernetes deployment models and documented validation.",
    "/blog/": "Architecture decisions, platform engineering lessons and implementation stories from OpenKubes.",
}


@lru_cache(maxsize=1)
def routes():
    return json.loads(RUNTIME.read_text(encoding="utf-8"))


def route_path(route):
    return SITE / (route.lstrip("/") + ("index.html" if route.endswith("/") else ""))


def translation_peer(path, lang):
    data = routes()
    if lang == "de":
        return next((en for en, de in data["pairs"].items() if de == path), None)
    return data["pairs"].get(path) or data["aliases"].get(path)


def switcher(path, lang):
    peer = translation_peer(path, lang)
    if lang == "de":
        target = peer or "/"
        label = "English" if peer else "English · Home"
    else:
        target = peer or "/de/"
        label = "Deutsch" if peer else "Deutsch · Startseite"
    return {"lang": lang, "target": target, "label": label, "paired": bool(peer)}


def localized_nav(entries, labels):
    translated = []
    for entry in entries:
        if isinstance(entry, dict):
            for name, location in entry.items():
                target = localized_nav(location, labels) if isinstance(location, list) else localized_nav([location], labels)[0]
                translated.append({labels[name]: target})
        else:
            if entry == EN_ARTICLE.lstrip("/").rstrip("/") + ".md":
                entry = DE_ARTICLE.removeprefix("/de/").rstrip("/") + ".md"
            translated.append(entry)
    return translated


def on_config(config):
    if config.theme.get("language", "en") == "de":
        config.markdown_extensions.append("attr_list")
        for key in ("extra_css", "extra_javascript"):
            config[key] = [f"/{asset}" for asset in config[key]]
        labels = yaml.safe_load((ROOT / "website/i18n/nav.de.yml").read_text(encoding="utf-8"))
        config.nav = localized_nav(config.nav, labels) + [{"Archiv": "archive/index.md"}]
    else:
        config.nav.append({"Archive": "archive/index.md"})
    config.extra_css.append(f"/{LOCALE_CSS}")


def german_destination(target):
    url = urlsplit(unescape(target))
    if url.netloc not in {"", "openkubes.org"} or not url.path.startswith("/"):
        return target
    data = routes()
    path = data["pairs"].get(url.path) or data["aliases"].get(url.path)
    if not path and url.path == OLD_DE_ARTICLE and data["article"]:
        path = DE_ARTICLE
    if not path and url.path.endswith(".svg") and (DE_SOURCE / url.path.lstrip("/")).exists():
        path = "/de" + url.path
    return escape(urlunsplit(("", "", path, url.query, url.fragment)), quote=True) if path else target


def localize_links(html):
    return LOCAL_URL.sub(lambda match: f"{match[1]}{match[2]}{german_destination(match[3])}{match[2]}", html)


def attach_original_anchors(html, en_path):
    if not en_path or not route_path(en_path).is_file():
        return html
    source = route_path(en_path).read_text(encoding="utf-8")
    en_headings = HEADINGS.findall(source)
    de_headings = HEADINGS.findall(html)
    if [rank for rank, _ in en_headings] != [rank for rank, _ in de_headings]:
        return html
    german_ids = {identifier for _, identifier in de_headings}
    aliases = iter(identifier for _, identifier in en_headings)

    def anchor(match):
        previous = next(aliases)
        if previous in german_ids:
            return match[0]
        return f'<span id="{escape(previous, quote=True)}" class="ok-translation-anchor"></span>{match[0]}'

    return HEADINGS.sub(anchor, html)


def on_page_content(html, *, page, config, files):
    if config.theme.get("language", "en") == "de":
        en_path = translation_peer("/de/" + page.url, "de")
        return localize_links(attach_original_anchors(html, en_path))
    return html


def description(page):
    for match in re.finditer(r"<p(?:\s[^>]*)?>(.*?)</p>", page.content, flags=re.S):
        stripped = unescape(re.sub("<[^>]+>", "", match[1]))
        text = " ".join(stripped.split())
        if len(text) > 60:
            return text if len(text) < 160 else text[:157].rsplit(" ", 1)[0] + "…"
    return f"{page.title} – OpenKubes"


def on_page_context(context, *, page, config, nav):
    lang = config.theme.get("language", "en")
    path = ("/de/" if lang == "de" else "/") + page.url
    selection = switcher(path, lang)
    context["language_switcher"] = selection
    context["site_locale"] = lang
    context["site_root"] = urljoin(config.site_url, "/")
    if selection["paired"]:
        other = "en" if lang == "de" else "de"
        context["language_alternates"] = {lang: page.canonical_url, other: ORIGIN + selection["target"]}
    page.meta.setdefault("description", EN_DESCRIPTIONS.get(path) or description(page))


def on_template_context(context, *, template_name, config):
    if template_name == "404.html":
        lang = config.theme.get("language", "en")
        context["site_locale"] = lang
        context["language_switcher"] = switcher(None, lang)

"""Use the published English homepage's markup and assets for German."""

from html import escape
from html.parser import HTMLParser
import json
from urllib.parse import urljoin

import yaml

from i18n_preview import DE_SOURCE, ORIGIN, localize_links
from i18n_sources import HOME_TRANSLATION

SOCIAL_COPY = {"og:title", "og:description", "og:image:alt", "twitter:title", "twitter:description"}


class Homepage(HTMLParser):
    def __init__(self, copy, shared):
        super().__init__()
        self.copy = copy
        self.shared = set(shared)
        self.parts = []
        self.raw = False
        self.structured_data = False

    def translate(self, value):
        if value in self.copy:
            return self.copy[value]
        phrase = value.strip()
        if not phrase or phrase in self.shared:
            return value
        if phrase not in self.copy:
            raise ValueError(f"Missing German homepage translation for {phrase!r}")
        return value.replace(phrase, self.copy[phrase], 1)

    def handle_decl(self, decl):
        self.parts.append(f"<!{decl}>")

    def handle_comment(self, data):
        self.parts.append(f"<!--{data}-->")

    def handle_starttag(self, tag, attrs):
        self.raw = tag in {"script", "style"}
        attributes = dict(attrs)
        self.structured_data = tag == "script" and attributes.get("type") == "application/ld+json"
        for key in attributes.keys() & {"alt", "title", "aria-label"}:
            attributes[key] = self.translate(attributes[key])
        for key in attributes.keys() & {"src", "poster"}:
            attributes[key] = urljoin("/", attributes[key])
        if tag == "html":
            attributes["lang"] = "de"
        if tag == "link" and attributes.get("rel") == "canonical":
            attributes["href"] = ORIGIN + "/de/"
        if tag == "meta":
            field = attributes.get("property") or attributes.get("name")
            if field == "og:locale":
                attributes["content"] = "de_DE"
            elif field == "og:url":
                attributes["content"] = ORIGIN + "/de/"
            elif field == "description" or field in SOCIAL_COPY:
                attributes["content"] = self.translate(attributes["content"])

        original = self.get_starttag_text()
        if attributes == dict(attrs):
            self.parts.append(original)
            return
        suffix = "/>" if original.endswith("/>") else ">"
        values = "".join(
            f' {key}="{escape(value, quote=True)}"' if value is not None else f" {key}"
            for key, value in attributes.items()
        )
        self.parts.append(f"<{tag}{values}{suffix}")

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)

    def handle_endtag(self, tag):
        self.raw = False
        self.structured_data = False
        self.parts.append(f"</{tag}>")

    def handle_data(self, data):
        if self.structured_data:
            schema = json.loads(data)
            schema.update(url=ORIGIN + "/de/", inLanguage="de",
                          description=self.translate(schema["description"]))
            self.parts.append("\n" + json.dumps(schema, ensure_ascii=False) + "\n")
        else:
            self.parts.append(data if self.raw else escape(self.translate(data), quote=False))


def german_homepage(html):
    phrases = yaml.safe_load((DE_SOURCE / HOME_TRANSLATION).read_text(encoding="utf-8"))
    page = Homepage(phrases["copy"], phrases["shared"])
    page.feed(html)
    page.close()
    return localize_links("".join(page.parts))

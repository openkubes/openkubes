"""Exercise the shared homepage, language switcher, diagrams and search in Chromium."""

import argparse
from functools import partial
from http.server import ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

from capture_founder_article import PreviewHandler
from check_i18n_preview import DE_ARTICLE, EN_ARTICLE, OLD_DE_ARTICLE, routes

PAIRS = {path: routes()["pairs"][path] for path in ("/", "/features/", "/blog/", EN_ARTICLE)}

WIDTHS = (("desktop", (1440, 1000)), ("mobile", (390, 844)))
VIEWS = ("home", "features", "blog", "autonomy")


def check_layout(page):
    assert page.evaluate("""() => {
        const nav = document.querySelector('.ok-global-nav');
        const viewport = document.documentElement.clientWidth;
        const bounds = nav.getBoundingClientRect();
        const inner = nav.querySelector('.ok-global-nav__inner').getBoundingClientRect();
        const control = nav.querySelector('.ok-language-switcher');
        const switcher = control.getBoundingClientRect();
        const bluesky = nav.querySelector('.ok-global-nav__bluesky');
        if (bluesky && (bluesky.nextElementSibling !== control
            || bluesky.getBoundingClientRect().right > switcher.left)) return false;
        return document.documentElement.scrollWidth <= viewport + 1
            && bounds.left >= 0 && bounds.right <= viewport + 1
            && switcher.left >= 0 && switcher.right <= viewport + 1
            && Math.abs(inner.right - switcher.right) <= 1;
    }"""), f"Header alignment at {page.viewport_size['width']}px on {page.url}"


def check_language_dropdown(page, output, device, lang):
    switcher = page.locator(".ok-language-switcher")
    trigger = switcher.locator("summary")
    options = switcher.locator(".ok-language-switcher__options")
    expect(trigger).to_have_text(lang.upper())
    expect(options).to_be_hidden()
    if device == "mobile":
        trigger.tap()
    else:
        trigger.focus()
        trigger.press("Space")
    expect(options).to_be_visible()
    expect(options.locator('[aria-current="true"]')).to_have_text(
        "Deutsch ✓" if lang == "de" else "English ✓"
    )
    expect(options.get_by_role("link", name="English" if lang == "de" else "Deutsch")).to_be_visible()
    assert options.evaluate("""menu => {
        const panel = menu.getBoundingClientRect();
        const trigger = menu.parentElement.querySelector('summary').getBoundingClientRect();
        return panel.left >= 0 && panel.right <= document.documentElement.clientWidth
            && panel.top >= trigger.bottom && Math.abs(panel.right - trigger.right) <= 1;
    }""")
    page.screenshot(path=output / f"language-dropdown-{lang}-{device}.png")
    if device == "desktop":
        page.keyboard.press("Tab")
        expect(options.get_by_role("link")).to_be_focused()
        page.keyboard.press("Escape")
        expect(options).to_be_hidden()
        expect(trigger).to_be_focused()
        trigger.press("Enter")
        expect(options).to_be_visible()
    page.locator(".meta-hero__framework").click()
    expect(options).to_be_hidden()


def check_search(page, base, lang, route, mobile):
    assert page.goto(base + ("/blog/" if lang == "en" else "/de/blog/")).ok
    search = page.locator("input.md-search__input")
    if mobile:
        page.locator("header label.md-header__button[for=__search]").click()
    search.click()
    ready = "Type to start searching" if lang == "en" else "Suchbegriff eingeben"
    expect(page.locator(".md-search-result__meta")).to_have_text(ready)
    query = "Autonomy Is Earned" if lang == "en" else "Autonomie wird nicht versprochen"
    search.press_sequentially(query, delay=20)
    slug = route.rstrip("/").rsplit("/", 1)[-1]
    result = page.locator(f'.md-search-result__link[href$="{slug}/"]')
    expect(result).to_be_visible()
    links = page.locator(".md-search-result__link").evaluate_all(
        "links => links.map(link => new URL(link.href).pathname)"
    )
    assert all(path.startswith("/de/") == (lang == "de") for path in links), links
    result.click()
    expect(page).to_have_url(base + route)


def check_homepage_language(browser, base):
    suffix = "?ref=language-check#home"
    for locale, destination, lang in (
        ("de-DE", "/de/", "de"),
        ("de-CH", "/de/", "de"),
        ("en-US", "/", "en"),
        ("fr-FR", "/", "en"),
    ):
        page = browser.new_page(locale=locale)
        page.set_default_timeout(8_000)
        page.goto(base + "/" + suffix, wait_until="commit")
        expect(page).to_have_url(base + destination + suffix)
        expect(page.locator("html")).to_have_attribute("lang", lang)
        for route, expected_lang in (("/de/", "de"), (EN_ARTICLE, "en"), (DE_ARTICLE, "de")):
            page.goto(base + route)
            expect(page).to_have_url(base + route)
            expect(page.locator("html")).to_have_attribute("lang", expected_lang)
        page.close()

    page = browser.new_page(locale="de-DE")
    page.goto(base + "/de/")
    page.locator(".ok-language-switcher summary").click()
    page.locator('.ok-language-switcher a[lang="en"]').click()
    expect(page).to_have_url(base + "/?lang=en")
    expect(page.locator("html")).to_have_attribute("lang", "en")
    page.locator(".ok-language-switcher summary").click()
    page.locator('.ok-language-switcher a[lang="de"]').click()
    expect(page).to_have_url(base + "/de/")
    expect(page.locator("html")).to_have_attribute("lang", "de")
    page.close()

    page = browser.new_page(locale="de-DE", java_script_enabled=False)
    page.goto(base + "/")
    expect(page).to_have_url(base + "/")
    expect(page.locator("html")).to_have_attribute("lang", "en")
    page.locator(".ok-language-switcher summary").click()
    page.locator('.ok-language-switcher a[lang="de"]').click()
    expect(page).to_have_url(base + "/de/")
    page.close()
    print("Homepage language redirect, explicit English selection, direct article routes and fallback PASS")


def check_german_typewriter_line(page):
    line = page.locator(".ok-philosophy__line")
    cursor = line.locator("[data-ok-cursor]")
    expect(cursor).to_be_visible()
    assert line.evaluate("""line => {
        const message = line.querySelector('[data-ok-typed]');
        const cursor = line.querySelector('[data-ok-cursor]');
        const original = message.textContent;
        try {
            message.textContent = 'Unter menschlicher Kontrolle.';
            const range = document.createRange();
            range.selectNodeContents(message);
            const rects = range.getClientRects();
            const caret = cursor.getBoundingClientRect();
            return rects.length === 1
                && Math.abs(rects[0].right - caret.left) <= 1
                && caret.right <= line.getBoundingClientRect().right + 1;
        } finally {
            message.textContent = original;
        }
    }"""), f"German typewriter layout at {page.viewport_size['width']}px"


def capture(browser, base, output):
    check_homepage_language(browser, base)
    for device, (width, height) in WIDTHS:
        mobile = device == "mobile"
        page = browser.new_page(locale="en-US", viewport={"width": width, "height": height},
                                reduced_motion="reduce", is_mobile=mobile, has_touch=mobile)
        page.set_default_timeout(8_000)
        failed = []
        page.on("response", lambda response: failed.append(response.url)
                if response.url.startswith(base) and response.status >= 400 else None)
        for label, (en, de) in zip(VIEWS, PAIRS.items(), strict=True):
            for lang, route, target in (("en", en, de), ("de", de, en)):
                assert page.goto(base + route).ok
                check_layout(page)
                expect(page.locator("html")).to_have_attribute("lang", lang)
                switcher = page.locator(".ok-language-switcher")
                expect(switcher.locator(f'[lang="{lang}"]')).to_have_attribute("aria-current", "true")
                if label == "home":
                    expect(page.locator(".meta-hero__framework")).to_have_text(
                        "Your Kubernetes Meta-Framework." if lang == "en" else "Ihr Kubernetes-Meta-Framework."
                    )
                    expect(page.locator(".home-v2 > section")).to_have_count(6)
                    video = page.locator(".platform-hero video")
                    expect(video).to_be_visible()
                    page.wait_for_function("""() => {
                        const video = document.querySelector('.platform-hero video');
                        return video.readyState >= 2 && !video.paused;
                    }""")
                    expect(page.locator("[data-ok-typed]")).to_contain_text(
                        "Contracts First." if lang == "en" else "Verträge zuerst."
                    )
                if label == "autonomy":
                    diagram = page.locator(".md-content img").first
                    assert diagram.evaluate("async image => { await image.decode(); return image.naturalWidth > 0 }")
                    card = urlsplit(page.locator('meta[property="og:image"]').get_attribute("content")).path
                    assert page.request.get(base + card).ok
                    diagram.click()
                    dialog = page.locator("dialog.ok-research-lightbox")
                    expect(dialog).to_be_visible()
                    page.keyboard.press("Escape")
                    expect(dialog).to_be_hidden()
                    page.evaluate("window.scrollTo(0, 0)")
                if lang == "de" and label == "features":
                    assert page.locator(".md-content img").first.evaluate(
                        "async image => { await image.decode(); return image.naturalWidth > 0 }"
                    )
                    expect(page.locator(".md-content a").filter(has_text="(EN)")).to_have_count(0)
                    expect(page.locator('.md-content a[href^="/de/"][hreflang="en"]')).to_have_count(0)
                page.screenshot(path=output / f"{label}-{lang}-{device}.png")
                if label == "home":
                    check_language_dropdown(page, output, device, lang)
                switcher.locator("summary").click()
                switcher.get_by_role("link").click()
                expect(page).to_have_url(base + ("/?lang=en" if target == "/" else target))
                expect(page.locator("html")).to_have_attribute("lang", "de" if lang == "en" else "en")

        for label, destination in (("Architektur entdecken", "/de/architecture/"),
                                   ("Erste Schritte", "/de/tutorials/")):
            assert page.goto(base + "/de/features/").ok
            action = page.locator(".ok-features-actions").get_by_role("link", name=label, exact=True)
            expect(action).to_have_attribute("href", destination)
            action.click()
            expect(page).to_have_url(base + destination)
            expect(page.locator("html")).to_have_attribute("lang", "de")

        page.goto(base + "/de/")
        page.get_by_role("navigation", name="OpenKubes Hauptnavigation").get_by_role(
            "link", name="Funktionen"
        ).click()
        expect(page).to_have_url(base + "/de/features/")
        page.get_by_role("navigation", name="OpenKubes Hauptnavigation").get_by_role("link", name="Blog").click()
        page.locator(".md-content a").filter(has_text="Autonomie wird nicht versprochen").click()
        expect(page).to_have_url(base + DE_ARTICLE)

        page.get_by_role("navigation", name="OpenKubes Hauptnavigation").get_by_role("link", name="Wissen").click()
        expect(page).to_have_url(base + "/de/knowledge-graph/")
        page.goto(base + OLD_DE_ARTICLE)
        expect(page).to_have_url(base + DE_ARTICLE)

        check_search(page, base, "en", EN_ARTICLE, mobile)
        check_search(page, base, "de", DE_ARTICLE, mobile)
        assert page.goto(base + "/knowledge-graph/viewer.html").ok
        expect(page.locator("svg .node").first).to_be_attached()
        expect(page.locator("#load-error")).to_be_hidden()
        page.locator("#search").fill("ADR-Platform-000")
        expect(page.locator("#results button").first).to_be_visible()

        if not mobile:
            assert page.goto(base + "/architecture/capi/blueprint/").ok
            expect(page.locator(".md-content h1")).to_contain_text("CAPI")
            assert page.goto(base + "/docs/byoh/advanced-guide/02-architecture/").ok
            expect(page.locator(".md-content h1")).to_contain_text("Architecture")
        for path in ("/de/getting-started/", "/de/tutorials/capd-local-dev-environment/",
                     "/de/architecture/capi/blueprint/", "/de/docs/byoh/advanced-guide/02-architecture/",
                     "/de/research/", "/de/knowledge-graph/viewer.html", "/de/legal/privacy/", "/de/archive/"):
            assert page.goto(base + path).ok
            expect(page.locator("html")).to_have_attribute("lang", "de")
            check_layout(page)
            if path.endswith("viewer.html"):
                expect(page.locator("svg .node").first).to_be_attached()
            page.screenshot(path=output / f'{path.strip("/").replace("/", "-")}-{device}.png')
        assert not failed, failed
        print(f"{device}: eight views, language dropdown and contextual switching, German Features links, diagrams, search and navigation PASS")
        page.close()

    widths = (320, 390, 481, 720, 721, 768, 1024, 1079, 1080, 1245)
    for width in widths:
        page = browser.new_page(locale="en-US", viewport={"width": width, "height": 900},
                                reduced_motion="no-preference")
        for route in ("/", "/de/", "/blog/", "/de/features/", "/ok81-keycloak-deployment.html", "/vendor/README.html"):
            assert page.goto(base + route).ok
            check_layout(page)
            if route == "/de/":
                check_german_typewriter_line(page)
                if width == 768:
                    check_language_dropdown(page, output, "tablet", "de")
        page.close()
    print(f"Right-aligned language dropdown and single-line German typewriter PASS at {len(widths)} widths")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--browser-channel")
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    handler = partial(PreviewHandler, directory=args.site.resolve())
    with ThreadingHTTPServer(("127.0.0.1", 0), handler) as server:
        thread = Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            with sync_playwright() as playwright:
                browser = playwright.chromium.launch(channel=args.browser_channel)
                capture(browser, f"http://127.0.0.1:{server.server_port}", args.output)
        finally:
            server.shutdown()
            thread.join()


if __name__ == "__main__":
    main()

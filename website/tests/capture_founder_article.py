"""Check the downloadable bilingual preview and capture desktop and mobile images."""

import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright


ROUTES = {
    "en": "/blog/autonomy-is-earned-not-promised/",
    "de": "/blog/autonomie-wird-nicht-versprochen-sondern-verdient/",
}


class PreviewHandler(SimpleHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def copyfile(self, source, outputfile):
        try:
            super().copyfile(source, outputfile)
        except (BrokenPipeError, ConnectionResetError):
            # Browser navigation can cancel an in-flight media request.
            pass


def capture(browser, base_url, output):
    for device, viewport in (("desktop", (1440, 1000)), ("mobile", (390, 844))):
        page = browser.new_page(
            viewport=dict(zip(("width", "height"), viewport)), reduced_motion="reduce",
            is_mobile=device == "mobile", has_touch=device == "mobile",
        )
        page.set_default_timeout(10_000)
        for lang, route in ROUTES.items():
            other = "de" if lang == "en" else "en"
            assert page.goto(base_url + "/blog/").ok
            page.locator(f'.md-content a[href="{route.split("/")[2]}/"]').click()
            expect(page).to_have_url(base_url + route)
            expect(page.locator("html")).to_have_attribute("lang", lang)

            sidebar = page.locator(".md-sidebar--primary")
            kubeception_link = sidebar.locator('a[href$="/kubeception-v2/"]')
            blog_paths = kubeception_link.evaluate("""link =>
                Array.from(link.closest("ul").querySelectorAll(":scope > li > a"),
                           item => new URL(item.href).pathname)
            """)
            english = blog_paths.index(ROUTES["en"])
            assert blog_paths[english + 1] == "/kubeception-v2/", blog_paths
            assert ROUTES["de"] not in blog_paths, blog_paths
            if lang == "en":
                expect(sidebar.locator("a.md-nav__link--active")).to_have_js_property("href", base_url + route)
            heading = page.locator(".md-content h1")
            expect(heading).to_have_count(1)
            expect(page.locator(".ok-article-byline")).to_contain_text("Arash Kaffamanesh")
            canonical = "https://openkubes.org" + route
            expect(page.locator('link[rel="canonical"]')).to_have_attribute("href", canonical)
            for code, path in ROUTES.items():
                expect(page.locator(f'link[hreflang="{code}"][rel="alternate"]')).to_have_attribute(
                    "href", "https://openkubes.org" + path
                )
            expect(page.locator('meta[property="og:title"]')).to_have_attribute("content", heading.inner_text())
            expect(page.locator('meta[property="og:url"]')).to_have_attribute("content", canonical)
            expect(page.locator('meta[name="twitter:card"]')).to_have_attribute("content", "summary_large_image")
            card = page.locator('meta[property="og:image"]').get_attribute("content")
            expect(page.locator('meta[name="twitter:image"]')).to_have_attribute("content", card)
            assert urlsplit(card).path == f"/blog/kubernautic-autonomy-model-{lang}.png"
            assert page.evaluate("""async path => {
                const image = new Image();
                image.src = path;
                await image.decode();
                return image.naturalWidth === 1200 && image.naturalHeight === 630;
            }""", urlsplit(card).path)

            figure = page.locator('.md-content img[src$=".svg"]')
            expect(figure).to_have_count(1)
            assert figure.get_attribute("alt")
            assert figure.evaluate("""async image => {
                await image.decode();
                const box = image.getBoundingClientRect();
                const article = image.closest("article").getBoundingClientRect();
                const pageWidth = document.documentElement.clientWidth;
                return box.width > 0 && box.height > 0 && box.left >= article.left - 1
                    && box.right <= Math.min(article.right, pageWidth) + 1
                    && document.documentElement.scrollWidth <= pageWidth + 1;
            }""")
            page.screenshot(path=output / f"wp01-{lang}-{device}.png", full_page=True)
            figure.click()
            dialog = page.locator("dialog.ok-research-lightbox")
            expect(dialog).to_be_visible()
            page.keyboard.press("Escape")
            expect(dialog).to_be_hidden()

            page.locator(f'.ok-article-languages a[hreflang="{other}"]').click()
            expect(page).to_have_url(base_url + ROUTES[other])
            expect(page.locator("html")).to_have_attribute("lang", other)
            print(f"{lang}/{device}: navigation, metadata, sharing image and diagram PASS")
        page.close()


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

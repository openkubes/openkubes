"""Stage both founder article translations together from their editorial sources."""

import shutil

import yaml


ARTICLES = (
    "autonomy-is-earned-not-promised.en.md",
    "autonomie-wird-nicht-versprochen-sondern-verdient.de.md",
)


def on_files(files, *, config):
    """Omit the Blog sidebar entry when the build excludes the draft translation pair."""
    paths = {f"blog/{filename.rsplit('.', 2)[0]}.md" for filename in ARTICLES}
    if any(files.get_file_from_path(path) is not None for path in paths):
        return

    blog = next(section["Blog"] for section in config.nav if isinstance(section, dict) and "Blog" in section)
    blog[:] = [entry for entry in blog if not isinstance(entry, str) or entry not in paths]


def stage_founder_article(source, target, *, preview):
    translations = []
    for filename in ARTICLES:
        frontmatter, body = (source / filename).read_text(encoding="utf-8").split("\n---\n", 1)
        metadata = yaml.safe_load(frontmatter.removeprefix("---\n"))
        translations.append((metadata, body))

    (english, _), (german, _) = translations
    if (english["lang"], german["lang"]) != ("en", "de") or (
        english["translationKey"] != german["translationKey"]
        or english["draft"] is not german["draft"]
        or not isinstance(english["draft"], bool)
    ):
        raise ValueError("Check the founder article's languages, translation key and draft status.")
    if english["draft"] and not preview:
        return

    for (metadata, body), alternate in zip(translations, (german, english)):
        image = source / metadata["image"]
        card = image.with_suffix(".png")
        for asset in (image, card):
            shutil.copy2(asset, target / asset.name)
        metadata.update(
            template="bilingual-article.html",
            translation={"lang": alternate["lang"], "url": f'blog/{alternate["slug"]}/'},
            social_image=f"blog/{card.name}",
        )
        (target / f'{metadata["slug"]}.md').write_text(
            "---\n" + yaml.safe_dump(metadata, allow_unicode=True) + "---\n" + body,
            encoding="utf-8",
        )

    index = target / "index.md"
    latest_articles = "## Latest articles\n\n"
    entry = (
        f'### [{english["title"]}]({english["slug"]}.md)\n\n'
        f'{english["description"]}\n\n'
        f'[{german["title"]}]({german["slug"]}.md)\n\n'
    )
    heading, separator, articles = index.read_text(encoding="utf-8").partition(latest_articles)
    if not separator:
        raise ValueError("The Blog index is missing its latest articles section.")
    index.write_text(heading + separator + entry + articles, encoding="utf-8")

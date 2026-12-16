#!/usr/bin/env bash
# Build the bilingual WP01 review artifact locally. The Pages builder is independent.
set -euo pipefail
cd "$(dirname "$0")/../.."

python website/scripts/build-docs.py
python website/scripts/stage-legacy.py --preview-autonomy
python website/scripts/i18n_preview.py stage
mkdocs build --strict -f mkdocs.i18n-en.yml
python website/scripts/preserve-homepage.py
python website/scripts/render-navigation.py
python website/scripts/restore-legacy-urls.py
python website/scripts/render-legacy-html.py
mkdocs build --strict -f mkdocs.i18n-de.yml
python website/scripts/i18n_preview.py finish
python website/scripts/check-preview.py
python website/scripts/check-features.py
python website/scripts/check-getting-started.py
python website/scripts/audit-url-compatibility.py

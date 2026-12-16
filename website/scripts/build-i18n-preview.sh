#!/usr/bin/env bash
# Build the full bilingual artifact. This script never deploys.
set -euo pipefail
cd "$(dirname "$0")/../.."

python website/scripts/build-docs.py
python website/scripts/stage-legacy.py "$@"
python website/scripts/i18n_sources.py stage
mkdocs build --strict -f mkdocs.i18n-en.yml
python website/scripts/preserve-homepage.py
python website/scripts/render-navigation.py
python website/scripts/restore-legacy-urls.py
python website/scripts/render-legacy-html.py
python website/scripts/check-preview.py
python website/scripts/check-features.py
python website/scripts/check-getting-started.py
python website/scripts/audit-url-compatibility.py
mkdocs build --strict -f mkdocs.i18n-de.yml
python website/scripts/finish-i18n-site.py

#!/usr/bin/env bash
# Build the GitHub Pages production candidate. This script NEVER deploys.
# Run after checkout of pinned .ok196-sources/{ok-cluster,ok-baremetal-byoh}
# and installation of website/requirements-mkdocs.txt.
set -euo pipefail
cd "$(dirname "$0")/../.."

python -m unittest discover -s website/tests -p 'test_blog_editorial_dates.py'
python -m unittest discover -s website/tests -p 'test_byoh_guide.py'
bash website/scripts/build-i18n-preview.sh

# GitHub Pages custom domain and bypass Jekyll processing.
test "$(cat docs/CNAME)" = "openkubes.org"
cp docs/CNAME .mkdocs-site/CNAME
touch .mkdocs-site/.nojekyll

# Keep the production candidate publicly indexable.
rm -f .mkdocs-site/_headers
python website/scripts/check-github-pages-build.py
python website/tests/check_i18n_preview.py
python -m unittest discover -s website/tests -p 'test_privacy_resources.py'
python -m unittest discover -s website/tests -p 'test_privacy_legal_draft_guard.py'
python website/scripts/check-privacy-resources.py
python -m unittest discover -s website/tests -p 'test_retired_widgets.py'
echo "GitHub Pages bilingual production candidate built. No deployment was performed."

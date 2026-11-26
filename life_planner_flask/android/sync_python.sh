#!/usr/bin/env bash
# Copies the Flask site into the Android project (package "planner") before building the APK.
set -e
cd "$(dirname "$0")/.."
DEST=android/app/src/main/python/planner
rm -rf "$DEST" && mkdir -p "$DEST"
cp app.py core.py db.py domain.py lib.py "$DEST"/
cp -r templates static migrations "$DEST"/
touch "$DEST/__init__.py"
find "$DEST" -name '__pycache__' -prune -exec rm -rf {} +
echo "Copied the site into $DEST"

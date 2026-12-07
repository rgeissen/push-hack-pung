#!/bin/sh
# How the installer's page ends (ui.py says what is held). Needs a python with playwright's WebKit.
set -e
cd "$(dirname "$0")"
exec "${PUNG_TEST_PY:-python3}" ui.py

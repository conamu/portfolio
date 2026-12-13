#!/bin/sh
# Refresh the embedded CV snapshot (data/cv.json) from the public rxresume API.
# Run this when the resume changes (a few times a year), commit the result,
# then rebuild the binary. The file is committed and embedded, so builds stay
# hermetic and offline-friendly.
set -eu

URL=$(python3 -c "import json; print(json.load(open('data/about.json'))['cv_api_url'])")
if [ -z "$URL" ]; then
    echo "cv_api_url missing from data/about.json" >&2
    exit 1
fi

TMP=$(mktemp)
trap 'rm -f "$TMP"' EXIT
curl -fsS --max-time 90 -o "$TMP" "$URL"

python3 - "$TMP" <<'PY'
import json, sys
with open(sys.argv[1]) as f:
    d = json.load(f)
if not isinstance(d, dict) or not isinstance(d.get('data'), dict):
    sys.exit('unexpected envelope: missing "data"')
basics = d['data'].get('basics', {})
if not isinstance(basics, dict) or not basics.get('name'):
    sys.exit('unexpected payload: missing data.basics.name')
PY

python3 -c "import json,sys; print(json.dumps(json.load(open(sys.argv[1])), indent=2))" "$TMP" > data/cv.json
echo "Wrote data/cv.json ($(wc -c < data/cv.json | tr -d ' ') bytes) from $URL"

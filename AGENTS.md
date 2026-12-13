# Agent skills

### Issue tracker

Issues live in GitHub Issues for `conamu/portfolio`. See `docs/agents/issue-tracker.md`.

### Domain docs

Single-context layout: `CONTEXT.md` at repo root plus `docs/adr/`. See `docs/agents/domain.md`.

### CV data

The resume is a committed snapshot in `data/cv.json` (the raw public-API
envelope, pretty-printed). Refresh it with `make cv` when the resume changes
(~2-3 times a year), commit the result, then rebuild the binary. The
running app never calls the upstream API.

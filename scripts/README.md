# Release scripts

Node scripts used around a release (Node 20+ for built-in `fetch`).

## release-notes.mjs

Build release notes from the git range of a tag, grouped into 新功能 / 修复 / 其他:

```sh
node scripts/release-notes.mjs --from v1.1.53 --to v1.1.54 --output /tmp/release-body.md
```

Without `--from`, the previous tag reachable from `--to` is used. `--repo owner/name` is inferred from the origin remote when omitted.

## verify-release.mjs

Verify a published release after the build workflows finish: asset count (default 36), every non-`.sha256` asset has a checksum companion, and each checksum matches the asset's GitHub digest (falls back to a streamed SHA-256 when no digest is exposed):

```sh
GH_TOKEN=... node scripts/verify-release.mjs --tag v1.1.54 --expect-assets 36
```

## release-watch.mjs

Wait for the workflows triggered by the tag (`Release XS-UI`, `Release XS-UI for Docker` by default) and report their result; optionally POST the summary to `--webhook` / `RELEASE_NOTIFY_WEBHOOK` as `{"text":"..."}` (Slack-compatible):

```sh
GH_TOKEN=... node scripts/release-watch.mjs --tag v1.1.54 --webhook https://example.invalid/hook
```

## GitHub Actions

`Release XS-UI` creates missing tag releases with `release-notes.mjs` output and runs
`verify-release.mjs` (36 assets) after all upload jobs. `release-notify.yml` runs
`release-watch.mjs` when the Docker workflow completes; set a repository secret
`RELEASE_NOTIFY_WEBHOOK` for Slack-compatible `{"text": ...}` notifications.

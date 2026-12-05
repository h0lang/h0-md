# A local Beads issue handoff rendered by native H0 tools

This recorded Windows x64 workflow uses Beads 1.3.4's embedded CLI to create, close and retrieve a real local issue, then projects its complete report description and closed status through h0-jq 0.2.4 and renders it with h0-md 0.1.2. The UTF-8 body links completed H0 core, Homebrew and Scoop CI receipts. It is a stored handoff record, not new external adoption evidence.

Beads is a separate dependency. Its tested executable is 157,179,392 bytes, so this is not a small-complete-stack claim. No compiler, Python or Node runtime is needed by these native commands. The private verification driver used Python 3.10; that driver is not bundled or required for the ordinary commands below. No model, browser or persistent service was requested. Linux and macOS were not tested.

## Pinned prerequisites

Use the following exact Windows x64 files in a dedicated bin directory outside the fresh issue workspace. Verify SHA256 before invoking them; this example does not install or globally activate anything.

| Component | Official source | Executable bytes | Executable SHA256 |
| --- | --- | ---: | --- |
| Beads 1.3.4 | [Official ZIP](https://github.com/gastownhall/beads/releases/download/v1.3.4/beads_1.3.4_windows_amd64.zip) | 157179392 | `1cbe948667e441e80983681501b05cbaaad64eba0f5b07af861daea8fdb9ade4` |
| h0-jq 0.2.4 | [Native executable](https://github.com/h0lang/h0-jq/releases/download/v0.2.4/h0-jq-windows-x64.exe) | 344064 | `e2f4b9a62556331db2a6261c5d88905523b32274ebaf533d1c496a38b78d5772` |
| h0-md 0.1.2 | [Native executable](https://github.com/h0lang/h0-md/releases/download/v0.1.2/h0-md-windows-x64.exe) | 160256 | `ffe0c9af2487546a0cdf6e07aedbedc798878ff14a81d4d8011fad5c22bd3dd6` |

The Beads ZIP is 54,271,934 bytes, SHA256 `e66e7b66c0d1ac6a878951462edddb4a177532aff3fc22989daac115feaaef11`. Its [official checksums](https://github.com/gastownhall/beads/releases/download/v1.3.4/checksums.txt) also identify the archive. Rename the H0 files to `h0-jq.exe` and `h0-md.exe`; the Beads ZIP already contains `bd.exe`. Beads is MIT-licensed; H0 tools are Apache-2.0. No binaries or third-party source are vendored here.

## Isolated workspace and environment

The recorded trial used a fresh D-drive directory outside any existing Git or Beads ancestor. A caller may choose another writable Windows location, but should retain that detached-workspace arrangement. The example's directory-scoped `* -text` attributes preserve all checked-in fixture and JSON bytes even with Git `core.autocrlf=true`.

Before the first command, start from a filtered child environment rather than inheriting credentials or project settings. Keep only required Windows system variables (`SYSTEMROOT`, `WINDIR`, `COMSPEC`, `PATHEXT`, `OS`, `NUMBER_OF_PROCESSORS`, `PROCESSOR_ARCHITECTURE`) and explicitly supply these paths/settings:

| Setting | Value |
| --- | --- |
| `PATH` | Dedicated verified bin directory plus Windows System32; the recorded trial deliberately had no Git command on this PATH |
| `TEMP`, `TMP`, `TMPDIR` | Fresh workspace tmp folder |
| `USERPROFILE`, `APPDATA`, `LOCALAPPDATA` | Separate fresh workspace folders |
| `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME` | Separate fresh workspace config/cache/data/state folders |
| `DOLT_ROOT_PATH` | Fresh workspace Dolt-global folder; avoids the dependency's user-home fallback |
| `BEADS_DIR` | Exact fresh `<workspace>/.beads` path |
| `BEADS_ACTOR` | Explicit chosen local actor; the recorded run used `h0lang` |
| `BD_DISABLE_METRICS`, `BD_DISABLE_EVENT_FLUSH` | `1`, `1` |
| `OTEL_SDK_DISABLED`, `BD_JSON_ENVELOPE`, `NO_COLOR` | `true`, `1`, `1` |

Do not assign `HOME` or `CODEX_HOME`. Do not reuse user profile/configuration, inherit provider/Git credentials, or read unrelated dotenv files. The fresh selected `.beads` directory must contain no `.env`. Explicit `BEADS_DIR` supports a standalone embedded workspace without creating a Git repository. Unexpected server mode, attribution or configuration is a failure; no fallback or permission change is part of this example. These source-based settings do not claim measured global zero-network traffic.

## Recorded command contract

Copy `report-source.md` into the fresh workspace. Under the isolated environment above, the following PowerShell 7.4+ block documents the ordinary command sequence. Set the three absolute executable paths to your verified bin directory and run from the fresh workspace. Each native exit is checked before consuming its output. PowerShell 7.4+ native stdout redirection preserves byte streams.

```powershell
& {
    $ErrorActionPreference = 'Stop'
    $bin = 'D:\Codex\Projects\beads-report-bin'
    $bd = Join-Path $bin 'bd.exe'
    $jq = Join-Path $bin 'h0-jq.exe'
    $md = Join-Path $bin 'h0-md.exe'
    $actor = $env:BEADS_ACTOR
    if ([string]::IsNullOrWhiteSpace($actor)) { throw 'Choose an explicit local actor' }
    & $bd --actor $actor version --json > version.json
    if ($LASTEXITCODE -ne 0) { throw 'Version command failed' }
    & $bd --actor $actor init --non-interactive --prefix h0report --skip-hooks --skip-agents
    if ($LASTEXITCODE -ne 0) { throw 'Embedded initialization failed' }
    & $bd --actor $actor create 'H0 native r3 release handoff' --body-file (Join-Path $PWD 'report-source.md') --json > created.json
    if ($LASTEXITCODE -ne 0) { throw 'Create failed' }
    $created = Get-Content -Raw -LiteralPath created.json | ConvertFrom-Json
    if ($created.schema_version -ne 1 -or $created.data.status -ne 'open') { throw 'Unexpected create envelope' }
    $issueId = $created.data.id
    if ([string]::IsNullOrWhiteSpace($issueId)) { throw 'Actual issue ID missing' }
    & $bd --actor $actor close $issueId --reason 'Published CI receipts recorded in the handoff' --json > closed.json
    if ($LASTEXITCODE -ne 0) { throw 'Close failed' }
    & $bd --actor $actor show $issueId --json > shown.json
    if ($LASTEXITCODE -ne 0) { throw 'Show failed' }
    & $jq -r '.data[0].description' shown.json > report.md
    if ($LASTEXITCODE -ne 0) { throw 'Description projection failed' }
    & $jq -r '.data[0].status' shown.json > status.txt
    if ($LASTEXITCODE -ne 0) { throw 'Status projection failed' }
    & $md report.md > report.html
    if ($LASTEXITCODE -ne 0) { throw 'HTML rendering failed' }
}
```

The full 668-byte stored body has no final LF. Native jq raw output adds one LF, yielding the exact 669-byte `expected-report.md`; the full HTML must equal the 910-byte `expected-report.html`. The projected status is exactly `closed` plus LF (`expected-status.txt`). Compare complete byte arrays, without trimming or line-ending normalization. The raw recorded issue JSON uses the actual actor `h0lang`; another caller's local actor does not need to match that identity. The body and output goldens do not depend on the issue ID or actor.

A separate `bd --actor <actor> show h0report-zzzzzzzzzz --json` read exited 1 with a real JSON error in the recorded workspace. Our sequential harness then made zero downstream jq/md invocations for that failed producer. This is our producer guard, not a Beads task-DAG or scheduler capability. A new caller should first ensure that missing ID does not name their own issue.

## Recorded evidence and limits

[Version](verification/version.json), [create](verification/create.json), [close](verification/close.json), [show](verification/show.json) and [missing issue](verification/missing-issue.json) are byte-exact native stdout from the single trial. No private paths, profiles, metadata/configuration, credentials or environment dumps are included. [Summary](verification/summary.json) records their source hashes, the six Beads/two jq/one md command counts and independent offline verification.

The root-owned trial completed all nine direct commands. Normal and optimized Python offline checks passed and rejected wrong full HTML and wrong lifecycle status. This is one owner-run Windows x64 embedded CLI fixture, not a general Beads/jq/CommonMark compatibility, agent selection, model, performance or outside-adoption result. Ordinary subprocess completion is not a general descendant or global-service cleanup proof.

The PowerShell block documents the tested underlying command sequence and isolation contract; that block has not itself been executed as a fresh public recipe. The original private driver is not presented as a portable launcher. No execution is performed merely by opening this example.

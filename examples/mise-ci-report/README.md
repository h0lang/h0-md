# Native CI report through a real mise task DAG

This Windows x64 example extracts a complete Markdown field from a frozen JSON CI record using H0's native `h0-jq`, then renders it with native `h0-md`. The record links completed core, Homebrew and Scoop CI runs. It contains Korean UTF-8 text, headings, lists, links and inline code. The two executables are compiled from [H0](https://github.com/h0lang/h0).

The tested clients were mise 2026.12.3, h0-jq 0.2.4 and h0-md 0.1.2. mise is a separate dependency. Neither H0 executable requires Python or Node for this task. This example does not test Linux shells, general jq compatibility, full CommonMark compliance, AI selection or performance.

## Pinned prerequisites

Use the Windows x64 native files below, renamed `h0-jq.exe` and `h0-md.exe`, together with the official mise executable in one dedicated bin directory. Verify the exact bytes before running. No installer, global activation or Scoop compiler launcher is used.

| File | Bytes | SHA256 |
| --- | ---: | --- |
| [h0-jq.exe](https://github.com/h0lang/h0-jq/releases/download/v0.2.4/h0-jq-windows-x64.exe) | 344064 | `e2f4b9a62556331db2a6261c5d88905523b32274ebaf533d1c496a38b78d5772` |
| [h0-md.exe](https://github.com/h0lang/h0-md/releases/download/v0.1.2/h0-md-windows-x64.exe) | 160256 | `ffe0c9af2487546a0cdf6e07aedbedc798878ff14a81d4d8011fad5c22bd3dd6` |
| [mise.exe](https://github.com/jdx/mise/releases/tag/v2026.12.3) | 282296952 | `ef6b731c8be3fc8893b3af4ec8c1e8d0f9be6dbc93293b40fe5afdb917d25857` |

The official `mise-v2026.12.3-windows-x64.zip` transport is 95677608 bytes, SHA256 `14195a01066b788a4535d6eb698d2a3ca37fdba155131f865ab9a5d78dab0161`; its executable is `mise/bin/mise.exe`. The sizes above describe separate components, not a complete small runtime stack. H0 jq and md are Apache-2.0; mise is MIT. Downloaded tools are not committed here.

## Task contract

`h0-ci.mise.toml` has exactly two tasks. `render` depends on `extract`; each task has a single native command. On Windows mise uses `cmd /c`, so a trailing successful command could hide the native failure. There is no trailing command in either task.

The JSON `.markdown` value contains 668 UTF-8 bytes without a final line feed. `h0-jq -r` adds one line feed. Expected artifacts are the complete 669-byte `expected-report.md` and 910-byte `expected-report.html`; do not trim either output. The directory-scoped `.gitattributes` uses `* -text`, so ordinary Git checkout preserves the exact bytes of these fixtures, the task configuration and recorded reports even with `core.autocrlf=true`.

## Isolated execution

Run in a fresh working directory (the recorded maintainer trial used D:). Copy `h0-ci.mise.toml` and `ci-records.json` into a fresh `positive` child directory. Keep the dedicated bin directory outside that child. Use only its native tools plus Windows System32 on the child PATH. This is the tested isolation arrangement, not a claim that mise never reads global configuration by default.

Before the first mise invocation, supply an allowlisted child environment containing Windows `SYSTEMROOT`, `WINDIR`, `COMSPEC`, `PATHEXT`, `OS`, `NUMBER_OF_PROCESSORS` and `PROCESSOR_ARCHITECTURE` when present, and these explicit settings:

| Setting | Value |
| --- | --- |
| `PATH` | Dedicated bin directory, followed by Windows System32 |
| `TEMP`, `TMP`, `TMPDIR` | Fresh working-directory tmp folder |
| `USERPROFILE`, `APPDATA`, `LOCALAPPDATA` | Separate fresh working-directory folders |
| `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME` | Fresh working-directory config/cache/data/state folders |
| `MISE_CONFIG_DIR`, `MISE_SYSTEM_CONFIG_DIR` | Fresh working-directory config/system-config folders |
| `MISE_GLOBAL_CONFIG_FILE` | Explicit empty `config.toml` in that config folder |
| `MISE_CACHE_DIR`, `MISE_DATA_DIR`, `MISE_STATE_DIR`, `MISE_TMP_DIR` | The corresponding fresh working-directory folders |
| `MISE_CEILING_PATHS` | The direct parent of the positive directory; this boundary is exclusive |
| `MISE_OVERRIDE_CONFIG_FILENAMES` | `h0-ci.mise.toml` |
| `MISE_OVERRIDE_TOOL_VERSIONS_FILENAMES` | `none` |
| `MISE_OFFLINE`, `MISE_AUTO_INSTALL` | `true`, `false` |
| `H0_REPORT_FILTER` | `.markdown` |

Do not inherit provider credentials, GitHub tokens, dotenv settings or other mise settings. No `HOME` or `CODEX_HOME` override is needed. Verify the fresh child contains no `.env` or `.miserc` files. The explicit empty global file replaces the home fallback; the exclusive ceiling prevents parent project discovery. Trust only the reviewed exact file below, not a parent directory or all files. The trust record is confined to the isolated state directory.

From that positive directory, invoke the absolute dedicated mise executable for these commands (replace the example path with your verified bin path):

```powershell
& {
    $ErrorActionPreference = 'Stop'
    $mise = 'D:\Codex\Projects\h0-ci-report\bin\mise.exe'
    & $mise trust (Join-Path $PWD 'h0-ci.mise.toml')
    if ($LASTEXITCODE -ne 0) { throw 'Exact-file trust failed' }
    & $mise config ls --json
    if ($LASTEXITCODE -ne 0) { throw 'Config listing failed' }
    & $mise --version
    if ($LASTEXITCODE -ne 0) { throw 'Version check failed' }
    & $mise run --timeout 60s --report-file (Join-Path $PWD 'mise-run.json') render
    if ($LASTEXITCODE -ne 0) { throw 'CI report DAG failed' }
}
```

The config list must contain the exact local task file and at most the explicit empty global config, with no tools and no override records. The first version token must be exactly `2026.12.3`. A successful report has schema version 1, overall `passed`, and `extract` then `render` both `passed` with exit 0. Compare both complete artifact byte arrays with the supplied expected files.

For the negative control use a separate fresh `negative` child with the same config/input, independently isolated folders and exact-file trust. Set only `H0_REPORT_FILTER` to `.[`. Invoke the same `run --timeout 60s --report-file ... render` command. Expected mise exit is 3, overall report is `failed`, `extract` is `failed` with exit 3, and `render` is `not_run` with null exit/start/end fields. There must be no `report.html`; stderr includes `h0-jq: compile error: invalid filter`. Do not run the positive DAG again merely to inspect or combine reports.

## Recorded scope and first collector failure

[Positive task report](verification/positive.json), [negative task report](verification/negative.json) and [verification summary](verification/summary.json) preserve the actual task states and output hashes. The two raw task reports are copied byte-for-byte; their duration fields are records of these runs, not a performance comparison.

The maintainer trial executed the positive DAG successfully and produced the two exact artifacts. Its first Python 3.10 collector then failed to parse a seven-digit RFC3339 fractional timestamp; that overall failed record is preserved. An independent offline check compares timestamp ordering using integer nanoseconds, supporting up to nine fractional digits without truncation or floating-point rounding. The negative DAG was subsequently executed once in a fresh directory after that positive verification. An independent combined raw-record verification passed: positive mise exit 0, negative mise exit 3, three native tool invocations in total, and normal/optimized offline checks with four negative controls. This is a record of the maintainer trial, not a new run of these documentation commands.

The report describes maintainer-run packaging CI, not independent adoption. The source recipe and fixed expectations are provided here without bundling any executable, client, compiler or model. This README command block documents the tested underlying commands and isolation contract; it has not itself been executed as a fresh extraction recipe.

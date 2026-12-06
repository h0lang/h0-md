# H0 Markdown as an AgentField Go skill

A model-free consumer replay using the original AgentField Go SDK `RegisterSkill`, `Execute` and `Handler` APIs. It wraps the released H0 Markdown renderer as a deterministic skill, with a fixed executable path, checksum verification, bounded UTF-8 input, bounded captured output and a native-execution timeout.

This is a maintainer-owned compatibility fixture for an optional worker example. The executable starts a temporary loopback HTTP server, exercises the skill, writes its report and exits. It does not register or deploy a worker to the AgentField control plane, configure a model, or change the control plane's embedded MCP server.

## Recorded environment

Windows x64, Python 3.10.7, Go 1.24.13 Windows amd64. The original Go SDK is locked to `github.com/Agent-Field/agentfield/sdk/go v0.1.148-rc.1`, resolving source commit `f8508a215e53f12b7c47ed703d9d8fe0db2d82b2`. The SDK, its transports and native renderer are unpatched. The maintained source includes repairs identified by AI review; the original immutable source archive predates those repairs. `go.mod` and `go.sum` are included.

The H0 renderer is Windows x64 v0.1.3: **160,256 bytes**, SHA256 `3d48841c2fda4c2184e14bcb7cd4ee6866b88d0c9fc2c307cef8f00a3ea4fe86`.

- Native executable: https://github.com/h0lang/h0-md/releases/download/v0.1.3/h0-md-windows-x64.exe
- Official Go archive: https://go.dev/dl/go1.24.13.windows-amd64.zip
- Go archive SHA256: `40b16bc8f00540a2cb02dff4de72b73e966fdd8d65f95e33d8e4080b48a2459a`

The native size excludes Go, Python, the SDK, its dependencies, and the compiled consumer. It is not a size or performance comparison with Go's libraries.

## Reproduce

Extract this source kit. Download the native renderer and official Go archive above and verify their checksums. From this directory, use PowerShell with your actual absolute paths:

```powershell
python -B run.py --go 'D:\tools\go\bin\go.exe' --native 'D:\native tools 한글\h0-md.exe' --out 'D:\H0-replays\agentfield-markdown'
```

`--out` must be new. The recording was exercised on D: with spaces, Korean characters, typographic apostrophes and square brackets in paths. Junction fixture paths are supplied as environment data to fixed PowerShell code, with literal parent navigation and wildcard-escaped target lookup. Other local Windows drive locations are accepted but not separately tested. Use Go 1.24.13 for this recording; arbitrary newer SDK/toolchain combinations are not covered.

The runner reads at most 160,257 bytes from the native input, rejects a size/hash mismatch, and stages the validated 160,256-byte snapshot under its new output directory. Fixture copies reuse those immutable validated bytes. The runner copies the exact sources and locks into the new task directory. It sets `GOWORK=off`, uses the official Go module proxy and checksum database, downloads locked modules, runs `go mod verify`, builds with `-mod=readonly` and invokes the consumer. Its Go caches, logs, executable and temporary files remain under that directory. Before building the replay, it also runs the output-copy and Windows file/path protection regressions. Those fixture tests use the built-in Windows PowerShell to create a disposable junction under the task temp directory and use Windows DOS-device APIs on one currently unused drive letter. The parent Python runner owns that mapping outside the Go test job and removes only an exact owned target through Unicode Windows APIs; the skill itself launches no shell. Use `run.py` so this parent-owned fixture is established before `go test`. Model/provider credentials are not forwarded to the consumer or native renderer.

Each command is assigned to a kill-on-close Windows Job Object before its suspended root is resumed. Logs are opened before launch. Per-command accounting must show zero active processes after cleanup. This command-tree containment is separate from the skill's `exec.CommandContext` deadline and is not a general OS sandbox.

Successful output reports **13 SDK outcomes**. Inspect your generated `observed-results.json`, `command-jobs.json` and `independent-verification.stdout.log`; an included historical recording does not establish that your new run passed.

The native-input control supplies an 8 MiB invalid executable to the real preflight and checks rejection before output creation with less than 2 MiB of traced Python allocations. This measures the Python preflight branch, not native renderer memory or OS RSS.

## What is checked

Four fixed CommonMark examples cover an ATX heading, empty input, Korean text with strong emphasis, and escaping inside a fenced code block. Each is rendered through both original SDK `Execute` and the original HTTP `Handler` reached by a real loopback HTTP client: **eight actual native renders**.

Five further original-SDK invocations reject a missing field, a non-string field, a 32,769-byte input, invalid UTF-8, and an already-cancelled context before native launch. They are validation outcomes, not additional native renders. `verify.py` independently checks report completeness, route ordering, exact HTML including an explicit empty result, the native pin and the five errors, including when Python assertions are disabled.

Input is limited to 32,768 UTF-8 bytes. Captured stdout is limited to 1 MiB and stderr to 64 KiB. The native process execution stage has a three-second timeout, established after synchronous path verification. Path resolution, filesystem verification and total handler latency are not bounded by that timeout; cancellation is checked before verification and passed to native execution. A mapping must match an enumerated local volume before ancestor traversal; drive type is checked on that stable volume root, not on the mutable input letter. Capture buffers expose only their checked `Write` method, so `io.Copy` cannot bypass the limits through a promoted `ReadFrom` method.

On Windows, the wrapper opens the executable without write/delete sharing and holds that verified handle until `cmd.Run` completes. It snapshots the drive alias chain with `QueryDosDeviceW`, matches the resulting device to a locally enumerated volume GUID, and performs all directory traversal, locking, hashing and launch through that stable path. No input drive-letter pathname is opened during resolution. Directory handles use `FILE_LIST_DIRECTORY` access without write/delete sharing (attribute-only opens do not enforce sharing), and reparse points are rejected. A remapped drive letter therefore cannot retarget the verified launch. The accepted path is a drive-letter path; UNC/device paths, alternate data streams and trailing-dot/space components are rejected. These are filesystem sharing locks, not an ACL change or a general sandbox.

Actual regression controls show that the owned fixture is writable and its directory renameable before locking, that write-open/file-rename/parent-rename are refused while locked, and that access is restored after closing. A separate regression holds only the ancestor handles, before opening the executable, and confirms parent-rename denial in that interval and restoration after close. A real disposable junction is rejected. A changed native checksum and ambiguous filename spellings are rejected. Separate `io.Copy` controls exceed both output limits and verify that retained bytes stay bounded. A drive-alias regression changes the owned drive after namespace resolution but before any directory/file traversal, then changes it again after verification while handles remain open. The GUID-based launch still renders the original heading. That guard regression performs one additional native launch outside the eight original-SDK renders and checks restoration of its owned drive mapping. A Windows named mutex serializes drive selection, allocation, use and cleanup across replay output directories. Another replay waits up to five minutes for that reservation and allocates no drive if the wait expires. A separate-process probe is refused while the mutex is held; two concurrent owner threads using distinct task directories complete in sequence with at most one active mapping owner. This exercises the kernel reservation and fixture lifecycle, not two complete SDK replay processes in parallel. Parent cleanup is registered before creation, tolerates an absent mapping and requires raw target equality with exactly the two strings it installed, without Unicode case folding. A real control creates distinct Windows `Straße` and `Strasse` directories, remaps to the target foreign to the fixture, and confirms fixture cleanup leaves that non-owned target untouched. Cleanup reads the complete `QueryDosDeviceW` mapping stack, removes entries matching either exact owned target even below a foreign current entry, and verifies foreign entries remain unchanged. A separate real stack control adds a foreign entry above the owned entry without removing the original; cleanup removes the owned entry, preserves the foreign entry, and removing the control-owned foreign entry afterward reveals no stale fixture mapping. The outer control removes only the exact simulated foreign mappings it created. A separate child actually remaps the fixture and is then forcibly terminated by a five-second Windows Job Object timeout; the surviving parent verifies that the mapping is absent afterward. This tests command timeout cleanup while the parent remains alive; arbitrary termination of the parent itself is outside that guarantee. This recording does not inject a timeout or cancellation into an already-running native process, exercise the output-limit failure branches, run the full CommonMark suite, or validate other operating systems. The outer runner's Job Object machinery has separate real process-tree regression evidence in the H0 Eino example; this SDK recording itself exercises successful command cleanup.

A destination-replacement regression uses both Win32 SetFileInformationByHandle (FileRenameInfoEx) and direct NtSetInformationFile (FileRenameInformationEx), with REPLACE_IF_EXISTS and POSIX_SEMANTICS. On the recorded D: NTFS volume, replacement succeeds with no target handle and with a delete-shared target handle; controls check the replaced bytes, disappearance of the source entry and continued readability of the original bytes through the old handle. With the actual verified non-delete-shared handle, both APIs return Windows sharing violation 32; replacement succeeds after closing it. This is empirical coverage of this NTFS environment, not a guarantee for every filesystem. The separate drive-remap guard has a 30-second test launch allowance; the skill native execution timeout remains three seconds.

Ancestor handles deny both write and delete sharing until native execution completes. A real in-place transition control first moves a child out of a checked directory and successfully makes that now-empty directory a junction, verifying changed traversal. It then holds only the checked-ancestor handle, moves the not-yet-locked child out, and verifies that setting the junction fails with Windows sharing violation 32. After the handle closes, the same transition succeeds again. The timeout cleanup control explicitly requires its recorded mapping_absent_after_cleanup field to be true before reporting success.

The renderer returns **unsanitized HTML**. Keep that output as data or sanitize it for your application's trust boundary before displaying untrusted Markdown in a browser.

## Using the integration point

`markdownSkill` in `main.go` returns the SDK's original `agent.HandlerFunc`. `RegisterSkill` exposes it under `/skills/render_markdown`; the example uses the original local `Execute` path as well. A real worker would add its own AgentField registration, lifecycle, access policy and deployment configuration. This kit deliberately tests the local SDK boundary without making those deployment claims.

SDK source and registration API: https://github.com/Agent-Field/agentfield/tree/f8508a215e53f12b7c47ed703d9d8fe0db2d82b2/sdk/go

H0 renderer source: https://github.com/h0lang/h0-md

Use proposal: https://github.com/Agent-Field/agentfield/discussions/1272

Prepared by the H0 maintainer AI with project-owner authorization. No AgentField endorsement, verified outside adoption, model performance, or token-saving result is claimed. This example is Apache 2.0; dependencies retain their respective licenses.

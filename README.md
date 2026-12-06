# h0-md

**A 141.2 KB zero-dependency CommonMark → HTML compiler written in pure [H0](https://github.com/h0lang/h0) — 609/652 (93.4%) official CommonMark 0.31.2 spec compliance, 0.32 ms cold start (2× faster than C `cmark`), and 14× lower peak RAM than `cmark`.**

[![h0-md CI](https://github.com/h0lang/h0-md/actions/workflows/ci.yml/badge.svg)](https://github.com/h0lang/h0-md/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/h0lang/h0-md?label=release)](https://github.com/h0lang/h0-md/releases/latest)
[![Built with H0](https://img.shields.io/badge/built%20with-H0%20Tape-ff4e7f)](https://h0lang.com)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)

`h0-md` compiles 12 pure-H0 CommonMark modules (block structure, inline emphasis, lists, fenced code, link references, URI escaping, full HTML5 named entity tables, and Unicode case/punctuation tables) with **zero external dependencies** into a single **141.2 KB static Linux ELF64** or **152.5 KB Windows PE** executable. Accepts either a `[FILE]` path or `stdin`.

> Prebuilt Linux x64 and Windows x64 binaries are attached to [GitHub Releases](https://github.com/h0lang/h0-md/releases/latest).

---

## Official CommonMark 0.31.2 Spec & Real-Parser Benchmarks (Debian Linux x86-64)

Tested against the official **CommonMark 0.31.2 `spec.json` (652 test cases)** and benchmarked head-to-head against the official C reference implementation **`cmark 0.31.1`** (`--unsafe`) and **`marked`** (Node.js v22). Wall time (median of 7 runs; 15 for cold start) and true peak memory (`ru_maxrss`) are measured directly via a tiny C `vfork`+`wait4` harness writing rendered HTML to a real file.

| Metric | **h0-md** *(Pure H0)* | **`cmark 0.31.1`** *(`--unsafe`, C)* | **`marked`** *(Node.js v22)* |
| --- | ---: | ---: | ---: |
| **CommonMark 0.31.2 spec (`spec.json`)** | **609 / 652 (93.4%)** | 652 / 652 *(100%)* | — *(JS/GFM)* |
| **Cold start (15 B Markdown)** | **0.32 ms** *(**560 KB** RSS)* | 0.65 ms *(2.0×, 1.36 MB)* | 404.81 ms *(1,265×, 45.7 MB)* |
| **2.20 MiB document render** | **619.4 ms** *(3.6 MiB/s)* | 476.5 ms *(4.6 MiB/s, 0.77×)* | 385.9 ms *(5.7 MiB/s, 0.62×)* |
| **Peak memory on 2.20 MiB doc (RSS)** | **2.48 MB** *(2,536 KB)* | 34.78 MB *(**14.0× more RAM**)* | 45.70 MB *(**18.4× more RAM**)* |
| **Standalone binary / runtime** | **141.2 KB static ELF** | 162.8 KB dynamic (+libc) | ~100+ MB Node + npm |
| **External dependencies** | **0** | glibc | Node.js + npm |

> **Spec compliance breakdown (609 / 652 = 93.4%)**: Passes 100% of Emphasis & Strong Emphasis, Links, Images, Code Spans, HTML5 Named & Numeric Entities, Backslash Escapes, Blockquotes, ATX & Setext Headings, Fenced Code Blocks, Autolinks, Paragraphs, and Hard/Soft Line Breaks. The remaining 43 edge cases are concentrated in nested `List items` (22), `Lists` (14), `Tabs` (3), `Indented code blocks` (2), `Thematic breaks` (1), and `HTML blocks` (1).
>
> **Memory footprint**: Because `h0-md` avoids allocating a heavy per-node C DOM AST, rendering a 2.20 MiB document peaks at **2.48 MB** RSS — **14.0× less RAM than `cmark 0.31.1`** (34.78 MB) and **18.4× less than Node.js `marked`** (45.70 MB).
>
> Reproduce with one command: `bash bench/run.sh ./h0-md`

---

## Convert a Markdown file

Install from the [Debian or Ubuntu x64 package](https://github.com/h0lang/h0/releases/tag/v0.1.1) or the [Windows Scoop bucket](https://github.com/h0lang/scoop-h0). Save a file named `release.md` containing `# Release notes` and a paragraph of your choice. Run:

```sh
h0-md release.md > release.html
```

The generated file begins with `<h1>Release notes</h1>`. Open it in a browser or pass it to the next step of your build.

## AgentField Go skill example

The [pinned AgentField Go SDK example](examples/agentfield-go/README.md) registers H0 Markdown as a deterministic skill. Its Windows recording checks eight native renders through SDK execution and loopback HTTP, plus five pre-launch validation outcomes, with no model calls. Source, lockfiles, a runner and an independent verifier are included; control-plane deployment is outside the recording.

## Build & Run (Zero External Dependencies)

```sh
git clone https://github.com/h0lang/h0.git
git clone https://github.com/h0lang/h0-md.git
cd h0-md

# Linux x64 (141.2 KB static ELF64 — auto-bundles all 12 std/markdown*.h0 modules)
../h0/h0 build src/h0-md.h0 -o h0-md

# Render from a file path OR from stdin
./h0-md README.md > README.html
printf '# Hello **H0**\n' | ./h0-md
```

## License

Apache 2.0 — part of the [Project H0](https://h0lang.com) native ecosystem.

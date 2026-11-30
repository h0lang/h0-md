# h0-md

**A 138.2 KB zero-dependency CommonMark → HTML compiler written in pure [H0](https://github.com/h0lang/h0) — 0.99 ms cold start, 8.7 MB RSS, full HTML5 entities & Unicode tables.**

[![h0-md CI](https://github.com/h0lang/h0-md/actions/workflows/ci.yml/badge.svg)](https://github.com/h0lang/h0-md/actions/workflows/ci.yml)
[![Built with H0](https://img.shields.io/badge/built%20with-H0%20Tape-ff4e7f)](https://h0lang.com)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)

`h0-md` compiles 12 pure-H0 CommonMark modules (block structure, inline emphasis, lists, fenced code, link references, URI escaping, full HTML5 named entity tables, and Unicode case/punctuation tables) with **zero external dependencies** into a single **138.2 KB static Linux ELF64** or **141.5 KB Windows PE** executable.

---

## Measured Benchmarks (2.20 MiB CommonMark Document · Debian Linux x86-64)

| Metric | **h0-md** *(Full CommonMark)* | Python 3.9 *(4-regex subset only)* | Node.js v22 *(4-regex subset only)* |
| --- | ---: | ---: | ---: |
| **Cold start (1 paragraph)** | **0.99 ms** *(1.0×)* | 88.78 ms *(90× slower)* | 238.47 ms *(242× slower)* |
| **2.20 MiB document render** | **565.2 ms** *(3.9 MiB/s)* | 553.6 ms *(4-regex only)* | 392.1 ms *(4-regex only)* |
| **Peak memory (RSS)** | **8.7 MB** | 20.1 MB *(2.3×)* | 60.6 MB *(7.0×)* |
| **Standalone binary / runtime** | **138.2 KB static ELF** | ~50+ MB Python | ~100+ MB Node.js |
| **External dependencies** | **0** | Python interpreter | Node.js runtime |

> Note: `h0-md` performs full CommonMark block/inline parsing, HTML5 entity decoding (`&copy;`, `&#65;`), reference link resolution, and HTML escaping — whereas the Python/Node baseline rows above only apply 4 trivial regex substitutions to illustrate runtime/startup/memory overhead.

---

## Build & Run (Zero External Dependencies)

```sh
git clone https://github.com/h0lang/h0.git
git clone https://github.com/h0lang/h0-md.git
cd h0-md

# Linux x64 (138.2 KB static ELF64 — auto-bundles all 12 std/markdown*.h0 modules)
../h0/h0 build src/h0-md.h0 -o h0-md

# Render Markdown from stdin
printf '# Hello **H0**\n' | ./h0-md
```

## License

Apache 2.0 — part of the [Project H0](https://h0lang.com) native ecosystem.

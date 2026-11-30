#!/usr/bin/env bash
set -euo pipefail
BIN="${1:-./h0-md}"

python3 - "$BIN" <<'PY'
import os, shutil, statistics, subprocess, sys, time

H0 = sys.argv[1]
block = (
    "# Project H0 Benchmark Document\n\n"
    "This paragraph tests **strong emphasis**, *italic spans*, `inline_code()`, "
    "HTML entities like &copy; &amp; &mdash;, and [inline links](https://h0lang.com \"H0\").\n\n"
    "- First list item with **nested *emphasis*** and [reference][ref1]\n"
    "- Second list item with `a + b * c` and escaped \\*stars\\*\n"
    "- Third list item with autolink <https://github.com/h0lang/h0>\n\n"
    "> A blockquote containing **bold text** and a [link](https://example.com).\n\n"
    "```h0\n0 a\\b\"Hello from H0.\\n\" ?D:!\\taZa.1 :fl\n```\n\n"
    "[ref1]: https://h0lang.com/docs/h0-agent-v0.1.0.txt \"Agent Spec\"\n\n"
)
doc = (block * 4000).encode("utf-8")
doc_mb = len(doc) / (1024 * 1024)
print(f"h0-md binary: {os.path.getsize(H0):,} B ({os.path.getsize(H0)/1024:.1f} KB)")
print(f"Document: {len(doc):,} bytes ({doc_mb:.2f} MiB)")

def meas(cmd, payload, runs=5):
    subprocess.run(cmd, input=payload, stdout=subprocess.DEVNULL, check=True)
    ts = []
    for _ in range(runs):
        t0 = time.perf_counter()
        subprocess.run(cmd, input=payload, stdout=subprocess.DEVNULL, check=True)
        ts.append((time.perf_counter() - t0) * 1000.0)
    return statistics.median(ts)

targets = [("h0-md", [H0])]
if shutil.which("cmark"): targets.append(("cmark", ["cmark"]))
for name, cmd in targets:
    med = meas(cmd, doc)
    cold = meas(cmd, b"# Hello **H0**\n", runs=15)
    print(f"  {name:10s} | 2.2 MiB = {med:7.1f} ms ({doc_mb/(med/1000):5.1f} MiB/s) | cold start = {cold:5.2f} ms")
PY

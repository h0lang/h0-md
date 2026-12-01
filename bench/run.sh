#!/usr/bin/env bash
set -euo pipefail
BIN="${1:-./h0-md}"
CMARK_BIN="${2:-cmark}"

LC_ALL=C python3 - "$BIN" "$CMARK_BIN" <<'PY'
import os, re, shutil, statistics, subprocess, sys, tempfile, time

H0, CMARK = sys.argv[1], sys.argv[2]
MEAS_C = r"""
#define _GNU_SOURCE
#include <stdio.h>
#include <unistd.h>
#include <sys/wait.h>
#include <sys/resource.h>
#include <time.h>
int main(int argc, char **argv) {
    if (argc < 2) return 2;
    struct timespec t0, t1;
    clock_gettime(CLOCK_MONOTONIC, &t0);
    pid_t pid = vfork();
    if (pid == 0) { execvp(argv[1], argv + 1); _exit(127); }
    int st = 0; struct rusage ru;
    wait4(pid, &st, 0, &ru);
    clock_gettime(CLOCK_MONOTONIC, &t1);
    double ms = (t1.tv_sec - t0.tv_sec) * 1000.0 + (t1.tv_nsec - t0.tv_nsec) / 1e6;
    int rc = WIFEXITED(st) ? WEXITSTATUS(st) : 128 + WTERMSIG(st);
    fprintf(stderr, "MEAS_MS=%.3f MEAS_RSS_KB=%ld MEAS_RC=%d\n", ms, ru.ru_maxrss, rc);
    return rc;
}
"""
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

with tempfile.TemporaryDirectory() as td:
    meas = None
    if shutil.which("gcc"):
        mc, mb = os.path.join(td, "meas.c"), os.path.join(td, "meas")
        open(mc, "w").write(MEAS_C)
        if subprocess.run(["gcc", "-O2", "-s", mc, "-o", mb]).returncode == 0:
            meas = mb
    big = os.path.join(td, "doc.md"); open(big, "wb").write((block * 4000).encode())
    small = os.path.join(td, "small.md"); open(small, "wb").write(b"# Hello **H0**\n")
    outf = os.path.join(td, "out.html")
    doc_mb = os.path.getsize(big) / (1024 * 1024)
    print(f"h0-md binary: {os.path.getsize(H0):,} B ({os.path.getsize(H0)/1024:.1f} KB) | Document: {doc_mb:.2f} MiB")

    def run_once(cmd):
        with open(outf, "wb") as fout:
            if meas:
                p = subprocess.run([meas] + cmd, stdout=fout, stderr=subprocess.PIPE, check=True)
                m = re.search(r"MEAS_MS=([0-9.]+)\s+MEAS_RSS_KB=(\d+)", p.stderr.decode())
                return float(m.group(1)), int(m.group(2))
            t0 = time.perf_counter()
            subprocess.run(cmd, stdout=fout, check=True)
            return (time.perf_counter() - t0) * 1000.0, 0

    def bench(cmd, runs=5):
        run_once(cmd)
        ts, rs = [], []
        for _ in range(runs):
            ms, rss = run_once(cmd)
            ts.append(ms); rs.append(rss)
        return statistics.median(ts), int(statistics.median(rs))

    targets = [("h0-md", [H0, big], [H0, small])]
    if shutil.which(CMARK) or os.path.isfile(CMARK):
        targets.append(("cmark", [CMARK, "--unsafe", big], [CMARK, "--unsafe", small]))
    for name, cb, cs in targets:
        med, rss = bench(cb, runs=5)
        cold, crss = bench(cs, runs=11)
        rs = f" | RSS {rss/1024:.2f} MB (cold {crss} KB)" if rss else ""
        print(f"  {name:10s} | 2.2 MiB = {med:7.1f} ms ({doc_mb/(med/1000):5.1f} MiB/s) | cold = {cold:5.2f} ms{rs}")
PY

#!/usr/bin/env bash
set -euo pipefail
BIN="${1:-./h0-md}"

python3 - "$BIN" <<'PY'
import subprocess, sys
H0 = sys.argv[1]
tests = [
    ("# Heading 1\n", "<h1>Heading 1</h1>\n"),
    ("Hello **bold** and *italic* and `code`.\n", "<p>Hello <strong>bold</strong> and <em>italic</em> and <code>code</code>.</p>\n"),
    ("- one\n- two\n- three\n", "<ul>\n<li>one</li>\n<li>two</li>\n<li>three</li>\n</ul>\n"),
    ("[H0](https://h0lang.com \"Project H0\")\n", "<p><a href=\"https://h0lang.com\" title=\"Project H0\">H0</a></p>\n"),
    ("```c\nint x = 1 < 2;\n```\n", "<pre><code class=\"language-c\">int x = 1 &lt; 2;\n</code></pre>\n"),
    ("> quote line\n", "<blockquote>\n<p>quote line</p>\n</blockquote>\n"),
    ("Entity: &copy; &amp; &#65;\n", "<p>Entity: © &amp; A</p>\n"),
    ("Ref [link][id]\n\n[id]: https://github.com/h0lang/h0\n", "<p>Ref <a href=\"https://github.com/h0lang/h0\">link</a></p>\n"),
]
for i, (md, exp) in enumerate(tests, 1):
    got = subprocess.check_output([H0], input=md.encode("utf-8")).decode("utf-8")
    assert got == exp, f"Case {i} mismatch:\n  got={got!r}\n  exp={exp!r}"
    print(f"  [PASS] CommonMark case {i}")
print(f"ALL {len(tests)}/{len(tests)} COMMONMARK TESTS PASSED!")
PY

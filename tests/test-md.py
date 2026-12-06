import os, shutil, subprocess, sys, tempfile
from pathlib import Path
argument = sys.argv[1]
H0 = str(Path(argument).resolve()) if os.path.dirname(argument) else argument
workspace = Path(__file__).resolve().parents[1] / "build"
workspace.mkdir(exist_ok=True)
for key in ("TEMP", "TMP"):
    os.environ[key] = str(workspace)

# The child probe exercises the runner's PATH contract from an unrelated cwd.
if sys.argv[2:] == ["--probe-stdin"]:
    result = subprocess.run([H0], input=b"# PATH lookup\n",
                            capture_output=True, timeout=15)
    assert (result.returncode, result.stdout, result.stderr) == (
        0, b"<h1>PATH lookup</h1>\n", b""
    ), result
    print("PATH lookup probe passed")
    raise SystemExit(0)

tests = [
    ("# Heading 1\n", "<h1>Heading 1</h1>\n"),
    ("\ufeff# Release notes\n\nBuild **verified**.\n", "<h1>Release notes</h1>\n<p>Build <strong>verified</strong>.</p>\n"),
    ("\ufeff", ""),
    ("A\ufeffB\n", "<p>A\ufeffB</p>\n"),
    ("Hello **bold** and *italic* and `code`.\n", "<p>Hello <strong>bold</strong> and <em>italic</em> and <code>code</code>.</p>\n"),
    ("- one\n- two\n- three\n", "<ul>\n<li>one</li>\n<li>two</li>\n<li>three</li>\n</ul>\n"),
    ("[H0](https://h0lang.com \"Project H0\")\n", "<p><a href=\"https://h0lang.com\" title=\"Project H0\">H0</a></p>\n"),
    ("```c\nint x = 1 < 2;\n```\n", "<pre><code class=\"language-c\">int x = 1 &lt; 2;\n</code></pre>\n"),
    ("> quote line\n", "<blockquote>\n<p>quote line</p>\n</blockquote>\n"),
    ("Entity: &copy; &amp; &#65;\n", "<p>Entity: © &amp; A</p>\n"),
    ("Ref [link][id]\n\n[id]: https://github.com/h0lang/h0\n", "<p>Ref <a href=\"https://github.com/h0lang/h0\">link</a></p>\n"),
]
with tempfile.TemporaryDirectory(prefix="md tests ", dir=workspace) as td:
    for i, (md, exp) in enumerate(tests, 1):
        got = subprocess.check_output([H0], input=md.encode("utf-8")).decode("utf-8")
        assert got == exp, f"stdin case {i} mismatch:\n  got={got!r}\n  exp={exp!r}"
        f = os.path.join(td, f"c{i}.md")
        open(f, "wb").write(md.encode("utf-8"))
        got_f = subprocess.check_output([H0, f]).decode("utf-8")
        assert got_f == exp, f"file arg case {i} mismatch:\n  got={got_f!r}\n  exp={exp!r}"
        print(f"  [PASS] CommonMark case {i} (stdin + file)")
    for name, adv in [
        ("deep-quote-2500", ("> " * 2500 + "ok\n").encode()),
        ("quad-brack-50k", ("[" * 50000 + "]\n").encode()),
        ("quad-comment-25k", ("<!-- " * 25000 + ">\n").encode()),
    ]:
        r = subprocess.run([H0], input=adv, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=2)
        assert r.returncode == 0, f"{name} failed rc={r.returncode}"
        print(f"  [PASS] adversarial {name}")
print(f"ALL {len(tests)}/{len(tests)} COMMONMARK TESTS PASSED (stdin & [FILE])!")

def check_input_capacity():
    cap = 64 * 1024 * 1024
    prefix = b"# Start\n\n"
    suffix = b"\n\n# End\n"
    expected = b"<h1>Start</h1>\n<h1>End</h1>\n"
    cases = 0
    with tempfile.TemporaryDirectory(prefix="md capacity ", dir=workspace) as folder:
        source = Path(folder) / "capacity.md"
        for length in (65535, 65536, 65537, 131072, cap - 1, cap, cap + 1):
            data = prefix + b" " * (length - len(prefix) - len(suffix)) + suffix
            assert len(data) == length
            source.write_bytes(data)
            for name, args, payload in (
                ("stdin", [], data),
                ("explicit stdin", ["-"], data),
                ("file", [str(source)], None),
            ):
                result = subprocess.run([H0, *args], input=payload,
                                        capture_output=True, timeout=30)
                want = (0, expected) if length <= cap else (2, b"")
                assert (result.returncode, result.stdout) == want, (
                    name, length, result.returncode, result.stdout, result.stderr
                )
                if length <= cap:
                    assert result.stderr == b"", (name, length, result.stderr)
                cases += 1
    print(f"ALL {cases} INPUT-CAPACITY CASES PASSED (stdin, explicit stdin, file)!")


check_input_capacity()


def check_path_lookup():
    resolved = shutil.which(H0)
    assert resolved is not None, H0
    executable = Path(resolved).resolve()
    env = os.environ.copy()
    env["PATH"] = str(executable.parent) + os.pathsep + env.get("PATH", "")
    with tempfile.TemporaryDirectory(prefix="md PATH lookup ", dir=workspace) as folder:
        result = subprocess.run(
            [sys.executable, "-B", str(Path(__file__).resolve()),
             executable.name, "--probe-stdin"],
            cwd=folder, env=env, capture_output=True, timeout=20,
        )
        assert result.returncode == 0 and result.stderr == b"", result
        assert result.stdout.decode().splitlines() == ["PATH lookup probe passed"], result
    print("BARE EXECUTABLE PATH LOOKUP FROM UNRELATED CWD PASSED!")


check_path_lookup()

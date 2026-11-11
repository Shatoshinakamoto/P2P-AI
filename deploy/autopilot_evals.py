"""deploy/autopilot_evals.py -- the Autopilot eval suite: small projects with failing tests (TEST ONLY).

Purpose: a fixed benchmark, after SWE-bench, so changes to the Autopilot engine and different models are compared on the
same tasks instead of on one run. deploy/smoke_autopilot.py picks one task by SMOKE_FIXTURE (default "calc") and writes
eval-result.json (task, passed, cycles, tokens, tool calls, escalations, seconds). The PC batch script runs every task.

Inputs / trust boundary: none at run time; the files below are fixed test data written by the project, uploaded to a
throw-away project on a test gateway. Nothing here is executed by the harness itself: the tests run in the sandbox.
Security: no secrets, no network, no shell. Each task names the only files the model should change.
Dependencies: standard library only (the tests use unittest).

Each task: goal (the owner's goal text), change (files the model is meant to edit), files (path -> content, bytes).
"""

EVALS = {
    # 1. One-line bug in one function (the original e2e task).
    "calc": {
        "goal": "Fix calc.py so that every unit test in test_calc.py passes. Change only calc.py.",
        "change": ["calc.py"],
        "files": {
            "calc.py": b"def add(a, b):\n    return a - b\n\n\ndef mul(a, b):\n    return a * b\n",
            "test_calc.py": (b"import unittest\nfrom calc import add, mul\n\n\nclass T(unittest.TestCase):\n"
                             b"    def test_add(self):\n        self.assertEqual(add(2, 3), 5)\n"
                             b"    def test_mul(self):\n        self.assertEqual(mul(2, 3), 6)\n"),
        },
    },
    # 2. Off-by-one in slicing, with an edge case (n = 0).
    "off_by_one": {
        "goal": "Fix last_n in seq.py so that every unit test in test_seq.py passes. Change only seq.py.",
        "change": ["seq.py"],
        "files": {
            "seq.py": (b'def last_n(items, n):\n    """Return the last n items of a list (an empty list when n is 0)."""\n'
                       b"    return items[-n - 1:]\n"),
            "test_seq.py": (b"import unittest\nfrom seq import last_n\n\n\nclass T(unittest.TestCase):\n"
                            b"    def test_two(self):\n        self.assertEqual(last_n([1, 2, 3, 4], 2), [3, 4])\n"
                            b"    def test_all(self):\n        self.assertEqual(last_n([1, 2], 2), [1, 2])\n"
                            b"    def test_zero(self):\n        self.assertEqual(last_n([1, 2, 3], 0), [])\n"),
        },
    },
    # 3. The failing test is on app.py but the bug is in the helper module it imports (localization).
    "two_files": {
        "goal": "Make every unit test in test_app.py pass. The bug is not necessarily in app.py.",
        "change": ["util.py"],
        "files": {
            "util.py": b"def clamp(x, low, high):\n    return max(low, min(x, low))\n",
            "app.py": (b"from util import clamp\n\n\ndef volume(level):\n"
                       b'    """Volume between 0 and 10."""\n    return clamp(level, 0, 10)\n'),
            "test_app.py": (b"import unittest\nfrom app import volume\n\n\nclass T(unittest.TestCase):\n"
                            b"    def test_middle(self):\n        self.assertEqual(volume(5), 5)\n"
                            b"    def test_low(self):\n        self.assertEqual(volume(-3), 0)\n"
                            b"    def test_high(self):\n        self.assertEqual(volume(42), 10)\n"),
        },
    },
    # 4. A missing feature: implement a stub from its tests.
    "slugify": {
        "goal": "Implement slugify in text.py so that every unit test in test_text.py passes. Change only text.py.",
        "change": ["text.py"],
        "files": {
            "text.py": (b'def slugify(title):\n    """Lower-case words joined by single hyphens; only a-z and 0-9 are kept."""\n'
                        b"    raise NotImplementedError\n"),
            "test_text.py": (b"import unittest\nfrom text import slugify\n\n\nclass T(unittest.TestCase):\n"
                             b"    def test_simple(self):\n        self.assertEqual(slugify('Hello World'), 'hello-world')\n"
                             b"    def test_punctuation(self):\n        self.assertEqual(slugify('Hi, there!'), 'hi-there')\n"
                             b"    def test_spaces(self):\n        self.assertEqual(slugify('  a   b  '), 'a-b')\n"
                             b"    def test_digits(self):\n        self.assertEqual(slugify('Top 10 Tips'), 'top-10-tips')\n"),
        },
    },
    # 5. Two independent bugs in one file: progress is partial first (tests the fewer-failures scoring).
    "two_bugs": {
        "goal": "Fix stats.py so that every unit test in test_stats.py passes. Change only stats.py.",
        "change": ["stats.py"],
        "files": {
            "stats.py": (b"def mean(xs):\n    return sum(xs) / (len(xs) + 1)\n\n\n"
                         b"def median(xs):\n    s = sorted(xs)\n    return s[len(s) // 2]\n"),
            "test_stats.py": (b"import unittest\nfrom stats import mean, median\n\n\nclass T(unittest.TestCase):\n"
                              b"    def test_mean(self):\n        self.assertEqual(mean([1, 2, 3, 4]), 2.5)\n"
                              b"    def test_median_odd(self):\n        self.assertEqual(median([3, 1, 2]), 2)\n"
                              b"    def test_median_even(self):\n        self.assertEqual(median([4, 1, 3, 2]), 2.5)\n"),
        },
    },
}

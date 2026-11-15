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
    # ---- Harder tasks (added after the 7B baseline solved all of the first five in 1-4 cycles). Each has a reference
    # "solution" (path -> content) that scripts/check_autopilot_evals.py uses; it is never uploaded.
    # 6. Three files, two bugs in two different files, one test file over both.
    "inventory": {
        "goal": "Make every unit test in test_shop.py pass. Do not change test_shop.py.",
        "change": ["store.py", "report.py"],
        "files": {
            "store.py": (b"class Store:\n    def __init__(self):\n        self.items = {}\n\n"
                         b"    def add(self, name, qty):\n        self.items[name] = self.items.get(name, 0) + qty\n\n"
                         b"    def remove(self, name, qty):\n"
                         b'        """Take qty of name out. ValueError when there is not enough. An item at 0 is deleted."""\n'
                         b"        if qty > self.items.get(name, 0):\n            raise ValueError('not enough ' + name)\n"
                         b"        self.items[name] -= qty\n"),
            "report.py": (b"def report(store):\n"
                          b'    """One line per item, sorted by name: \'name: qty\'. No trailing newline."""\n'
                          b"    return '\\n'.join(name + ': ' + str(qty) for name, qty in store.items.items())\n"),
            "test_shop.py": (b"import unittest\nfrom store import Store\nfrom report import report\n\n\n"
                             b"class T(unittest.TestCase):\n"
                             b"    def setUp(self):\n        self.s = Store()\n        self.s.add('pear', 2)\n        self.s.add('apple', 3)\n"
                             b"    def test_sorted(self):\n        self.assertEqual(report(self.s), 'apple: 3\\npear: 2')\n"
                             b"    def test_sold_out_is_gone(self):\n        self.s.remove('pear', 2)\n"
                             b"        self.assertEqual(report(self.s), 'apple: 3')\n"
                             b"    def test_partial(self):\n        self.s.remove('apple', 1)\n"
                             b"        self.assertEqual(self.s.items['apple'], 2)\n"
                             b"    def test_too_many(self):\n        with self.assertRaises(ValueError):\n"
                             b"            self.s.remove('apple', 9)\n"),
        },
        "solution": {
            "store.py": (b"class Store:\n    def __init__(self):\n        self.items = {}\n\n"
                         b"    def add(self, name, qty):\n        self.items[name] = self.items.get(name, 0) + qty\n\n"
                         b"    def remove(self, name, qty):\n"
                         b"        if qty > self.items.get(name, 0):\n            raise ValueError('not enough ' + name)\n"
                         b"        self.items[name] -= qty\n        if self.items[name] == 0:\n            del self.items[name]\n"),
            "report.py": (b"def report(store):\n"
                          b"    return '\\n'.join(name + ': ' + str(qty) for name, qty in sorted(store.items.items()))\n"),
        },
    },
    # 7. A class with state built from a stub: order of use matters (least recently used goes first).
    "lru_cache": {
        "goal": "Implement the LRU class in cache.py so that every unit test in test_cache.py passes. Change only cache.py.",
        "change": ["cache.py"],
        "files": {
            "cache.py": (b"class LRU:\n"
                         b'    """A cache of at most `capacity` keys. get returns None for a missing key. Both get and put make the key\n'
                         b'    the most recently used; when a new key does not fit, the least recently used key is dropped."""\n\n'
                         b"    def __init__(self, capacity):\n        raise NotImplementedError\n\n"
                         b"    def get(self, key):\n        raise NotImplementedError\n\n"
                         b"    def put(self, key, value):\n        raise NotImplementedError\n"),
            "test_cache.py": (b"import unittest\nfrom cache import LRU\n\n\nclass T(unittest.TestCase):\n"
                              b"    def test_get_put(self):\n        c = LRU(2)\n        c.put('a', 1)\n"
                              b"        self.assertEqual(c.get('a'), 1)\n        self.assertIsNone(c.get('b'))\n"
                              b"    def test_evicts_oldest(self):\n        c = LRU(2)\n        c.put('a', 1)\n        c.put('b', 2)\n"
                              b"        c.put('c', 3)\n        self.assertIsNone(c.get('a'))\n        self.assertEqual(c.get('c'), 3)\n"
                              b"    def test_get_refreshes(self):\n        c = LRU(2)\n        c.put('a', 1)\n        c.put('b', 2)\n"
                              b"        c.get('a')\n        c.put('c', 3)\n        self.assertEqual(c.get('a'), 1)\n"
                              b"        self.assertIsNone(c.get('b'))\n"
                              b"    def test_update_keeps_size(self):\n        c = LRU(2)\n        c.put('a', 1)\n        c.put('b', 2)\n"
                              b"        c.put('a', 9)\n        c.put('c', 3)\n        self.assertEqual(c.get('a'), 9)\n"
                              b"        self.assertIsNone(c.get('b'))\n"),
        },
        "solution": {
            "cache.py": (b"from collections import OrderedDict\n\n\nclass LRU:\n"
                         b"    def __init__(self, capacity):\n        self.capacity = capacity\n        self.data = OrderedDict()\n\n"
                         b"    def get(self, key):\n        if key not in self.data:\n            return None\n"
                         b"        self.data.move_to_end(key)\n        return self.data[key]\n\n"
                         b"    def put(self, key, value):\n        self.data[key] = value\n        self.data.move_to_end(key)\n"
                         b"        if len(self.data) > self.capacity:\n            self.data.popitem(last=False)\n"),
        },
    },
    # 8. A small parser: the obvious one-line fix does not work, it needs a state (inside quotes or not).
    "csv_line": {
        "goal": "Fix split_line in parse.py so that every unit test in test_parse.py passes. Change only parse.py and do not import the csv module.",
        "change": ["parse.py"],
        "files": {
            "parse.py": (b"def split_line(line):\n"
                         b'    """Split one CSV line into fields. A field may be wrapped in double quotes: then commas inside belong to\n'
                         b'    the field, two double quotes in a row mean one double quote, and the wrapping quotes are removed."""\n'
                         b"    return line.split(',')\n"),
            "test_parse.py": (b"import unittest\nfrom parse import split_line\n\n\nclass T(unittest.TestCase):\n"
                              b"    def test_plain(self):\n        self.assertEqual(split_line('a,b,c'), ['a', 'b', 'c'])\n"
                              b"    def test_empty_fields(self):\n        self.assertEqual(split_line('a,,c,'), ['a', '', 'c', ''])\n"
                              b"    def test_quoted_comma(self):\n"
                              b"        self.assertEqual(split_line('1,\"Smith, Ann\",x'), ['1', 'Smith, Ann', 'x'])\n"
                              b"    def test_escaped_quote(self):\n"
                              b"        self.assertEqual(split_line('\"say \"\"hi\"\"\",2'), ['say \"hi\"', '2'])\n"),
        },
        "solution": {
            "parse.py": (b"def split_line(line):\n    out, cur, quoted, i = [], '', False, 0\n"
                         b"    while i < len(line):\n        ch = line[i]\n"
                         b"        if quoted:\n            if ch == '\"' and line[i + 1:i + 2] == '\"':\n"
                         b"                cur += '\"'\n                i += 1\n"
                         b"            elif ch == '\"':\n                quoted = False\n"
                         b"            else:\n                cur += ch\n"
                         b"        elif ch == '\"':\n            quoted = True\n"
                         b"        elif ch == ',':\n            out.append(cur)\n            cur = ''\n"
                         b"        else:\n            cur += ch\n        i += 1\n"
                         b"    out.append(cur)\n    return out\n"),
        },
    },
    # 9. Three bugs in one short function (unsorted input, touching ranges, a range inside another).
    "intervals": {
        "goal": "Fix merge in ranges.py so that every unit test in test_ranges.py passes. Change only ranges.py.",
        "change": ["ranges.py"],
        "files": {
            "ranges.py": (b"def merge(intervals):\n"
                          b'    """Merge overlapping or touching [start, end] intervals. The result is sorted by start; the input list\n'
                          b'    may be in any order."""\n'
                          b"    out = []\n    for s, e in intervals:\n"
                          b"        if out and s < out[-1][1]:\n            out[-1][1] = e\n"
                          b"        else:\n            out.append([s, e])\n    return out\n"),
            "test_ranges.py": (b"import unittest\nfrom ranges import merge\n\n\nclass T(unittest.TestCase):\n"
                               b"    def test_empty(self):\n        self.assertEqual(merge([]), [])\n"
                               b"    def test_overlap(self):\n        self.assertEqual(merge([[1, 4], [3, 6]]), [[1, 6]])\n"
                               b"    def test_touching(self):\n        self.assertEqual(merge([[1, 2], [2, 3]]), [[1, 3]])\n"
                               b"    def test_unsorted(self):\n"
                               b"        self.assertEqual(merge([[8, 9], [1, 3], [2, 5]]), [[1, 5], [8, 9]])\n"
                               b"    def test_inside(self):\n        self.assertEqual(merge([[1, 10], [2, 3]]), [[1, 10]])\n"),
        },
        "solution": {
            "ranges.py": (b"def merge(intervals):\n    out = []\n    for s, e in sorted(intervals):\n"
                          b"        if out and s <= out[-1][1]:\n            out[-1][1] = max(out[-1][1], e)\n"
                          b"        else:\n            out.append([s, e])\n    return out\n"),
        },
    },
    # 10. A regression trap: the quick fix for one test (copy the top level) leaves the nested tests failing.
    "config_merge": {
        "goal": "Fix merge in config.py so that every unit test in test_config.py passes. Change only config.py.",
        "change": ["config.py"],
        "files": {
            "config.py": (b"def merge(base, override):\n"
                          b'    """Return a NEW dict: override on top of base. Where both hold a dict under the same key, those are\n'
                          b'    merged the same way. Neither input is changed, at any depth."""\n'
                          b"    base.update(override)\n    return base\n"),
            "test_config.py": (b"import unittest\nfrom config import merge\n\n\nclass T(unittest.TestCase):\n"
                               b"    def test_flat(self):\n        self.assertEqual(merge({'a': 1, 'b': 2}, {'b': 3}), {'a': 1, 'b': 3})\n"
                               b"    def test_nested_keeps_siblings(self):\n"
                               b"        got = merge({'db': {'host': 'x', 'port': 1}}, {'db': {'port': 2}})\n"
                               b"        self.assertEqual(got, {'db': {'host': 'x', 'port': 2}})\n"
                               b"    def test_inputs_unchanged(self):\n        base = {'db': {'port': 1}, 'n': 1}\n"
                               b"        over = {'db': {'port': 2}}\n        merge(base, over)\n"
                               b"        self.assertEqual(base, {'db': {'port': 1}, 'n': 1})\n"
                               b"        self.assertEqual(over, {'db': {'port': 2}})\n"
                               b"    def test_result_is_separate(self):\n        base = {'db': {'port': 1}}\n"
                               b"        got = merge(base, {})\n        got['db']['port'] = 5\n"
                               b"        self.assertEqual(base['db']['port'], 1)\n"
                               b"    def test_value_replaces_dict(self):\n"
                               b"        self.assertEqual(merge({'db': {'port': 1}}, {'db': None}), {'db': None})\n"),
        },
        "solution": {
            "config.py": (b"import copy\n\n\ndef merge(base, override):\n    out = copy.deepcopy(base)\n"
                          b"    for k, v in override.items():\n"
                          b"        if isinstance(v, dict) and isinstance(out.get(k), dict):\n            out[k] = merge(out[k], v)\n"
                          b"        else:\n            out[k] = copy.deepcopy(v)\n    return out\n"),
        },
    },
}

# Eval tiers (user request 2026-11-15: shorter runs, same model). A batch script runs the tasks of one tier in this order.
#   quick    -- about 45 minutes on the PC's CPU (7B): one sanity task and the two that flipped between rounds 5 to 8,
#               so an engine change shows up quickly. Use with SMOKE_MAX_CYCLES=3 and SMOKE_AP_TIMEOUT_S=1200.
#   standard -- all ten tasks once, the comparison set of rounds 4 to 6 (about 4 to 5 hours on CPU, 6 cycles, 3600 s).
# The three tasks no round has fixed more than once (csv_line, config_merge, slugify) are left out of quick on purpose:
# they cost the most time and have given no signal at 7B.
TIERS = {
    "quick": ["calc", "two_files", "inventory"],
    "standard": list(EVALS),
}

#!/usr/bin/env python3
"""License policy: the reference rules behind license-aware routing (docs/brainstorm/14, ADR-056).

Purpose: P2P-AI sends a user's prompt to whichever node serves the requested model. Model weights come under very
different licenses: Apache-2.0 and MIT, community licenses with a use policy (Llama, Gemma), and research-only or
non-production licenses (Qwen Research, Mistral MNPL, CC-BY-NC). This script is the executable specification of
how the network should decide which models a request may reach. It has four parts:
  1. model license facts: one bit mask of restrictions per catalog model, with the source it was read from;
  2. a project policy: the project's own license (an SPDX expression), how the work is used (commercial, training
     on outputs, strict-open), and the license groups the user ticked (the "checkbox" multi-select);
  3. the compatibility rule: a model is allowed if and only if (restrictions & forbidden) == 0 and its group is
     ticked; a multi-stage job (tiered drafts, summaries, embeddings) is allowed only if every stage is;
  4. project license detection: SPDX headers, package manifests and LICENSE text (phrase rules plus the
     Sorensen-Dice word-set score that licensee/GitHub use, threshold 98 %).
The Go gateway port (proposed in ADR-056) must give the same answers; `matrix` is its golden table.

Commands (print plain text or Markdown; nothing is written unless --out is given):
  models      the model license table (restriction bits, group, source, verified flag)
  matrix      presets x models: which models each project policy may use, and why the others are refused
  detect DIR  detect the project license in DIR (top-level files only; see the security notes)
  separation  pairwise Dice scores between license templates in --templates DIR (choosealicense.com _licenses)
  capacity    how much of the network a policy can use, and what that does to queueing delay (M/M/1)
  report      everything above as one Markdown page (docs/brainstorm/license-matrix.md is generated with it)
  facts       the gateway's licence facts file (JSON, GATEWAY_MODEL_LICENCES_FILE; deploy/model-licenses.json is
              generated with it). Licences the Go registry has no id for are left out, so they stay unknown.

THIS IS NOT LEGAL ADVICE. The facts table records what the license texts say, with links; the gateway enforces
the policy a user or operator chose and records which license produced each answer. Operators must review the
catalog entries for their own network.

Inputs / trust boundaries:
  - command-line arguments (operator, trusted but validated; CWE-20);
  - for `detect`: files in the given directory. They are untrusted text. Only regular top-level files with fixed
    names are read (no recursion, symlinks refused: CWE-59, CWE-22), each at most 256 KiB (CWE-400), and parsing
    uses string operations and two anchored, linear regular expressions (no backtracking blow-up, CWE-1333). The
    file content never leaves the machine; only the SPDX id is printed (data minimisation, NIST PT-2/PT-3).
  - for `separation`: license template files under --templates, read with the same limits.
Security: no network, no subprocess, no eval, standard library only (NIST SI-10, CM-7; SSDF PW.4).
Dependencies: Python 3.9+ standard library.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import stat
import sys
from dataclasses import dataclass, field

# --------------------------------------------------------------------------------------------------------------
# 1. Restriction bits. Each is one obligation or limit found in a model license text. A request's policy turns
#    into a "forbidden" mask; the check is a single AND, so it costs O(1) per model (and per stage).
# --------------------------------------------------------------------------------------------------------------

NC = 1 << 0  # non-commercial / research / evaluation only
NO_HOST = 1 << 1  # may not be supplied as a hosted or managed service, even free of charge (MNPL 3.2)
HOST_IS_DIST = 1 << 2  # serving over an API counts as distribution: the terms must be passed on (Gemma ToU 1.1(b))
AUP = 1 << 3  # an acceptable / prohibited use policy is incorporated by reference
ATTRIB = 1 << 4  # a notice such as "Built with Llama" when distributing the model or a product containing it
NAMING = 1 << 5  # outputs used to train a distributed model oblige a name or notice (Llama 1.b.i, Qwen 4.b)
DISTILL = 1 << 6  # a model trained on outputs is itself a "Model Derivative" under the license (Gemma 1.1(e))
MAU = 1 << 7  # a cap on monthly active users above which a separate license is needed (Llama: 700 M)
GEO = 1 << 8  # a geographic carve-out (Llama 3.2 multimodal: EU-domiciled licensees)
FIELD = 1 << 9  # use-based restrictions written into the license itself (OpenRAIL-M attachment A)
UNKNOWN = 1 << 10  # no reviewed license entry: treated as the most restrictive (fail closed, CWE-636)

BITS = {
    "NC": NC, "NO_HOST": NO_HOST, "HOST_IS_DIST": HOST_IS_DIST, "AUP": AUP, "ATTRIB": ATTRIB, "NAMING": NAMING,
    "DISTILL": DISTILL, "MAU": MAU, "GEO": GEO, "FIELD": FIELD, "UNKNOWN": UNKNOWN,
}

# Bits that only oblige the user (a notice, a name) and never block a request on their own. They are reported
# back to the client so it can comply ("license receipts"), but no policy option forbids them.
OBLIGATION_ONLY = ATTRIB | NAMING

# The checkbox groups a user sees. Every model belongs to exactly one.
GROUPS = ("permissive", "copyleft", "open-weights-policy", "non-commercial", "unknown")
GROUP_LABELS = {
    "permissive": "Permissive (Apache-2.0, MIT, BSD)",
    "copyleft": "Copyleft (GPL, MPL family)",
    "open-weights-policy": "Open weights with a use policy (Llama, Gemma 1-3, OpenRAIL)",
    "non-commercial": "Research / non-commercial only (Qwen Research, MNPL, CC-BY-NC)",
    "unknown": "Unknown or unreviewed",
}


def bit_names(mask: int) -> str:
    """Names of the bits in mask, in declaration order, or '-' when none."""
    out = [n for n, b in BITS.items() if mask & b]
    return ",".join(out) if out else "-"


@dataclass(frozen=True)
class ModelLicense:
    """One catalog model's license facts. `license` is an SPDX id or a LicenseRef-* for non-SPDX licenses."""

    model: str
    license: str
    group: str
    bits: int
    source: str  # where the license was read (model card front matter, license text)
    verified: bool  # True when the text was read in Pass 10; False = family rule, re-check before relying on it
    training_data: str = "unknown"  # "permissive-filtered" when the card says so (verbatim-recall risk, §6)


_LLAMA = AUP | ATTRIB | NAMING | MAU
_GEMMA = AUP | HOST_IS_DIST | DISTILL | ATTRIB
_HF = "https://huggingface.co/"

# The models this repository names most often (grep counts in docs/brainstorm/14 §2) plus three examples of the
# stricter classes. Bits come from the license texts linked in `source`.
MODELS: tuple[ModelLicense, ...] = (
    ModelLicense("llama3.2:1b", "LicenseRef-llama-3.2-community", "open-weights-policy", _LLAMA,
                 "github.com/meta-llama/llama-models models/llama3_2/LICENSE (1.b.i, 1.b.iv, 2)", True),
    ModelLicense("llama3.2:3b", "LicenseRef-llama-3.2-community", "open-weights-policy", _LLAMA,
                 "same text as llama3.2:1b", True),
    ModelLicense("llama3.2-vision:11b", "LicenseRef-llama-3.2-community", "open-weights-policy", _LLAMA | GEO,
                 "llama-models models/llama3_2/USE_POLICY.md (multimodal, EU)", True),
    ModelLicense("llama3.1:8b", "LicenseRef-llama-3.1-community", "open-weights-policy", _LLAMA,
                 "Llama 3.1 community license (same clauses as 3.2; not re-read in Pass 10)", False),
    ModelLicense("qwen2.5:0.5b", "Apache-2.0", "permissive", 0, _HF + "Qwen/Qwen2.5-0.5B-Instruct (front matter)", True),
    ModelLicense("qwen2.5:3b", "LicenseRef-qwen-research", "non-commercial", NC | ATTRIB | NAMING,
                 _HF + "Qwen/Qwen2.5-3B-Instruct LICENSE (2.a, 3.c, 4.b)", True),
    ModelLicense("qwen2.5-coder:3b", "LicenseRef-qwen-research", "non-commercial", NC | ATTRIB | NAMING,
                 _HF + "Qwen/Qwen2.5-Coder-3B-Instruct (front matter: qwen-research)", True),
    ModelLicense("qwen2.5:7b", "Apache-2.0", "permissive", 0, _HF + "Qwen/Qwen2.5-7B-Instruct (front matter)", True),
    ModelLicense("qwen2.5:14b", "Apache-2.0", "permissive", 0, _HF + "Qwen/Qwen2.5-14B-Instruct (front matter)", True),
    ModelLicense("qwen2.5:32b", "Apache-2.0", "permissive", 0, "Qwen2.5 family rule (not re-read in Pass 10)", False),
    ModelLicense("qwen2.5:72b", "LicenseRef-qwen", "open-weights-policy", MAU | NAMING,
                 _HF + "Qwen/Qwen2.5-72B-Instruct (license_name: qwen; clauses not re-read)", False),
    ModelLicense("qwen3:30b", "Apache-2.0", "permissive", 0, "Qwen3 family (Qwen3-8B front matter read)", False),
    ModelLicense("gemma3:12b", "LicenseRef-gemma-terms", "open-weights-policy", _GEMMA,
                 "gemma.ai/resources/terms (1.1(b), 1.1(e), 3.1, 3.2)", True),
    ModelLicense("gemma4:31b", "Apache-2.0", "permissive", 0, "gemma.ai/resources/terms: Gemma 4 is Apache-2.0", True),
    ModelLicense("phi4:14b", "MIT", "permissive", 0, _HF + "microsoft/phi-4 (front matter)", True),
    ModelLicense("mistral:7b", "Apache-2.0", "permissive", 0, "Mistral 7B v0.3 (not re-read in Pass 10)", False),
    ModelLicense("deepseek-coder-v2:16b", "LicenseRef-deepseek-license", "open-weights-policy", AUP | FIELD,
                 _HF + "deepseek-ai/DeepSeek-Coder-V2-Lite-Instruct (license_name only)", False),
    ModelLicense("starcoder2:15b", "LicenseRef-bigcode-openrail-m", "open-weights-policy", AUP | FIELD,
                 _HF + "bigcode/starcoder2-15b (front matter, License section)", True, "permissive-filtered"),
    ModelLicense("codestral:22b", "LicenseRef-mnpl-0.1", "non-commercial", NC | NO_HOST,
                 "mistral.ai/licenses/MNPL-0.1.md (3.2)", True),
    ModelLicense("nomic-embed-text", "Apache-2.0", "permissive", 0, "nomic-embed-text-v1.5 (not re-read in Pass 10)", False),
    ModelLicense("jina-embeddings-v3", "CC-BY-NC-4.0", "non-commercial", NC,
                 _HF + "jinaai/jina-embeddings-v3 (front matter)", True),
)


def model_entry(name: str) -> ModelLicense:
    """The facts for name, or an UNKNOWN entry (fail closed: an unreviewed model is never assumed permissive)."""
    for m in MODELS:
        if m.model == name:
            return m
    return ModelLicense(name, "NOASSERTION", "unknown", UNKNOWN, "no reviewed catalog entry", False)


# --------------------------------------------------------------------------------------------------------------
# 2. Project licenses (choosealicense.com rules) and SPDX expressions.
# --------------------------------------------------------------------------------------------------------------

# conditions per project license, from choosealicense.com _licenses/*.txt front matter (tags in _data/rules.yml).
# "proprietary" stands for "no license file": all rights reserved (choosealicense.com/no-permission/).
PROJECT_LICENSES: dict[str, frozenset[str]] = {
    "MIT": frozenset({"include-copyright"}),
    "MIT-0": frozenset(),
    "Apache-2.0": frozenset({"include-copyright", "document-changes"}),
    "BSD-2-Clause": frozenset({"include-copyright"}),
    "BSD-3-Clause": frozenset({"include-copyright"}),
    "ISC": frozenset({"include-copyright"}),
    "0BSD": frozenset(),
    "Unlicense": frozenset(),
    "CC0-1.0": frozenset(),
    "BSL-1.0": frozenset({"include-copyright--source"}),
    "MPL-2.0": frozenset({"disclose-source", "include-copyright", "same-license--file"}),
    "LGPL-3.0": frozenset({"disclose-source", "include-copyright", "same-license--library", "document-changes"}),
    "GPL-2.0": frozenset({"include-copyright", "document-changes", "disclose-source", "same-license"}),
    "GPL-3.0": frozenset({"include-copyright", "document-changes", "disclose-source", "same-license"}),
    "AGPL-3.0": frozenset({"include-copyright", "document-changes", "disclose-source", "network-use-disclose",
                           "same-license"}),
    "CC-BY-4.0": frozenset({"include-copyright", "document-changes"}),
    "CC-BY-SA-4.0": frozenset({"include-copyright", "document-changes", "same-license"}),
    "proprietary": frozenset(),
}
# SPDX "-only" / "-or-later" suffixes map onto the base id for the rules above.
_SUFFIXES = ("-only", "-or-later", "+")
_ID_RE = re.compile(r"\A[A-Za-z0-9][A-Za-z0-9.\-+]{0,63}\Z")  # anchored, linear (CWE-1333)


def base_id(spdx: str) -> str:
    """GPL-3.0-or-later -> GPL-3.0; unknown ids are returned unchanged."""
    for s in _SUFFIXES:
        if spdx.endswith(s) and spdx[: -len(s)] in PROJECT_LICENSES:
            return spdx[: -len(s)]
    return spdx


class SPDXError(ValueError):
    """An SPDX expression this parser refuses (bad token, too long, unbalanced)."""


def parse_spdx(expr: str):
    """Parse an SPDX license expression into ("id", x) / ("and"|"or", left, right).

    Grammar (SPDX spec annex D, without WITH exceptions, which do not change the rules here and are dropped):
      expr := term ("OR" term)* ; term := atom ("AND" atom)* ; atom := id ["WITH" id] | "(" expr ")"
    SECURITY: at most 256 characters and 32 tokens, so recursion depth is bounded (CWE-674, CWE-400).
    """
    if len(expr) > 256:
        raise SPDXError("expression too long")
    toks = expr.replace("(", " ( ").replace(")", " ) ").split()
    if not toks or len(toks) > 32:
        raise SPDXError("empty or too many tokens")
    pos = 0

    def peek():
        return toks[pos] if pos < len(toks) else None

    def take():
        nonlocal pos
        pos += 1
        return toks[pos - 1]

    def atom():
        t = peek()
        if t == "(":
            take()
            node = disj()
            if take() != ")":
                raise SPDXError("missing )")
            return node
        if t is None or t in ("AND", "OR", "WITH", ")") or not _ID_RE.match(t):
            raise SPDXError("bad license id")
        take()
        if peek() == "WITH":
            take()
            if peek() is None or not _ID_RE.match(peek()):
                raise SPDXError("bad exception id")
            take()
        return ("id", base_id(t))

    def conj():
        node = atom()
        while peek() == "AND":
            take()
            node = ("and", node, atom())
        return node

    def disj():
        node = conj()
        while peek() == "OR":
            take()
            node = ("or", node, conj())
        return node

    try:
        tree = disj()
    except IndexError as e:  # take() past the end of an unbalanced expression
        raise SPDXError("unbalanced expression") from e
    if pos != len(toks):
        raise SPDXError("trailing tokens")
    return tree


@dataclass
class Policy:
    """A project's license policy: what the gateway enforces for its requests."""

    project: str = "proprietary"  # SPDX expression of the project's own license
    commercial: bool = True  # fail closed: assume commercial use unless the user says otherwise
    train_on_outputs: bool = False  # outputs will train or distill a model that is distributed
    strict_open: bool = False  # only weights without use restrictions (no AUP, no field-of-use, no MAU, no GEO)
    accept: frozenset = field(default_factory=lambda: frozenset(GROUPS) - {"unknown"})
    suggest_strict: bool = False  # show the "weights without use restrictions" suggestion (copyleft projects)

    def forbidden(self) -> int:
        """The restriction bits this policy refuses. NO_HOST is always refused on the shared network: a node
        serving strangers is a hosted service, whatever the requester wants (serving-side rule, §4)."""
        f = NO_HOST | UNKNOWN
        if self.commercial:
            f |= NC
        if self.train_on_outputs:
            f |= DISTILL
        if self.strict_open:
            f |= AUP | FIELD | MAU | GEO | HOST_IS_DIST
        if "unknown" in self.accept:
            f &= ~UNKNOWN
        return f


def _defaults_for_id(spdx: str) -> tuple[bool, bool]:
    """(commercial, suggest_strict) defaults for one project license id.

    - commercial is always the default (fail closed): every OSI license lets anyone use the project commercially,
      and a proprietary project usually is commercial. The user unticks it for research or hobby work.
    - suggest_strict is True for a same-license (copyleft) project. It is only a SUGGESTION shown next to the
      checkboxes, never a default: no reviewed model license claims rights in outputs, so a use policy is not a
      conflict with the GPL; and switching it on halves the usable models in the reference table (§4 of the
      generated matrix), which would slow every request. The user can tick it.
    """
    conds = PROJECT_LICENSES.get(spdx)
    if conds is None:
        return True, False
    return True, any(c == "same-license" or c == "same-license--file" for c in conds)


def policy_for_project(expr: str) -> Policy:
    """Default policy from a project's SPDX expression.

    AND: the project must satisfy both licenses, so the stricter default wins (OR of the booleans).
    OR: the recipient may pick either license, so the looser default wins (AND of the booleans).
    """
    def walk(node) -> tuple[bool, bool]:
        if node[0] == "id":
            return _defaults_for_id(node[1])
        a, b = walk(node[1]), walk(node[2])
        if node[0] == "and":
            return a[0] or b[0], a[1] or b[1]
        return a[0] and b[0], a[1] and b[1]

    commercial, strict = walk(parse_spdx(expr))
    accept = frozenset(GROUPS) - {"unknown"}
    if commercial:
        accept -= {"non-commercial"}
    return Policy(project=expr, commercial=commercial, strict_open=False, accept=accept, suggest_strict=strict)


@dataclass(frozen=True)
class Verdict:
    model: str
    allowed: bool
    reasons: tuple[str, ...]  # why it is refused (empty when allowed)
    obligations: str  # notice / naming bits the client must honour when allowed


def check(policy: Policy, model: str) -> Verdict:
    """The routing rule: allowed iff the model's group is ticked and (bits & forbidden) == 0."""
    m = model_entry(model)
    reasons = []
    if m.group not in policy.accept:
        reasons.append(f"group {m.group} not ticked")
    clash = m.bits & policy.forbidden() & ~OBLIGATION_ONLY
    if clash:
        reasons.append("restricts " + bit_names(clash))
    return Verdict(model, not reasons, tuple(reasons), bit_names(m.bits & OBLIGATION_ONLY))


def check_job(policy: Policy, stages: list[str]) -> Verdict:
    """A job with several model stages (tiered draft, final, summary, embedding) is allowed only if every stage
    is. The job's obligations are the union over its stages (the join in the restriction lattice)."""
    reasons, obl = [], 0
    for s in stages:
        v = check(policy, s)
        reasons += [f"{s}: {r}" for r in v.reasons]
        obl |= model_entry(s).bits & OBLIGATION_ONLY
    return Verdict("+".join(stages), not reasons, tuple(reasons), bit_names(obl))


PRESETS: tuple[tuple[str, Policy], ...] = (
    ("MIT, commercial (default)", policy_for_project("MIT")),
    ("Apache-2.0, commercial", policy_for_project("Apache-2.0")),
    ("GPL-3.0-or-later (default; strict-open suggested)", policy_for_project("GPL-3.0-or-later")),
    ("GPL-3.0, user ticked strict-open", Policy("GPL-3.0", True, False, True,
                                               frozenset({"permissive", "copyleft"}))),
    ("No license (all rights reserved)", policy_for_project("proprietary")),
    ("Research, non-commercial", Policy("MIT", False, False, False, frozenset(GROUPS) - {"unknown"})),
    ("MIT, training a model on outputs", Policy("MIT", True, True, False,
                                                frozenset(GROUPS) - {"unknown", "non-commercial"})),
    ("MIT OR GPL-3.0 (dual)", policy_for_project("MIT OR GPL-3.0")),
)


# --------------------------------------------------------------------------------------------------------------
# 3. Project license detection.
# --------------------------------------------------------------------------------------------------------------

MAX_FILE = 256 * 1024
LICENSE_FILES = ("LICENSE", "LICENSE.md", "LICENSE.txt", "LICENCE", "LICENCE.md", "COPYING", "COPYING.md",
                 "UNLICENSE")
MANIFESTS = ("package.json", "Cargo.toml", "pyproject.toml")
_SPDX_HDR = re.compile(r"SPDX-License-Identifier:[ \t]*([A-Za-z0-9.\-+ ()]{1,128})")  # linear, bounded

# Phrase rules: a distinctive sentence per license, matched on normalised text. Order matters (AGPL/LGPL before GPL,
# BSD-3 before BSD-2). A phrase hit alone is "probable"; a Dice score >= 98 against a template confirms it.
PHRASES: tuple[tuple[str, tuple[str, ...]], ...] = (
    ("AGPL-3.0", ("gnu affero general public license", "version 3")),
    ("LGPL-3.0", ("gnu lesser general public license", "version 3")),
    ("GPL-3.0", ("gnu general public license", "version 3, 29 june 2007")),
    ("GPL-2.0", ("gnu general public license", "version 2, june 1991")),
    ("MPL-2.0", ("mozilla public license version 2.0",)),
    ("Apache-2.0", ("apache license", "version 2.0, january 2004")),
    ("Unlicense", ("this is free and unencumbered software released into the public domain",)),
    ("MIT", ("permission is hereby granted, free of charge, to any person obtaining a copy",)),
    ("ISC", ("permission to use, copy, modify, and/or distribute this software for any purpose",)),
    ("BSD-3-Clause", ("redistribution and use in source and binary forms", "neither the name of")),
    ("BSD-2-Clause", ("redistribution and use in source and binary forms",)),
    ("CC0-1.0", ("cc0 1.0 universal",)),
)


def _read_bounded(path: str) -> str | None:
    """Read a regular, non-symlink file of at most MAX_FILE bytes as UTF-8 (errors replaced); else None.
    SECURITY: lstat first and refuse links and special files (CWE-59, CWE-22); bounded read (CWE-400)."""
    try:
        st = os.lstat(path)
    except OSError:
        return None
    if not stat.S_ISREG(st.st_mode) or st.st_size > MAX_FILE:
        return None
    with open(path, "rb") as f:
        return f.read(MAX_FILE).decode("utf-8", "replace")


def normalise(text: str) -> str:
    """Lowercase, drop YAML front matter (choosealicense templates), unify quotes and collapse whitespace."""
    if text.startswith("---\n"):
        end = text.find("\n---", 4)
        if end != -1:
            text = text[end + 4:]
    text = text.lower().replace("\u2019", "'").replace("\u201c", '"').replace("\u201d", '"')
    return " ".join(text.split())


_FIELDS = frozenset({"year", "fullname", "yyyy", "copyright", "c"})


def word_list(text: str) -> list[str]:
    """Alphanumeric runs of the normalised text, in order, template fields removed (linear scan, no regex)."""
    t = normalise(text)
    out, cur = [], []
    for ch in t:
        if ch.isalnum() or ch == "'":
            cur.append(ch)
        elif cur:
            out.append("".join(cur))
            cur = []
    if cur:
        out.append("".join(cur))
    return [w for w in out if w not in _FIELDS]


def words(text: str) -> frozenset[str]:
    """The word set licensee compares (order-free)."""
    return frozenset(word_list(text))


def bigrams(text: str) -> frozenset[str]:
    """Consecutive word pairs (order-sensitive; licensee added these against word-scrambling, its issue #602).
    They also separate licenses whose word SETS are nearly equal (CC-BY vs CC-BY-SA, AFL vs OSL: §5)."""
    ws = word_list(text)
    return frozenset(a + " " + b for a, b in zip(ws, ws[1:]))


@dataclass(frozen=True)
class Template:
    words: frozenset
    bigrams: frozenset


def dice(a: frozenset[str], b: frozenset[str]) -> float:
    """Sorensen-Dice coefficient in percent: 200 * |A n B| / (|A| + |B|) (licensee similarity, without its
    length penalty). 100 means identical word sets."""
    if not a and not b:
        return 0.0
    return 200.0 * len(a & b) / (len(a) + len(b))


THRESHOLD = 98.0  # licensee's CONFIDENCE_THRESHOLD
MARGIN = 2.0  # the winner must beat the runner-up by this much, else the text is ambiguous (ask the user)


def score(text: str, t: Template) -> float:
    """Detection score: the LOWER of word-set Dice and bigram Dice, so both the vocabulary and the word order
    must match. The project's own preamble (a copyright line, a title) lowers both a little."""
    return min(dice(words(text), t.words), dice(bigrams(text), t.bigrams))


def classify_text(text: str, templates: dict[str, Template] | None = None) -> tuple[str, str]:
    """(spdx id or "", how). Phrase rules first; with templates, the best score >= THRESHOLD and at least MARGIN
    above the runner-up confirms or names it. Fail closed: anything else is "" plus the reason."""
    norm = normalise(text)
    phrase = next((sid for sid, needles in PHRASES if all(n in norm for n in needles)), "")
    if not templates:
        return phrase, "phrase" if phrase else "no match"
    ranked = sorted(((score(text, t), k) for k, t in templates.items()), reverse=True)
    (s1, k1), (s2, k2) = ranked[0], ranked[1] if len(ranked) > 1 else (0.0, "")
    if s1 >= THRESHOLD and s1 - s2 >= MARGIN:
        return k1, f"score {s1:.1f}, runner-up {k2} {s2:.1f}"
    if s1 >= THRESHOLD:
        return "", f"ambiguous: {k1} {s1:.1f} vs {k2} {s2:.1f}"
    if phrase:
        return phrase, f"phrase (best score {k1} {s1:.1f} < {THRESHOLD:.0f})"
    return "", f"no match (best {k1} {s1:.1f})"


def load_templates(directory: str) -> dict[str, Template]:
    """choosealicense.com _licenses/*.txt -> {SPDX id: Template}. Front matter gives the id."""
    out = {}
    for name in sorted(os.listdir(directory))[:200]:
        if not name.endswith(".txt"):
            continue
        txt = _read_bounded(os.path.join(directory, name))
        if not txt:
            continue
        sid = next((ln.split(":", 1)[1].strip() for ln in txt.splitlines()[:12] if ln.startswith("spdx-id:")), name[:-4])
        out[sid] = Template(words(txt), bigrams(txt))
    return out


def detect(directory: str, templates: dict[str, Template] | None = None) -> list[tuple[str, str, str]]:
    """Every license signal in directory: [(source file, spdx expression, how)]. Manifest and SPDX header
    declarations are taken as written (the author's own statement); LICENSE text is classified."""
    found = []
    for name in MANIFESTS:
        txt = _read_bounded(os.path.join(directory, name))
        if not txt:
            continue
        val = ""
        if name == "package.json":
            try:
                lic = json.loads(txt).get("license", "")
                val = lic if isinstance(lic, str) else ""
            except (ValueError, AttributeError):
                val = ""
        else:  # TOML: a top-level or [package]/[project] `license = "..."` line (string form only)
            for ln in txt.splitlines():
                s = ln.strip()
                if s.startswith("license") and "=" in s and '"' in s:
                    key = s.split("=", 1)[0].strip()
                    if key == "license":
                        val = s.split('"')[1] if s.count('"') >= 2 else ""
                        break
        if val:
            try:
                parse_spdx(val)
                found.append((name, val, "declared"))
            except SPDXError:
                found.append((name, "NOASSERTION", "declared but not a valid SPDX expression"))
    for name in LICENSE_FILES:
        txt = _read_bounded(os.path.join(directory, name))
        if not txt:
            continue
        m = _SPDX_HDR.search(txt[:4096])
        if m:
            found.append((name, m.group(1).strip(), "SPDX-License-Identifier"))
            continue
        sid, how = classify_text(txt, templates)
        found.append((name, sid or "NOASSERTION", how))
    return found


def decide(found: list[tuple[str, str, str]]) -> tuple[str, str]:
    """One project license from the signals. Agreement -> that id. Disagreement or nothing -> ask the user
    (never guess: an unknown project gets the fail-closed proprietary policy until confirmed)."""
    ids = {f[1] for f in found if f[1] != "NOASSERTION"}
    if len(ids) == 1:
        return ids.pop(), "detected"
    if not ids:
        return "proprietary", "no license found: treated as all rights reserved; ask the user"
    return "proprietary", "conflicting signals " + ", ".join(sorted(ids)) + ": ask the user"


def separation(templates: dict[str, Template], top: int = 10) -> list[tuple[float, float, str, str]]:
    """The `top` most similar template pairs: (word-set Dice, bigram Dice, a, b), sorted by word-set Dice.
    A 98 % threshold separates two licenses only if their score (the lower of the two) is below it."""
    keys = sorted(templates)
    pairs = [(dice(templates[a].words, templates[b].words), dice(templates[a].bigrams, templates[b].bigrams), a, b)
             for i, a in enumerate(keys) for b in keys[i + 1:]]
    pairs.sort(reverse=True)
    return pairs[:top]


# --------------------------------------------------------------------------------------------------------------
# 4. Capacity: what a narrower policy does to waiting time.
# --------------------------------------------------------------------------------------------------------------

def admissible_share(policy: Policy, weights: dict[str, float] | None = None) -> float:
    """Share of serving capacity a policy may use. weights = capacity per model (default: equal)."""
    w = weights or {m.model: 1.0 for m in MODELS}
    tot = sum(w.values())
    ok = sum(v for k, v in w.items() if check(policy, k).allowed)
    return ok / tot if tot else 0.0


def mm1_wait_factor(rho: float, share: float) -> float:
    """M/M/1 mean wait in units of service time, W/S = rho' / (1 - rho') with rho' = rho / share: the same load
    squeezed onto a fraction `share` of the capacity. Returns inf when rho' >= 1 (the pool is unstable, so the
    gateway must refuse with a 503 instead of queueing)."""
    if share <= 0:
        return float("inf")
    r = rho / share
    return float("inf") if r >= 1 else r / (1 - r)


# --------------------------------------------------------------------------------------------------------------
# Output
# --------------------------------------------------------------------------------------------------------------

def md_models() -> str:
    rows = ["| Model | License | Group | Restriction bits | Verified | Source |", "|---|---|---|---|---|---|"]
    for m in MODELS:
        rows.append(f"| `{m.model}` | {m.license} | {m.group} | {bit_names(m.bits)} | {'yes' if m.verified else 'family rule'} | {m.source} |")
    return "\n".join(rows)


def md_matrix() -> str:
    head = "| Policy | Forbidden bits | Groups ticked | Allowed | Refused (reason) |"
    rows = [head, "|---|---|---|---|---|"]
    for name, p in PRESETS:
        vs = [check(p, m.model) for m in MODELS]
        ok = ", ".join(f"`{v.model}`" for v in vs if v.allowed)
        no = "; ".join(f"`{v.model}` ({' / '.join(v.reasons)})" for v in vs if not v.allowed)
        groups = ", ".join(g for g in GROUPS if g in p.accept)
        rows.append(f"| {name} | {bit_names(p.forbidden())} | {groups} | {sum(v.allowed for v in vs)}/{len(vs)}: {ok} | {no or '-'} |")
    return "\n".join(rows)


def md_jobs() -> str:
    p = policy_for_project("MIT")
    jobs = [["qwen2.5:3b", "qwen2.5:7b"], ["qwen2.5:0.5b", "qwen2.5:7b"], ["llama3.2:1b", "llama3.1:8b"],
            ["qwen2.5:7b", "jina-embeddings-v3"], ["qwen2.5:7b", "nomic-embed-text"]]
    rows = ["| Stages (MIT, commercial) | Allowed | Reasons | Obligations to pass on |", "|---|---|---|---|"]
    for j in jobs:
        v = check_job(p, j)
        rows.append(f"| {' → '.join(j)} | {'yes' if v.allowed else 'no'} | {'; '.join(v.reasons) or '-'} | {v.obligations} |")
    return "\n".join(rows)


def md_capacity() -> str:
    rows = ["| Policy | Admissible share (equal weights) | Wait / service at ρ 0.5 | at ρ 0.7 |", "|---|---|---|---|"]
    base = (mm1_wait_factor(0.5, 1.0), mm1_wait_factor(0.7, 1.0))
    rows.append(f"| No filter | 100 % | {base[0]:.2f} | {base[1]:.2f} |")
    for name, p in PRESETS:
        s = admissible_share(p)
        a, b = mm1_wait_factor(0.5, s), mm1_wait_factor(0.7, s)
        fmt = lambda x: "unstable (503)" if x == float("inf") else f"{x:.2f}"
        rows.append(f"| {name} | {s * 100:.0f} % | {fmt(a)} | {fmt(b)} |")
    return "\n".join(rows)


def self_test(templates: dict[str, Template], directory: str) -> tuple[int, int, list[str]]:
    """Classify every template text against the whole set: (correct, total, ambiguous ids). Shows how many
    licenses auto-detection names on its own and which ones it hands back to the user."""
    ok, amb, n = 0, [], 0
    for name in sorted(os.listdir(directory))[:200]:
        txt = _read_bounded(os.path.join(directory, name)) if name.endswith(".txt") else None
        if not txt:
            continue
        sid = next((ln.split(":", 1)[1].strip() for ln in txt.splitlines()[:12] if ln.startswith("spdx-id:")), "")
        got, _ = classify_text(txt, templates)
        n += 1
        ok += got == sid
        if not got:
            amb.append(sid)
    return ok, n, amb


def md_separation(templates: dict[str, Template]) -> str:
    rows = ["| Word-set Dice % | Bigram Dice % | License A | License B | Separated at 98 + margin? |", "|---|---|---|---|---|"]
    for w, b, x, y in separation(templates):
        # A text identical to one template scores 100 there and min(w, b) on the other, so the margin rule
        # separates the pair iff min(w, b) <= 100 - MARGIN; otherwise detection says "ambiguous, ask the user".
        ok = "yes" if min(w, b) <= 100 - MARGIN else "no: ambiguous, ask the user"
        rows.append(f"| {w:.1f} | {b:.1f} | {x} | {y} | {ok} |")
    return "\n".join(rows)


def report(templates: dict[str, Template] | None, repo: str | None, templates_dir: str = "") -> str:
    parts = [
        "# License matrix (generated)",
        "",
        "<!-- Generated by `python3 scripts/license_policy.py report --out docs/brainstorm/license-matrix.md"
        " [--templates <choosealicense.com>/_licenses] [--repo .]`. Do not edit by hand. Not legal advice. -->",
        "",
        "Golden tables for license-aware routing ([page 20](20-license-aware-routing.md), ADR-056). The Go port must",
        "give the same verdicts. Bits are defined in `scripts/license_policy.py`.",
        "",
        "## 1. Model license facts", "", md_models(), "",
        "## 2. Presets × models", "", md_matrix(), "",
        "## 3. Multi-stage jobs (every stage must pass)", "", md_jobs(), "",
        "## 4. Capacity a policy can use (M/M/1, equal capacity per model)", "", md_capacity(), "",
    ]
    if templates:
        ok, n, amb = self_test(templates, templates_dir)
        parts += [f"## 5. Detection margin: most similar of {len(templates)} choosealicense.com templates",
                  "", md_separation(templates), "",
                  f"Self-test (each template classified against all {n}): **{ok}/{n} named correctly**, "
                  f"{len(amb)} handed back to the user as ambiguous ({', '.join(amb) or 'none'}), 0 named wrongly"
                  if ok + len(amb) == n else f"Self-test: {ok}/{n} correct, ambiguous {amb} (SOME WRONG: check rules)", ""]
    if repo:
        found = detect(repo, templates)
        sid, why = decide(found)
        parts += ["## 6. This repository, detected", "",
                  "| File | SPDX | How |", "|---|---|---|"] + [f"| `{f}` | {s} | {h} |" for f, s, h in found] + [
                  "", f"Decision: **{sid}** ({why}).", ""]
    return "\n".join(parts)


# SPDX / LicenseRef ids of MODELS -> Go licence registry ids (P2P-AI-Gateways/Go/internal/licence). A licence with
# no registry id is left out of the facts file, so the gateway treats the model as unknown (fail closed).
REGISTRY_IDS: dict[str, str] = {
    "Apache-2.0": "apache-2.0",
    "MIT": "mit",
    "CC-BY-NC-4.0": "cc-by-nc-4.0",
    "LicenseRef-llama-3.2-community": "llama3.2",
    "LicenseRef-llama-3.1-community": "llama3.1",
    "LicenseRef-qwen-research": "qwen-research",
    "LicenseRef-qwen": "qwen",
    "LicenseRef-gemma-terms": "gemma",
    "LicenseRef-deepseek-license": "deepseek",
    "LicenseRef-mnpl-0.1": "mnpl-0.1",
}


def facts_json() -> str:
    """The gateway licence facts document (ADR-056) for MODELS, with each entry's source and verified flag.

    Security: only fixed table data is written (no input). The gateway uses verified entries only, unless the
    operator sets GATEWAY_MODEL_LICENCES_UNVERIFIED=on, so a family rule never silently becomes a fact.
    """
    models = {}
    for m in MODELS:
        rid = REGISTRY_IDS.get(m.license)
        if rid is None:
            continue
        models[m.model] = {"licence": rid, "source": m.source, "verified": m.verified}
    doc = {
        "_comment": "Generated by python3 scripts/license_policy.py facts --out deploy/model-licenses.json. "
                    "Not legal advice: review the entries for your network (docs/configuration/model-licenses.md).",
        "version": 1,
        "models": dict(sorted(models.items())),
    }
    return json.dumps(doc, indent=2, ensure_ascii=True)


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("command", choices=["models", "matrix", "detect", "separation", "capacity", "report", "facts"])
    ap.add_argument("dir", nargs="?", help="project directory for detect")
    ap.add_argument("--templates", help="choosealicense.com _licenses directory (optional for detect/report)")
    ap.add_argument("--repo", help="also detect this directory's license in report")
    ap.add_argument("--out", help="write the output to this file instead of stdout")
    a = ap.parse_args(argv)
    templates = load_templates(a.templates) if a.templates else None
    if a.command == "models":
        out = md_models()
    elif a.command == "matrix":
        out = md_matrix() + "\n\n" + md_jobs()
    elif a.command == "capacity":
        out = md_capacity()
    elif a.command == "facts":
        out = facts_json()
    elif a.command == "separation":
        if not templates:
            ap.error("separation needs --templates")
        ok, n, amb = self_test(templates, a.templates)
        out = md_separation(templates) + f"\n\nself-test: {ok}/{n} correct, ambiguous: {', '.join(amb) or 'none'}"
    elif a.command == "detect":
        if not a.dir or not os.path.isdir(a.dir):
            ap.error("detect needs a directory")
        found = detect(a.dir, templates)
        sid, why = decide(found)
        out = "\n".join(f"{f}: {s} ({h})" for f, s, h in found) + f"\n=> {sid} ({why})"
    else:
        out = report(templates, a.repo, a.templates or "")
    if a.out:
        with open(a.out, "w", encoding="utf-8") as f:
            f.write(out + "\n")
    else:
        print(out)
    return 0


if __name__ == "__main__":
    sys.exit(main())

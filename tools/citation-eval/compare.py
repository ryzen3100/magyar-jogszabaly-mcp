#!/usr/bin/env python3
"""Compare the validate_citation answers of two server builds on real citations.

Usage: python3 tools/citation-eval/compare.py [--db path] [--laws n] old-binary new-binary

Cites a random sample of laws, decrees, resolutions, instructions and their
annexes, each with a provision that exists and with an invented one, and titles
that mention "§" or "cikk". Points and articles are also cited as "§", which is
wrong, and so is a range ("4–6. §", stored as "s46") cited as "46. §".
--laws 2000 cites all such titles.
Prints a table of the answers, and the first cases of each kind where the new
build is wrong. Takes about a minute. Exits with 1 if the new build is wrong
where the old one was right.
"""
import argparse
import collections
import json
import os
import random
import re
import sqlite3
import subprocess
import sys
import threading

MAX_LENGTH = 512  # longer citations are refused by the server
POINT = "section = title AND section NOT GLOB '*[^0-9]*'"
ARTICLE = "title LIKE '%. cikk' AND section NOT GLOB '*[^0-9]*'"


def sample_cases(db, laws):
    """Yield (kind, citation, document id, provision_ref or None if invalid)."""
    con = sqlite3.connect(f"file:{db}?mode=ro", uri=True)
    rng = random.Random(7)

    def one(doc, where):
        rows = con.execute(
            f"SELECT section, provision_ref FROM legal_provisions WHERE document_id = ? AND {where}", (doc,)
        ).fetchall()
        return rng.choice(rows) if rows else None

    def cite(kind, prefix, doc, provision, mark):
        yield kind, f"{prefix} {provision[0].removesuffix(mark)}{mark}", doc, provision[1]
        yield kind + "-invented", f"{prefix} 98765{mark}", doc, None

    docs = con.execute("SELECT id, title FROM legal_documents").fetchall()
    acts = [(i, t, m[0]) for i, t in docs
            if i.endswith("-00-00") and (m := re.match(r"\d{4}\. évi [IVXLCDM]+\. törvény(cikk)?", t))]
    decrees = [(i, t, m[0]) for i, t in docs
               if (m := re.match(r"\d+/\d{4}\. \([^)]*\) Korm\. rendelet", t))]
    # Few documents have annexes, and few resolutions sections, so only those
    # that do are drawn.
    has_section, has_annex = ({doc for doc, in con.execute(
        f"SELECT DISTINCT document_id FROM legal_provisions WHERE {where}")}
        for where in ("title LIKE '%§'", "section LIKE '%. melléklet'"))
    for kind, group, n, annexed in (("act", acts, laws, laws // 4), ("decree", decrees, laws // 6, laws // 15)):
        for doc, title, ref in rng.sample(group, min(n, len(group))):
            section = one(doc, "title LIKE '%§' AND section NOT GLOB '*[^0-9:/A-Z]*'")
            if section:
                yield from cite(f"{kind}-ref", ref, doc, section, ". §")
                yield from cite(f"{kind}-title", title, doc, section, ". §")
                yield from cite(f"{kind}-id", doc, doc, section, ". §")
        group = [d for d in group if d[0] in has_annex]
        for doc, title, ref in rng.sample(group, min(annexed, len(group))):
            annex = one(doc, "section LIKE '%. melléklet'")
            yield from cite(f"{kind}-annex", ref, doc, annex, ". melléklet")
            yield from cite(f"{kind}-annex-id", doc, doc, annex, ". melléklet")
    naming = [(doc, title) for doc, title in docs if "§" in title or "cikk" in title]
    for doc, title in rng.sample(naming, min(laws * 2 // 3, len(naming))):
        yield "title", title, doc, ""

    for kind, word in (("resolution", "határozat"), ("instruction", "utasítás")):
        found = [(i, t, m[0]) for i, t in docs
                 if (m := re.match(rf"\d+/\d{{4}}\. \([^)]*\) (?:[^\s\d]+ ){{1,3}}?{word}\b", t))]
        shared = collections.Counter(ref for _, _, ref in found)  # these find none
        for name, having, where, mark in (
                (kind, has_section, "title LIKE '%§' AND section NOT GLOB '*[^0-9:/A-Z]*'", ". §"),
                (f"{kind}-annex", has_annex, "section LIKE '%. melléklet'", ". melléklet")):
            group = [d for d in found if d[0] in having and shared[d[2]] == 1]
            for doc, title, ref in rng.sample(group, min(laws // 15, len(group))):
                if provision := one(doc, where):
                    for form, prefix in (("ref", ref), ("title", title), ("id", doc)):
                        yield from cite(f"{name}-{form}", prefix, doc, provision, mark)

    # Points and articles are not cited as "§". Where a document has both a §
    # and an article with a number, the section of the article is "3. cikk".
    has_point, has_article = ({doc for doc, in con.execute(
        f"SELECT DISTINCT document_id FROM legal_provisions WHERE {where}")}
        for where in (POINT, ARTICLE))
    for name, pattern, having, where in (
            ("resolution-point", r"\d+/\d{4}\. \([^)]*\) (?:[^\s\d]+ ){1,3}?határozat\b", has_point, POINT),
            ("instruction-point", r"\d+/\d{4}\. \([^)]*\) (?:[^\s\d]+ ){1,3}?utasítás\b", has_point, POINT),
            ("act-article", r"\d{4}\. évi [IVXLCDM]+\. törvény(?:cikk)?\b", has_article, ARTICLE),
            ("decree-article", r"\d+/\d{4}\. \([^)]*\) Korm\. rendelet\b", has_article, ARTICLE)):
        found = [(i, t, m[0]) for i, t in docs if (m := re.match(pattern, t))]
        shared = collections.Counter(ref for _, _, ref in found)
        group = [d for d in found if d[0] in having and shared[d[2]] == 1]
        for doc, title, ref in rng.sample(group, min(laws // 15, len(group))):
            section, stored = one(doc, where)
            for form, prefix in (("ref", ref), ("title", title), ("id", doc)):
                yield f"{name}-{form}-as-§", f"{prefix} {section}. §", doc, None
            yield f"{name}-stored", f"{doc} {stored}", doc, stored
            if where == ARTICLE:
                yield f"{name}-cikk", f"{ref} {section}. cikk", doc, stored

    # A range is found by its reference, not by the digits of it.
    titles = dict(docs)
    ranges = con.execute(
        "SELECT document_id, provision_ref FROM legal_provisions WHERE section GLOB '*[-–—]*'").fetchall()
    for doc, stored in rng.sample(ranges, min(laws // 4, len(ranges))):
        if stored[1:].isdigit():
            for form, prefix in (("title", titles[doc]), ("id", doc)):
                yield f"range-{form}-as-§", f"{prefix} {stored[1:]}. §", doc, None
            yield "range-number", f"{doc} {stored[1:]}", doc, None
        yield "range-stored", f"{doc} {stored}", doc, stored


def ask(binary, db, cases):
    # Collecting garbage less often makes the servers about 15% faster.
    env = {**os.environ, "HUNGARIAN_LAW_DB_PATH": db, "GOGC": "400"}
    server = subprocess.Popen([binary], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                              stderr=subprocess.DEVNULL, text=True, env=env)

    def send(message):
        server.stdin.write(json.dumps({"jsonrpc": "2.0", **message}) + "\n")
        server.stdin.flush()

    def call(message):
        send({"id": 1, **message})
        return json.loads(server.stdout.readline())["result"]

    call({"method": "initialize", "params": {
        "protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "compare", "version": "1"}}})
    send({"method": "notifications/initialized"})
    answers = []
    for _, citation, _, _ in cases:
        result = call({"method": "tools/call", "params": {
            "name": "validate_citation", "arguments": {"citation": citation}}})
        answers.append(json.loads(result["content"][0]["text"])["results"])
    server.kill()
    return answers


def verdict(answer, doc, ref):
    if ref is None:
        return "right" if not answer["valid"] else "WRONG"
    found = (answer.get("document_id"), answer.get("provision_ref", ""))
    return "right" if answer["valid"] and found == (doc, ref) else "WRONG"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("old")
    parser.add_argument("new")
    parser.add_argument("--db", default="data/database.db")
    parser.add_argument("--laws", type=int, default=600)
    parser.add_argument("-j", type=int, default=10, help="servers for each build")
    args = parser.parse_args()

    cases = [c for c in sample_cases(args.db, args.laws) if len(c[1]) <= MAX_LENGTH]
    random.Random(7).shuffle(cases)  # so that every server gets as many slow ones
    answers = {}
    threads = [threading.Thread(target=lambda b=b, j=j: answers.__setitem__((b, j), ask(b, args.db, cases[j::args.j])))
               for b in {args.old, args.new} for j in range(args.j)]
    for t in threads:
        t.start()
    for t in threads:
        t.join()

    table, shown, worse = collections.Counter(), collections.Counter(), 0
    for j in range(args.j):
        for (kind, citation, doc, ref), old, new in zip(cases[j::args.j], answers[args.old, j], answers[args.new, j], strict=True):
            before, after = verdict(old, doc, ref), verdict(new, doc, ref)
            table[kind, before, after] += 1
            worse += before == "right" and after == "WRONG"
            if after == "WRONG" and shown[kind] < 3:
                shown[kind] += 1
                print(f"{kind}: {citation[:120]!r} means {doc} {ref}, new answer: {new['valid']} "
                      f"{new.get('document_id')} {new.get('provision_ref')}")
    print(f"\n{'kind':35}{'old':8}{'new':8}{'count':>6}")
    for (kind, before, after), n in sorted(table.items()):
        print(f"{kind:35}{before:8}{after:8}{n:6}")
    print(f"{worse} answers got worse")
    return 1 if worse else 0


if __name__ == "__main__":
    sys.exit(main())

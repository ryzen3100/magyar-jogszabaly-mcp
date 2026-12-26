#!/usr/bin/env python3
"""Check question files for search-eval against the database.

Usage: python3 tools/search-eval/check_questions.py [--db path] file.json...

Each question needs "q", "doc", "sec" and "quote": words copied from the section
that answer the question. "also" may list other sections of the same law that
answer it as well. Exits with 1 if any question fails.
"""
import argparse
import collections
import json
import re
import sqlite3
import sys


def words(text):
    return set(re.findall(r"\w{4,}", text.lower()))


def squash(text):
    return " ".join(text.split())


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--db", default="data/database.db")
    parser.add_argument("files", nargs="+")
    args = parser.parse_args()
    db = sqlite3.connect(f"file:{args.db}?mode=ro", uri=True)

    def content(doc, sec):
        rows = db.execute("SELECT content FROM legal_provisions WHERE document_id = ? AND section = ?", (doc, sec))
        return squash(" ".join(r[0] for r in rows))

    seen, failed = [], 0
    for path in args.files:
        with open(path, encoding="utf-8") as f:
            questions = json.load(f)
        docs = collections.Counter()
        for i, item in enumerate(questions, 1):
            q, doc, sec = item["q"], item["doc"], item["sec"]
            problems = []
            law = db.execute("SELECT status FROM legal_documents WHERE id = ?", (doc,)).fetchone()
            text = content(doc, sec)
            if not law:
                problems.append(f"no such law: {doc}")
            elif law[0] in ("repealed", "not_yet_in_force"):
                problems.append(f"law is {law[0]}")
            elif not text:
                problems.append(f"no section {sec} in {doc}")
            elif len(squash(item.get("quote", ""))) < 15:
                problems.append("quote is missing or under 15 characters")
            elif squash(item["quote"]) not in text:
                problems.append("quote is not in the section")
            problems += [f"no section {s} in {doc} (also)" for s in item.get("also", []) if law and not content(doc, s)]
            mine = words(q)
            for other_path, other_i, other_q, other_key in seen:
                theirs = words(other_q)
                shared = len(mine & theirs) / max(len(mine | theirs), 1)
                if shared >= 0.6 or (other_key == (doc, sec) and shared >= 0.4):
                    problems.append(f"nearly the same as {other_path} #{other_i}: {other_q}")
            seen.append((path, i, q, (doc, sec)))
            docs[doc] += 1
            if problems:
                failed += 1
                print(f"{path} #{i} {q}\n    " + "\n    ".join(problems))
        print(f"{path}: {len(questions)} questions, {len(docs)} laws, most from one law: {docs.most_common(3)}")
    print(f"{failed} failed")
    sys.exit(bool(failed))


if __name__ == "__main__":
    main()

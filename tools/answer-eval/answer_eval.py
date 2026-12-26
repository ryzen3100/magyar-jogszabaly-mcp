#!/usr/bin/env python3
"""Measure whole answers: an AI client answers questions with this MCP server.

Counts the searches per question and checks the law and section the client
cites in the end against the question file and the database. It runs the
`claude` CLI, so it uses your Claude account and sends the questions there.

  go build -o /path/to/server ./cmd/hungarian-law-mcp
  python3 tools/answer-eval/answer_eval.py --server /path/to/server \
      -n 12 tools/search-eval/questions.json tools/search-eval/unseen.json

Results vary between runs; compare totals over the same questions only.
"""

import argparse
import collections
import concurrent.futures
import json
import os
import re
import sqlite3
import subprocess
import tempfile

PROMPT = """Válaszolj a kérdésre a magyar jogszabályok alapján, a law eszközeivel.
A válasz legyen rövid. Az utolsó sor a legfontosabb forrás legyen, pontosan így:
FORRÁS: <document_id> | <section>

Kérdés: """

SEARCH_TOOLS = {"search_legislation", "build_legal_stance"}


def ask(question, args, workdir):
    config = {"mcpServers": {"law": {
        "command": os.path.abspath(args.server),
        "env": {"HUNGARIAN_LAW_DB_PATH": os.path.abspath(args.db)},
    }}}
    command = [
        "claude", "-p", PROMPT + question["q"], "--model", args.model,
        "--tools", "", "--allowedTools", "mcp__law",
        "--mcp-config", json.dumps(config), "--strict-mcp-config",
        "--setting-sources", "", "--no-session-persistence",
        "--output-format", "stream-json", "--verbose",
    ]
    result = {"q": question["q"], "tools": collections.Counter(), "queries": [], "cited": None, "error": None}
    try:
        run = subprocess.run(command, cwd=workdir, stdin=subprocess.DEVNULL,
                             capture_output=True, text=True, timeout=args.timeout)
    except subprocess.TimeoutExpired:
        result["error"] = "timeout"
        return result
    answer = ""
    for line in run.stdout.splitlines():
        try:
            event = json.loads(line)
        except ValueError:
            continue
        if event.get("type") == "assistant":
            for block in event["message"]["content"]:
                if block.get("type") == "tool_use":
                    name = block["name"].removeprefix("mcp__law__")
                    result["tools"][name] += 1
                    if name in SEARCH_TOOLS:
                        result["queries"].append(block["input"].get("query", ""))
        elif event.get("type") == "result":
            answer = event.get("result") or ""
            if event.get("is_error"):
                result["error"] = answer[:200] or event.get("subtype")
    cited = re.findall(r"FORRÁS:\W*([\w-]+)\W*\|\s*(.+)", answer)
    if cited:
        result["cited"] = (cited[-1][0], section(cited[-1][1]))
    elif not result["error"]:
        result["error"] = (run.stderr or "no FORRÁS line").strip()[:200]
    return result


def section(text):
    """'117. § (1)' -> '117', '25/J' -> '25/J', 's6:48' -> '6:48'"""
    text = text.strip("`* \t")
    match = re.match(r"(?:§\s*)?s?(\d+(?::\d+)?(?:/[A-Za-z])?)(\. cikk)?", text)
    return match[1].upper() + (match[2] or "") if match else text


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("files", nargs="+")
    parser.add_argument("--server", required=True, help="server binary")
    parser.add_argument("--db", default="data/database.db")
    parser.add_argument("--model", default="haiku")
    parser.add_argument("-n", type=int, default=12, help="how many questions, spread evenly; 0 for all")
    parser.add_argument("-j", type=int, default=3, help="clients at the same time")
    parser.add_argument("--timeout", type=int, default=300, help="seconds per question")
    args = parser.parse_args()

    questions = [q for path in args.files for q in json.load(open(path))]
    if 0 < args.n < len(questions):
        questions = [questions[i * len(questions) // args.n] for i in range(args.n)]
    with tempfile.TemporaryDirectory() as workdir, \
            concurrent.futures.ThreadPoolExecutor(args.j) as pool:
        results = list(pool.map(lambda q: ask(q, args, workdir), questions))

    db = sqlite3.connect(f"file:{os.path.abspath(args.db)}?mode=ro", uri=True)
    totals = collections.Counter()
    for question, r in zip(questions, results):
        searches = sum(r["tools"][t] for t in SEARCH_TOOLS)
        print(f"\n{r['q']}\n  searches {searches}, all calls {sum(r['tools'].values())}: {' / '.join(r['queries'])}")
        if r["error"]:
            totals["failed"] += 1
            print(f"  FAILED: {r['error']}")
            continue
        doc, sec = r["cited"]
        exists = db.execute("SELECT 1 FROM legal_provisions WHERE document_id = ? AND upper(section) = upper(?)",
                            (doc, sec)).fetchone()
        law, right = doc == question["doc"], (doc, sec) == (question["doc"], question["sec"])
        totals["answered"] += 1
        totals["searches"] += searches
        totals["calls"] += sum(r["tools"].values())
        totals["max"] = max(totals["max"], searches)
        totals["law"] += law
        totals["section"] += right
        totals["exists"] += bool(exists)
        print(f"  cited {doc} {sec}: "
              f"{'as expected' if right else 'expected ' + question['doc'] + ' ' + question['sec']}"
              f"{'' if exists else ', NOT IN DATABASE'}")
    n = totals["answered"]
    print(f"\nmodel {args.model}, answered {n}, failed {totals['failed']}")
    if n:
        print(f"searches per question {totals['searches'] / n:.1f} (max {totals['max']}), calls {totals['calls'] / n:.1f}")
        print(f"expected law {totals['law']}/{n}, expected section {totals['section']}/{n}, "
              f"citation exists {totals['exists']}/{n}")


if __name__ == "__main__":
    main()

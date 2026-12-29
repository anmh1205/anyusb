#!/usr/bin/env python3
"""Plan, brief and check AnyUSB refactor assignments. Python 3.10+, stdlib only.

Read-only: validate, list, wave, brief ID, report ID, check WAVE.
Integrator: start WAVE, commit ID "Imperative subject", done WAVE.
Only commit writes Git. No fetch, push, reset, merge, checkout or branch creation.
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
BRANCH = "feature/refactor-device"
STATE = ROOT.parent / "reports"
PROGRESS = STATE / "progress.json"


def require(ok, msg):
    if not ok:
        raise ValueError(msg)


def sections(path):
    raw = path.read_text(encoding="utf-8")
    parts = re.split(r"(?m)^## ([A-Z]\d+) · ", raw)
    for i in range(1, len(parts), 2):
        yield parts[i], re.split(r"(?m)^# ", parts[i+1])[0].strip()


def covers(p, f):
    return f.startswith(p[:-2]) if p.endswith("/**") else p == f


def load():
    specs, cards, waves = {}, {}, {}
    for file in ("03-hop-dong.md", "08-khuon.md"):
        for k, s in sections(HERE / file):
            require(k not in specs, "duplicate section "+k)
            specs[k] = s
    for source in sorted((HERE / "jobs").glob("dot-*.md")):
        for k, s in sections(source):
            require(k not in cards, "duplicate "+k)
            d = {"text": s, "title": s.splitlines()[0]}
            for field in ("WAVE", "SAU", "SUA", "HD"):
                hits = re.findall("^"+field+r": (.+)$", s, re.M)
                require(len(hits) == 1, f"{k} invalid {field}")
                d[field] = hits[0].split()
            require(len(d["WAVE"]) == 1, k+" wave")
            for p in d["SUA"]:
                require(re.fullmatch(r"[A-Za-z0-9._/-]+(?:/\*\*)?", p)
                        and not p.startswith("/") and not set(p.split("/")) & {"", ".", "..", ".git"}
                        and not p.startswith("docs/refactor/jobs/") and p != "docs/refactor/job.py",
                        f"{k} invalid scope {p}")
            require(all(h in specs for h in d["HD"]), k+" unknown contract")
            cards[k] = d
            waves.setdefault(d["WAVE"][0], []).append(k)
    prev = "-"
    for w, group in waves.items():
        require(2 <= len(group) <= 21 and group[-1].startswith("G")
                and not any(i.startswith("G") for i in group[:-1]), w+" invalid gate/width")
        require(cards[group[-1]]["SAU"] == group[:-1], w+" missing prerequisite")
        held = []
        for k in group[:-1]:
            require(cards[k]["SAU"] == [prev], k+" wrong dependency")
            for p in cards[k]["SUA"]:
                a = p.casefold()
                for owner, b in held:
                    require(not (covers(a, b) or covers(b, a)), f"{w} overlap {owner} {k} {p}")
                held.append((k, a))
        prev = group[-1]
    require(waves and prev == "G699", "missing final gate")
    return specs, cards, waves


def git(*args):
    return subprocess.check_output(["git", "-C", str(ROOT), "--literal-pathspecs", *args],
                                   stderr=subprocess.STDOUT)


def rev():
    return git("rev-parse", "HEAD").decode().strip()


def changed(*args):
    return set(os.fsdecode(x) for x in git(*args).split(b"\0") if x)


def pending():
    return changed("diff", "--no-renames", "--name-only", "-z", "HEAD") | changed(
        "ls-files", "-z", "--others", "--exclude-standard")


def guard():
    require(Path(os.fsdecode(git("rev-parse", "--show-toplevel")).strip()).resolve() == ROOT,
            "not at the planned repository root")
    require(git("branch", "--show-current").decode().strip() == BRANCH, "wrong branch")
    require(not git("diff", "--cached", "--name-only"), "staged changes require manual review")
    for f in ("MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-apply", "rebase-merge"):
        path = Path(os.fsdecode(git("rev-parse", "--git-path", f)).strip())
        require(not (ROOT / path).exists(), "Git operation in progress")


def save(state):
    STATE.mkdir(parents=True, exist_ok=True)
    temp = PROGRESS.with_suffix(".tmp")
    temp.write_text(json.dumps(state, indent=2)+"\n", encoding="utf-8")
    temp.replace(PROGRESS)


def report(k, base):
    path = STATE / (k+".md")
    require(path.is_file(), "missing "+str(path))
    raw = path.read_text(encoding="utf-8")
    for label, value in (("ID", k), ("BASE", base), ("STATUS", "PASS" if k.startswith("G") else "READY")):
        require(re.findall("^"+label+r": (.+)$", raw, re.M) == [value], f"{k}: check {label}")
    for label in ("CHANGES", "TESTS", "GAPS", "NEXT"):
        lines = re.findall("^"+label+r": (.+)$", raw, re.M)
        require(len(lines) == 1 and lines[0].strip() and "<" not in lines[0][:1], f"{k}: fill {label}")
    return raw


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("action", choices="validate list wave brief report start check commit done".split())
    ap.add_argument("key", nargs="?")
    ap.add_argument("subject", nargs="?")
    a = ap.parse_args()
    op, k = a.action, a.key
    specs, cards, waves = load()
    if op == "validate":
        print(len(cards), "cards,", len(waves), "waves, max writers", max(map(len, waves.values()))-1)
        return
    if op == "brief":
        require(k in cards, "unknown card")
        d = cards[k]
        print((HERE / "01-luat-giao-viec.md").read_text(encoding="utf-8"))
        print("## "+k+" · "+d["text"])
        for h in d["HD"]:
            print("\n## "+h+" · "+specs[h])
        return
    state = json.loads(PROGRESS.read_text(encoding="utf-8")) if PROGRESS.exists() else {"done": {}}
    require(list(state["done"]) == list(waves)[:len(state["done"])], "progress out of order")
    w = next((j for j in waves if j not in state["done"]), None)
    if op == "list":
        for j, ids in waves.items():
            print(j, state["done"].get(j, "ACTIVE" if j == state.get("active") else "pending"), *ids)
        return
    if op == "wave":
        print("COMPLETE" if not w else " ".join([w, "ACTIVE" if state.get("active") else "NEXT",
                                                *waves[w][:-1], "=>", waves[w][-1]]))
        return
    require(w is not None, "all waves done")
    group = waves[w]
    if op == "start":
        guard()
        require(k == w and "active" not in state, "wrong or already active wave")
        require(not pending(), "start requires a clean checkout")
        if state["done"]:
            require(rev() == list(state["done"].values())[-1], "head differs from previous gate")
        require(not any((STATE / (x+".md")).exists() for x in group), "review old reports before starting")
        state.update(active=w, base=rev(), commits={})
        save(state)
        print(w, state["base"], *group)
        return
    require(state.get("active") == w, "integrator must start "+w)
    base = state["base"]
    if op == "report":
        require(k in group, "wrong wave")
        if not k.startswith("G"):
            require(rev() == base, "worker base already advanced")
        print(f"ID: {k}\nBASE: {base}\nSTATUS: BLOCKED\nCHANGES: <files and decisions>\n"
              "TESTS: <commands, results and evidence>\nGAPS: <not run, limits or none>\nNEXT: <wiring, next check or none>")
        if k.startswith("G"):
            print("HEAD:", rev())
        return
    guard()
    require(k in group if op == "commit" else k == w, "wrong card or wave")
    history = git("rev-list", "--reverse", base+"..HEAD").decode().split()
    require(history == list(state["commits"]), "unrecorded history, stop and reconcile")
    require(rev() == (history[-1] if history else base), "unexpected HEAD")
    for x in group[:-1]:
        report(x, base)
    gate = group[-1]
    completed = set(state["commits"].values())
    owners = group if set(group[:-1]) <= completed else group[:-1]
    paths = pending()
    def belongs(x, p):
        return any(covers(s, p) for s in cards[x]["SUA"])
    outside = [p for p in paths if not any(belongs(x, p) for x in owners)]
    require(not outside, "outside active scope "+repr(outside))
    if op == "check":
        for x in group[:-1]:
            owned = sorted(p for p in paths if belongs(x, p))
            require(owned or x in completed, "no changes for "+x)
            print(x, "committed" if x in completed else "pending", *owned)
        return
    if op == "commit":
        require(k in owners, "finish writer commits before integration")
        require(a.subject and a.subject.strip() and "\n" not in a.subject, "supply one subject")
        sel = sorted(p for p in paths if k == gate or belongs(k, p))
        require(sel, "no owned change to commit")
        print("Committing", k, *sel)
        git("add", "-A", "--", *sel)
        require(changed("diff", "--cached", "--no-renames", "--name-only", "-z") == set(sel),
                "unexpected staged set, review index")
        git("diff", "--cached", "--check")
        git("commit", "-m", a.subject)
        sha = rev()
        state["commits"][sha] = k
        save(state)
        print(sha)
        return
    require(not paths and set(group[:-1]) <= completed, "uncommitted wave or missing card")
    raw = report(gate, base)
    require(re.findall(r"^HEAD: (.+)$", raw, re.M) == [rev()], "stale gate report")
    state["done"][w] = rev()
    state.setdefault("history", {})[w] = state.pop("commits")
    del state["active"], state["base"]
    save(state)
    print("DONE", w, rev())


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError) as exc:
        print("BLOCKED", exc, file=sys.stderr)
        if getattr(exc, "output", None):
            print(os.fsdecode(exc.output)[-1200:], file=sys.stderr)
        sys.exit(1)

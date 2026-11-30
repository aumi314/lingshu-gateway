"""Import completed, same-condition calibration samples; no network access.

Raw result files stay outside the repository. The embedded reference data retains
the source, date, hashes and relevant measurements, not headers or credentials.
"""
import argparse
import hashlib
import json
import re
from pathlib import Path

DATA = Path(__file__).resolve().parents[2] / "internal/probe/data"
RECURRENCE = re.compile(r"Let x1 = (\d+) and x\(k\+1\) = \((\d+)\*x\(k\)\^2 \+ (\d+)\*x\(k\) \+ (\d+)\) mod (\d+)\. What is x(\d+)\? Answer with the number only\.")
FIELDS = ("item", "prompt", "text", "effort", "effort_sent", "http_status", "model",
          "done", "finish_reason", "first_event_ms", "visible_first_ms", "visible_last_ms",
          "visible_events", "visible_chars", "first_visible_chars", "input_tokens",
          "output_tokens", "cached_tokens", "input_reported", "usage_reported",
          "cache_reported", "output_reported", "reasoning_tokens", "reasoning_reported", "thinking_blocks",
          "signed_thinking", "total_ms")


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def read(path):
    return json.loads(path.read_bytes())


def write(path, value):
    temp = path.with_suffix(path.suffix + ".tmp")
    temp.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")
    temp.replace(path)


def normalized(model):
    return model.removeprefix("codex/")


def recurrence_answer(question):
    m = RECURRENCE.fullmatch(question)
    if not m:
        raise ValueError("unsupported recurrence question")
    x, a, b, c, mod, n = map(int, m.groups())
    for _ in range(n - 1):
        x = (a*x*x + b*x + c) % mod
    return x


def complete(c, model):
    return (c.get("done") and c.get("http_status") == 200 and not c.get("error")
            and c.get("finish_reason") in ("completed", "end_turn", "stop_sequence", "stop")
            and bool(c.get("text", "").strip()) and normalized(c.get("model", "")) == model)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("result", type=Path)
    parser.add_argument("--manifest", type=Path)
    parser.add_argument("--data-dir", type=Path, default=DATA)
    args = parser.parse_args()
    raw = args.result.read_bytes()
    result = json.loads(raw)
    model, template, effort, source, protocol = (result[k] for k in
        ("model", "template_hash", "effort", "source", "protocol"))
    if not re.fullmatch("[0-9a-f]{12}", template) or protocol not in ("responses", "messages"):
        raise ValueError("invalid calibration conditions")
    problems = {}
    if args.manifest:
        manifest_raw = args.manifest.read_bytes()
        if digest(manifest_raw) != result["manifest_sha256"]:
            raise ValueError("manifest SHA-256 mismatch")
        problems = {f"math-{p['index']}": p for p in json.loads(manifest_raw)["problems"]}
    bank_path = args.data_dir / "reasoning-bank.json"
    bank = read(bank_path)
    group = next((b for b in bank["banks"] if (b["model"], b["template_hash"], b["effort"], b["source"])
                  == (model, template, effort, source)), None)
    questions = []
    perf = []
    for sample_id, sample in sorted(result["samples"].items()):
        c = sample["call"]
        if not complete(c, model):
            continue
        collected = sample["collected_on"]
        if not re.fullmatch(r"\d{4}-\d{2}-\d{2}", collected):
            raise ValueError("missing collection date")
        sent = c.get("effort_sent") or c.get("effort") or ""
        if sample_id.startswith("math-"):
            p = problems.get(sample_id)
            if not p or p["kind"] != "recurrence_hard" or sent != effort:
                continue
            q = sample["problem"]
            if q["question"] != p["question"] or q["answer"] != p["answer"] or c["prompt"] != p["question"]:
                raise ValueError("question or answer mismatch")
            if recurrence_answer(p["question"]) != p["answer"]:
                raise ValueError("invalid standard answer")
            cleaned = re.sub("[\u200b\u200c\u200d\u2060\ufeff,]", "", c["text"])
            nums = re.findall(r"-?\d+", cleaned)
            answer = int(nums[-1]) if nums else None
            questions.append({"kind": p["kind"], "question": p["question"], "answer": p["answer"],
                              "official_answer": answer, "official_correct": answer == p["answer"],
                              "holdout": False, "manifest_sha256": result["manifest_sha256"],
                              "result_sha256": digest(raw), "collected_on": collected})
        elif c["item"] in ("anchor", "long_output") and sent in ("", "default"):
            measurement = {k: c[k] for k in FIELDS if k in c}
            fields = sample.get("wire_usage", {}).get("fields", {})
            measurement["output_reported"] = any(fields.get(k) is not None for k in ("output_tokens", "completion_tokens"))
            perf.append({"call": measurement,
                         "collected_on": collected, "result_sha256": digest(raw)})
    if questions:
        if group is None:
            group = {"model": model, "effort": effort, "template_hash": template,
                     "source": source, "questions": []}
            bank["banks"].append(group)
        existing = {q["question"] for q in group["questions"]}
        for q in questions:
            if q["question"] not in existing:
                group["questions"].append(q)
                existing.add(q["question"])
        write(bank_path, bank)
    ref_path = args.data_dir / "quality-reference.json"
    refs = read(ref_path) if ref_path.exists() else []
    if perf:
        match = next((r for r in refs if (r["model"],r["template_hash"],r["protocol"],r["source"])
                      == (model,template,protocol,source)), None)
        if match is None:
            match = {"model": model, "template_hash": template, "protocol": protocol,
                     "source": source, "samples": []}
            refs.append(match)
        # Replace records of the same sample prompts, so resumed runs do not double-count.
        new_prompts = {s["call"]["prompt"] for s in perf}
        match["samples"] = [s for s in match["samples"] if s["call"]["prompt"] not in new_prompts] + perf
        write(ref_path, refs)
    print(f"{model}: {len(questions)} valid math samples, {len(perf)} performance samples; bank size={len(group['questions']) if group else 0}")


if __name__ == "__main__":
    main()

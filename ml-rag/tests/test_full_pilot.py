import ast
import csv
import json
import random
import tempfile
import unittest
from collections import defaultdict
from pathlib import Path
from unittest.mock import patch

import start_services
from RegulationsRAG.scripts.full_pilot import read_rows, review, select_model

ROOT = Path(__file__).resolve().parents[1] / "RegulationsRAG"
DATA = ROOT / "data/evaluation"


class PilotTest(unittest.TestCase):
    def test_preview_matches_evaluation(self):
        # Load the pure sampling function without the ML runtime.
        tree = ast.parse((ROOT / "src/rag/evaluation.py").read_text(encoding="utf-8"))
        tree.body = [n for n in tree.body if isinstance(n, ast.FunctionDef) and n.name == "sample"]
        env = dict(random=random, defaultdict=defaultdict)
        exec(compile(tree, "evaluation.py", "exec"), env)
        records = [dict(r, category=r["query_type"]) for r in read_rows(DATA / "queries.jsonl").values()]
        expected = env["sample"](records, 20, 42)
        with (ROOT / "research/b0-b6/pilot_preview.csv").open(encoding="utf-8-sig") as file:
            preview = list(csv.DictReader(file))
        self.assertEqual([r["query_id"] for r in expected], [r["query_id"] for r in preview])
        self.assertEqual(sum(bool(r["missing_top5"]) for r in preview), 1)

    def test_selection(self):
        models = [dict(id="short:free", context_length=8000),
                  dict(id="paid", context_length=20000),
                  dict(id="plain:free", context_length=16000),
                  dict(id="json:free", context_length=16000, supported_parameters=["structured_outputs"])]
        self.assertEqual(select_model(models, 12000, None, bool), "json:free")
        self.assertEqual(select_model(models, 12000, "plain:free", bool), "plain:free")
        with self.assertRaises(ValueError):
            select_model(models, 12000, None, lambda m: False)
        with self.assertRaises(ValueError):
            select_model(models, 12000, "short:free", bool)

    def test_review(self):
        queries = read_rows(DATA / "queries.jsonl")
        answers = read_rows(DATA / "answers.jsonl")
        records = []
        for category in ("factoid", "multi-hop", "exception", "ambiguous", "unanswerable"):
            key = next(k for k, q in queries.items() if q["query_type"] == category)
            gold = answers[key]
            record = dict(query_id=key, status="insufficient_context", missing_information=["время"])
            if gold["answerable"]:
                record.update(status="answered", sources=[dict(document_id=gold["relevant_document_ids"][0],
                              version="1.0", rule_ids=gold["relevant_rule_ids"][:1], citation_id="S1",
                              text="текст")])
            if category == "exception":
                record = dict(query_id=key, status="generation_error", error="invalid")
            records.append(record)
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder)
            (path / "predictions.jsonl").write_text("\n".join(map(json.dumps, records)), encoding="utf-8")
            summary = review(path, DATA)
            self.assertEqual([summary[k] for k in ("processed", "answerable", "answered", "full_citations",
                                                  "errors", "clarification_signal", "abstained")],
                             [5, 3, 2, 1, 1, 1, 1])
            (path / "review.csv").write_text("manual", encoding="utf-8")
            review(path, DATA)
            self.assertEqual((path / "review.csv").read_text(encoding="utf-8"), "manual")

    def test_launcher(self):
        with patch.object(start_services, "run") as run, patch.object(start_services, "wait"), \
                patch("sys.argv", ["start_services.py", "--pilot"]), patch("builtins.print"):
            start_services.main()
        commands = [c.args[0] for c in run.call_args_list]
        self.assertEqual(sum("scripts/full_pilot.py" in c for c in commands), 1)
        self.assertFalse(any("scripts/generation_sample.py" in c for c in commands))
        self.assertTrue(all(str(start_services.HERE / "compose.full.yaml") in c
                            for c in commands if "compose" in c))


class RetryPilotTest(unittest.TestCase):
    def setUp(self):
        from types import SimpleNamespace
        from unittest.mock import Mock
        from RegulationsRAG.scripts.retry_pilot import retry

        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.old = self.root / "old"
        self.old.mkdir()
        self.marker = self.root / "active.txt"
        self.marker.write_text(str(self.old))
        self.report = dict(experiment_id="B6_full", planned=20, processed=0, stopped="OpenRouter HTTP 429")
        (self.old / "metrics.json").write_text(json.dumps(self.report))
        (self.old / "predictions.jsonl").touch()
        (self.old / "config.yaml").write_text(json.dumps(
            dict(mode="generation", config=dict(generation=dict(model="a:free")))))
        self.cfg = SimpleNamespace(context=SimpleNamespace(max_context_tokens=12000),
                                   generation=SimpleNamespace(model=""))
        self.router = Mock()
        self.router.catalog.return_value = [dict(id=m, context_length=16000) for m in ("a:free", "b:free")]
        self.run = Mock()
        self.retry = lambda: retry(self.marker, self.cfg, self.router, bool, self.run,
                                   Path.write_text, select_model, Mock())

    def test_partial_checkpoint_is_protected(self):
        (self.old / "predictions.jsonl").write_text('{"query_id":"first"}')
        with self.assertRaises(ValueError):
            self.retry()
        self.router.catalog.assert_not_called()
        self.run.assert_not_called()

    def test_no_candidate_keeps_marker(self):
        self.router.catalog.return_value.pop()
        with self.assertRaises(ValueError):
            self.retry()
        self.assertEqual(self.marker.read_text(), str(self.old))
        self.run.assert_not_called()

    def test_second_429_stops_without_loop(self):
        new = self.root / "new"

        def run(cfg, dataset, mode, limit, on_start):
            self.assertEqual(cfg.generation.model, "b:free")
            new.mkdir()
            on_start(new)
            (new / "metrics.json").write_text(json.dumps(self.report))
            return new

        self.run.side_effect = run
        with patch("builtins.print"), self.assertRaisesRegex(SystemExit, "429"):
            self.retry()
        self.run.assert_called_once()
        self.assertEqual(self.marker.read_text(), str(new))
        self.assertEqual((new / "previous_run.txt").read_text(), str(self.old))
        self.assertTrue((self.old / "metrics.json").exists())

    def test_retry_command(self):
        with patch.object(start_services, "run") as run, patch.object(start_services, "wait"), \
                patch("sys.argv", ["start_services.py", "--retry-pilot"]), patch("builtins.print"):
            start_services.main()
        commands = [c.args[0] for c in run.call_args_list]
        self.assertEqual(sum("scripts/retry_pilot.py" in c for c in commands), 1)
        self.assertFalse(any("scripts/full_pilot.py" in c for c in commands))

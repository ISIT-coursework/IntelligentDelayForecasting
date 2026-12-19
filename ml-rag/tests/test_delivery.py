import csv
import hashlib
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from jinja2 import Environment, FileSystemLoader

import start_services
from RegulationsRAG.scripts.holdout import split

ROOT = Path(__file__).resolve().parents[1]
RAG = ROOT / "RegulationsRAG"
ML = ROOT / "TruckDelayPrediction"


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


class DeliveryTest(unittest.TestCase):
    def test_split_reproducible(self):
        with tempfile.TemporaryDirectory() as folder:
            owners = split(RAG, Path(folder))
            self.assertEqual(len(owners), 5)
            with (RAG / "research/pilot-v2/review.csv").open(encoding="utf-8-sig") as file:
                self.assertTrue(set(owners).isdisjoint(r["receiver"] for r in csv.DictReader(file)))
            for path in Path(folder).glob("*.jsonl"):
                self.assertEqual(path.read_text(encoding="utf-8"),
                                 (RAG / "data/evaluation/holdout" / path.name).read_text(encoding="utf-8"))
            def records(name):
                return [json.loads(s) for s in (Path(folder) / (name+".jsonl")).read_text("utf-8").splitlines()]
            questions = records("queries")
            answers = records("answers")
            self.assertEqual(len(questions), 50)
            self.assertEqual(len({q["query_type"] for q in questions}), 8)
            self.assertEqual({q["query_id"] for q in questions}, {a["query_id"] for a in answers})
            self.assertEqual(sum(a["answerable"] for a in answers), 40)
            self.assertEqual({(a["query_id"], r) for a in answers for r in a["relevant_rule_ids"]},
                             {(q["query_id"], q["rule_id"]) for q in records("qrels")})

    def test_model_and_contracts(self):
        report = read(ML / "risk_report/risk.json")
        self.assertEqual(hashlib.sha256((ML / "Models/final_model_v2.cbm").read_bytes()).hexdigest(),
                         report["model_sha256"])
        ml = read(ML / "openapi.json")["components"]["schemas"]
        rag = read(RAG / "openapi.json")["components"]["schemas"]
        self.assertEqual(set(ml["ShipmentContext"]["properties"]),
                         {"recipient_id", "planned_eta", "delay_probability"})
        self.assertLessEqual(ml["ShipmentContext"]["properties"].keys(), rag["Shipment"]["properties"].keys())
        for example in ("predict", "high_risk"):
            visit = read(ML / "examples" / (example + ".json"))
            self.assertTrue(set(ml["Visit"]["required"]) <= visit.keys() <= ml["Visit"]["properties"].keys())

    def test_prompt_budget(self):
        env = Environment(loader=FileSystemLoader(RAG / "prompts"))
        extra = env.get_template("answer_v3.jinja2").render()
        self.assertIn("не менее", extra)
        self.assertLessEqual(10116 - 1200 + 4096 + len(extra.encode()) + 1, 16384)

    def test_local_evaluation(self):
        with patch.object(start_services, "run") as run, patch.object(start_services, "wait"), \
                patch("sys.argv", ["start_services.py", "--local", "--holdout-model", "test:free"]), \
                patch("builtins.print"):
            start_services.main()
        commands = [c.args[0] for c in run.call_args_list]
        self.assertEqual(sum("scripts/holdout.py" in c for c in commands), 1)
        self.assertFalse(any("install_interfaces.py" in c for c in commands))

import json
import unittest
from collections import Counter, defaultdict
from unittest.mock import patch

from dataset_generator.audit import CORPUS, audit, check_meaning, read_rows
from dataset_generator.benchmark import build, run


class BenchmarkTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.rules = {r["rule_id"]: r for r in read_rows(CORPUS / "rules/rules.jsonl")}
        folder = CORPUS / "benchmark"
        cls.questions = {q["query_id"]: q for q in read_rows(folder / "queries.jsonl")}
        cls.answers = {a["query_id"]: a for a in read_rows(folder / "answers.jsonl")}
        cls.links = defaultdict(list)
        for link in read_rows(folder / "qrels.jsonl"):
            cls.links[link["query_id"]].append(link)

    def test_snapshot(self):
        manifest = json.loads(run(CORPUS, check=True))
        self.assertEqual(len(self.questions), 300)
        self.assertEqual(manifest["answerable"], 240)
        self.assertEqual(len(manifest["types"]), 8)
        self.assertEqual(Counter(q["context"]["receiver_id"] for q in self.questions.values()),
                         {r["receiver_id"]: 10 for r in self.rules.values()})

    def test_references(self):
        self.assertEqual(self.questions.keys(), self.answers.keys())
        self.assertEqual(set(self.links), {k for k, a in self.answers.items() if a["answerable"]})
        seen = set()
        for key, q in self.questions.items():
            a = self.answers[key]
            links = self.links.get(key, [])
            self.assertEqual(q["context"]["scope"], "offline_draft")
            self.assertNotIn(q["context"]["receiver_id"], q["query"])
            self.assertEqual([x["rule_id"] for x in links], a["relevant_rule_ids"])
            self.assertEqual({x["document_id"] for x in links}, set(a["relevant_document_ids"]))
            for link in links:
                rule = self.rules[link["rule_id"]]
                self.assertEqual(rule["receiver_id"], q["context"]["receiver_id"])
                self.assertEqual(rule["document_id"], link["document_id"])
                self.assertEqual(rule["version"], link["version"])
                self.assertEqual(rule["version"], q["context"]["version"])
                seen.add(link["rule_id"])
        self.assertEqual(seen, set(self.rules))

    def test_boundary_and_next_minute(self):
        cases = {q["query_type"]: (q["query"], self.answers[k])
                 for k, q in self.questions.items() if q["context"]["receiver_id"] == "CMHEXPUNMB"
                 and "09:4" in q["query"]}
        self.assertIn("09:40", cases["conditional"][0])
        self.assertIn("запросить согласование", cases["conditional"][1]["answer"])
        self.assertIn("09:41", cases["multi-hop"][0])
        self.assertIn("отказать", cases["multi-hop"][1]["answer"])
        self.assertIn("следующий рабочий день", cases["multi-hop"][1]["answer"])

    def test_meaning_changes(self):
        for suffix, before, after in [
            ("NOTIFICATION-NOTICE", "по телефону", "через портал"),
            ("ACCEPTANCE-LATE", "более", "не более"),
            ("RESCHEDULING-REQUEST", "допускается", "не допускается"),
            ("RESCHEDULING-REDELIVERY", "следующий рабочий", "тот же"),
        ]:
            rule = self.rules["CMHEXPUNMB-" + suffix]
            path = CORPUS / "regulations" / (rule["document_id"] + "-v1.0.md")
            text = path.read_text("utf-8").split("Код положения — `" + rule["rule_id"])[0].strip().splitlines()[-1]
            check_meaning(rule, text)
            with self.assertRaises(ValueError):
                check_meaning(rule, text.replace(before, after))

    def test_no_silent_version_mix(self):
        rules, summary = audit()
        rules[0]["version"] = "0.9"
        with patch("dataset_generator.benchmark.audit", return_value=(rules, summary)):
            with self.assertRaises(ValueError):
                build(CORPUS)

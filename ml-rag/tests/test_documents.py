import json
import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import AsyncMock

from dataset_generator.documents import (
    PILOT, ROOT, check_sections, export, generate_documents, prepare, tasks_for,
)
from dataset_generator.openrouter import OpenRouterClient, Settings


def source():
    folder = ROOT / "datasets/rag/rules"
    with (folder / "profiles.jsonl").open(encoding="utf-8") as file:
        names = {p["receiver_id"]: p["receiver_name"] for p in map(json.loads, file)}
    with (folder / "rules.jsonl").open(encoding="utf-8") as file:
        return names, list(map(json.loads, file))


def body(doc):
    return "\n".join(f"[{s['rule_id']}] {s['text']}" for s in doc["sections"])


class DocumentTest(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        names, rules = source()
        self.docs = prepare(names, rules, PILOT)
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.out = Path(tmp.name)

    def test_all(self):
        names, rules = source()
        docs = prepare(names, rules, names)
        self.assertEqual(len(docs), 3 * len(names))
        seen = []
        for task in tasks_for(docs):
            doc = docs[task["id"]]
            self.assertIn(body(doc), task["prompt"])
            self.assertEqual(check_sections(doc, body(doc)), doc["sections"])
            seen.extend(s["rule_id"] for s in doc["sections"])
        self.assertCountEqual(seen, [r["rule_id"] for r in rules])

    def test_export(self):
        export(self.out, self.docs, 42, tasks_for(self.docs))
        rows = (self.out / "metadata.jsonl").read_text("utf-8").splitlines()
        self.assertEqual(len(rows), 6)
        for row in map(json.loads, rows):
            text = (self.out / row["path"]).read_text("utf-8")
            self.assertIn("Синтетический", text)
            self.assertEqual(row["status"], "draft")
            self.assertIn(row["receiver_id"], PILOT)
            for i, rid in enumerate(row["rule_ids"], 1):
                self.assertIn(f"## {i}.", text)
                self.assertEqual(text.count(rid), 1)

    async def test_invalid_reply_not_cached(self):
        key = "CMHEXPUNMB-ACCEPTANCE-v1.0"
        doc = self.docs[key]
        valid = body(doc)
        self.assertIn("70 мин", valid)
        send = AsyncMock()
        client = OpenRouterClient(Settings("test", 0, 1000, 5, 3, 1, 60000, 2), send)
        send.return_value = json.dumps([{"id": key, "text": valid.replace("70 мин", "71 мин")}])
        with self.assertRaises(ExceptionGroup) as error:
            await generate_documents(client, {key: doc}, self.out)
        self.assertIsInstance(error.exception.exceptions[0], ValueError)
        self.assertEqual(send.await_count, 3)
        self.assertFalse(list(self.out.iterdir()))
        for bad in (valid.splitlines()[0], valid.replace("EARLY", "LATE"), valid + "\nлишнее"):
            with self.assertRaises(ValueError):
                check_sections(doc, bad)

    async def test_retry_rescheduling(self):
        key = "CMHEXPUNMB-RESCHEDULING-v1.0"
        doc = self.docs[key]
        valid = body(doc)
        invalid = valid.replace("меньше 2", "меньше двух", 1)
        send = AsyncMock(side_effect=[json.dumps([dict(id=key, text=t)]) for t in (invalid, valid)])
        client = OpenRouterClient(Settings("test", 0, 1000, 5, 3, 1, 60000, 2), send)
        for _ in range(2):
            self.assertEqual(await generate_documents(client, {key: doc}, self.out), {key: doc})
        self.assertEqual(send.await_count, 2)
        self.assertIn("CMHEXPUNMB-RESCHEDULING-REQUEST", send.call_args.kwargs["messages"][0]["content"])

    async def test_pilot(self):
        async def send(**params):
            batch = json.loads(params["messages"][1]["content"])
            return json.dumps([dict(id=t["id"], text=body(self.docs[t["id"]])) for t in batch])

        mock = AsyncMock(side_effect=send)
        cfg = Settings("test", 0, 1000, 5, 3, 2, 60000, 0)
        client = OpenRouterClient(cfg, mock)
        for _ in range(2):
            self.assertEqual(await generate_documents(client, self.docs, self.out), self.docs)
        self.assertEqual(mock.await_count, 2)

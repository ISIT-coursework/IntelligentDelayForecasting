import asyncio
import json
import unittest
from dataclasses import replace
from pathlib import Path
from tempfile import TemporaryDirectory
from types import SimpleNamespace
from unittest.mock import AsyncMock, MagicMock, patch

from dataset_generator.batch import run_batch
from dataset_generator.openrouter import OpenRouterClient, RequestError, Settings, connect

ROOT = Path(__file__).resolve().parents[1]
CONFIG = Settings.load(ROOT / "configs/generation.yaml")


class ClientTest(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.cache = Path(tmp.name)
        self.cfg = replace(CONFIG, requests_per_minute=60000, batch_size=2, concurrency=2, max_retries=2)
        self.send = AsyncMock()
        self.client = OpenRouterClient(self.cfg, self.send)
        self.tasks = [{"id": str(i), "prompt": "Задание"} for i in range(3)]

    async def test_no_key(self):
        with patch.dict("sys.modules", openai=MagicMock(), dotenv=MagicMock()), \
                patch.dict("os.environ", OPENROUTER_API_KEY=" "):
            with self.assertRaisesRegex(ValueError, "OPENROUTER_API_KEY"):
                async with connect(self.cfg):
                    self.fail("Клиент открыт без ключа")

    async def test_sdk(self):
        sdk = MagicMock()
        sdk.AsyncOpenAI.return_value.__aenter__.return_value = sdk
        create = sdk.chat.completions.create = AsyncMock()
        choice = SimpleNamespace(finish_reason="stop", message=SimpleNamespace(content="текст"))
        create.return_value = SimpleNamespace(choices=[choice])
        with patch.dict("sys.modules", openai=sdk, dotenv=MagicMock()), \
                patch.dict("os.environ", OPENROUTER_API_KEY="test"):
            async with connect(self.cfg) as client:
                self.assertEqual(await client.complete("system", "prompt"), "текст")
                self.assertEqual(create.call_args.kwargs["model"], self.cfg.model)
                self.assertEqual(sdk.AsyncOpenAI.call_args.kwargs["max_retries"], 0)
                choice.finish_reason = "length"
                with self.assertRaises(ValueError):
                    await client.complete("system", "prompt")

    async def test_retries(self):
        self.send.side_effect = [RequestError(429, "5"), RequestError(503), "ok"]
        with patch("asyncio.sleep", new_callable=AsyncMock) as sleep:
            self.assertEqual(await self.client.complete("s", "p"), "ok")
            self.assertEqual([c.args[0] for c in sleep.await_args_list if c.args[0] >= 1], [30, 2])
        self.send.side_effect = RequestError(401)
        with self.assertRaises(RequestError):
            await self.client.complete("s", "p")
        self.assertEqual(self.send.await_count, 4)

    async def test_retry_before_next_batch(self):
        client = OpenRouterClient(replace(self.cfg, concurrency=1), self.send)
        self.send.side_effect = [RequestError(429, "75"), "first", "second"]
        pause = asyncio.sleep

        async def yield_control(delay):
            await pause(0)

        with patch("asyncio.sleep", side_effect=yield_control) as sleep:
            results = await asyncio.gather(client.complete("s", "a"), client.complete("s", "b"))
        sleep.assert_any_await(75)
        self.assertEqual(results, ["first", "second"])
        self.assertEqual([call.kwargs["messages"][-1]["content"]
                          for call in self.send.await_args_list], ["a", "a", "b"])

    async def test_rate_limit_diagnostics(self):
        for detail, expected in [
            ("Rate limit exceeded: free-models-per-minute", "минутный"),
            ("Model is temporarily rate-limited upstream", "провайдера"),
            ("unknown", "не определён"),
        ]:
            error = RequestError(429, body={"error": {"message": detail + " secret"}})
            self.assertIn(expected, str(error))
            self.assertNotIn("secret", str(error))
            self.assertFalse(error.daily_limit)
        self.send.side_effect = RequestError(429, body={"message": "free-models-per-day"})
        with self.assertRaisesRegex(RequestError, "суточный"):
            await self.client.complete("s", "p")
        self.send.assert_awaited_once()

    async def test_limits(self):
        active = peak = 0

        async def send(**params):
            nonlocal active, peak
            active += 1
            peak = max(active, peak)
            await asyncio.sleep(0.02)
            active -= 1
            return "ok"

        client = OpenRouterClient(self.cfg, send)
        await asyncio.gather(*(client.complete("s", "p") for _ in range(5)))
        self.assertEqual(peak, 2)
        limited = OpenRouterClient(replace(self.cfg, requests_per_minute=10), self.send)
        with patch("asyncio.sleep", new_callable=AsyncMock) as sleep:
            await limited.complete("s", "p")
            await limited.complete("s", "p")
            self.assertAlmostEqual(sleep.await_args.args[0], 6, delta=0.1)

    async def test_resume_partial(self):
        self.send.side_effect = ['[{"id":"1","text":"B"},{"id":"0","text":"A"}]', '[]']
        with self.assertRaises(ExceptionGroup) as caught:
            await run_batch(self.client, self.tasks, self.cache)
        self.assertIsInstance(caught.exception.exceptions[0], ValueError)
        self.assertEqual(len(list(self.cache.glob("*.json"))), 1)
        self.send.side_effect = ['[{"id":"2","text":"C"}]']
        rows = await run_batch(self.client, self.tasks, self.cache)
        self.assertEqual([r["text"] for r in rows], ["A", "B", "C"])
        self.assertEqual(self.send.await_count, 3)
        self.tasks[-1]["prompt"] = "Другое задание"
        self.send.side_effect = ['[{"id":"2","text":"D"}]']
        rows = await run_batch(self.client, self.tasks, self.cache)
        self.assertEqual(rows[-1]["text"], "D")

    async def test_invalid(self):
        for rows in [[{"id": "0", "text": "a"}], [{"id": "0", "text": "a"}] * 2,
                     [{"id": "0", "text": "a"}, {"id": "1", "text": " "}]]:
            self.send.return_value = json.dumps(rows)
            with self.assertRaises(ExceptionGroup):
                await run_batch(self.client, self.tasks[:2], self.cache)
        self.assertFalse(list(self.cache.glob("*.json")))
        with self.assertRaises(ValueError):
            await run_batch(self.client, self.tasks * 2, self.cache)
        with self.assertRaises(ValueError):
            replace(CONFIG, requests_per_minute=0)

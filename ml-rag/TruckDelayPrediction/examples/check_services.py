"""Run from the ML project after starting both servers. Never calls generation."""
import json
from pathlib import Path
from urllib.request import Request, urlopen


def post(url, body):
    req = Request(url, data=json.dumps(body).encode(), headers={"Content-Type": "application/json"})
    with urlopen(req, timeout=1800) as response:
        return json.load(response)


sample = json.loads(Path(__file__).with_name("predict.json").read_text(encoding="utf-8"))
prediction = post("http://127.0.0.1:8001/v1/predict", sample)
result = post("http://127.0.0.1:8000/v1/search", {
    "query": "Как подать заявку на перенос визита?",
    "shipment_context": prediction["shipment_context"],
})
if not result["hits"] or any(
    hit["metadata"].get("recipient_id") not in (None, sample["recipient_id"]) for hit in result["hits"]
):
    raise RuntimeError("Check the index and recipient filter")
print(json.dumps(prediction, indent=2, ensure_ascii=False))
print(result["scope"], result["hits"][0]["rule_ids"])

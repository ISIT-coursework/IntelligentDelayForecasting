import argparse
import json

from rag.config import load
from rag.domain import Request
from rag.pipeline import Pipeline

parser = argparse.ArgumentParser()
parser.add_argument("--query", required=True)
parser.add_argument("--config")
parser.add_argument("--recipient")
parser.add_argument("--top-k", type=int)
parser.add_argument("--filters", type=json.loads, default={})
parser.add_argument("--shipment", type=json.loads, default={})
parser.add_argument("--answer", action="store_true")
a = parser.parse_args()
if a.recipient:
    a.filters["recipient_id"] = a.recipient
req = Request(query=a.query, filters=a.filters, shipment_context=a.shipment, top_k=a.top_k)
service = Pipeline.open(load(a.config), generation=a.answer)
print(json.dumps(service.run(req, answer=a.answer), ensure_ascii=False, indent=2))

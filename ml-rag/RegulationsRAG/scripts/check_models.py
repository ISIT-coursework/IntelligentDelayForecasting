import json

from rag.config import load
from rag.generation import Router, eligible

for model in Router(load()).catalog():
    print(json.dumps({k: model.get(k) for k in ("id", "context_length", "pricing", "supported_parameters")}
                     | {"eligible": eligible(model)}, ensure_ascii=False))

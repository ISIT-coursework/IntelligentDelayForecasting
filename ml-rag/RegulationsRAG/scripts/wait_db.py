"""Wait for Qdrant without assuming any tools installed in its container."""
import os
import time
from urllib.request import urlopen

url = os.environ.get("QDRANT_URL", "http://localhost:6333").rstrip("/") + "/readyz"
for attempt in range(60):
    try:
        with urlopen(url, timeout=2) as response:
            if response.status == 200:
                break
    except OSError as exc:
        if attempt == 59:
            raise RuntimeError("Qdrant unavailable") from exc
    time.sleep(1)
else:
    raise RuntimeError("Qdrant not ready")

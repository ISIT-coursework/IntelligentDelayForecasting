import asyncio
import json
from pathlib import Path

import httpx
import pytest
from pydantic import ValidationError
from catboost import CatBoostError

from ml_api.main import MODEL, Visit, app, create_app

SAMPLE = json.loads((MODEL.parents[1] / "examples/predict.json").read_text(encoding="utf-8"))


@pytest.mark.parametrize("change", [
    {"distance_km": 0}, {"gps_time": SAMPLE["planned_eta"]}, {"gps_time": "2010-01-01T00:00:00"},
    {"current_lat": 91}, {"destination_lon": -181}, {"customer_name": " "}, {"target_delay": 1},
    {"planned_eta": SAMPLE["planned_eta"] + "Z"}, {"current_lat": True}, {"recipient_id": "WH/1"},
])
def test_bad_visit(change):
    with pytest.raises(ValidationError):
        Visit(**(SAMPLE | change))


def test_timezone():
    naive = Visit(**SAMPLE)
    shifted = Visit(**(SAMPLE | {k: SAMPLE[k] + "+03:00" for k in ("planned_eta", "trip_start", "gps_time")}))
    assert naive.inputs()["Data_Ping_time"] == "2020-08-19T18:40:18"
    assert shifted.inputs()["Data_Ping_time"] == "2020-08-19T15:40:18"


async def send(client, method, path, **kwargs):
    task = asyncio.create_task(client.request(method, path, **kwargs))
    async with asyncio.timeout(20):
        while not task.done():
            await asyncio.sleep(.01)
    return task.result()


def test_api():
    async def check():
        async with app.router.lifespan_context(app):
            async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://ml") as c:
                health = await send(c, "GET", "/health")
                assert health.json()["model_version"] == "v2"
                for route in ["/predict", "/v1/predict"]:
                    resp = await send(c, "POST", route, json=SAMPLE)
                    assert resp.status_code == 200
                    body = resp.json()
                    assert body["delay_probability"] == pytest.approx(.020839061284596602)
                    assert body["shipment_context"]["delay_probability"] == body["delay_probability"]
                    assert body["shipment_context"]["recipient_id"] == SAMPLE["recipient_id"]
                    assert body["visit_id"] == SAMPLE["visit_id"]
                    assert "expected_arrival" not in body["shipment_context"]
                assert (await send(c, "POST", "/v1/predict", json={})).status_code == 422
    asyncio.run(check())


def test_model_required(tmp_path: Path):
    broken = create_app(tmp_path / "missing.cbm")

    async def check():
        async with broken.router.lifespan_context(broken):
            pytest.fail("A missing model must block startup")

    with pytest.raises(CatBoostError, match="missing.cbm|doesn't exist"):
        asyncio.run(check())

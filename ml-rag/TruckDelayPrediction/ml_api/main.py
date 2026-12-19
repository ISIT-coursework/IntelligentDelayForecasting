"""One active visit per request, using the original CatBoost v2 preprocessing."""
from contextlib import asynccontextmanager
from datetime import datetime, timezone
from hashlib import sha256
import logging
from pathlib import Path
from typing import Annotated, Literal

from catboost import CatBoostClassifier
from fastapi import FastAPI, HTTPException, Request
import numpy as np
import pandas as pd
from pydantic import BaseModel, ConfigDict, Field, model_validator

from Experiments.train_v2 import KM, features

MODEL = Path(__file__).resolve().parents[1] / "Models/final_model_v2.cbm"
VERSION = "v2"
COLUMNS = ["customerNameCode", "supplierNameCode", "GpsProvider", "Origin_Location",
           "Destination_Location", KM, "hours_left", "hours_planned", "time_left_fraction",
           "planned_kmh", "direct_km_left", "minimum_kmh", "distance_left_fraction"]
Text = Annotated[str, Field(min_length=1, max_length=512, pattern=r"\S")]
Latitude = Annotated[float, Field(ge=-90, le=90, strict=True)]
Longitude = Annotated[float, Field(ge=-180, le=180, strict=True)]
Risk = Annotated[float, Field(ge=0, le=1)]


class Visit(BaseModel):
    # CatBoost category strings are case- and whitespace-sensitive.
    model_config = ConfigDict(extra="forbid", allow_inf_nan=False)
    trip_id: Text
    visit_id: Text | None = None
    recipient_id: str = Field(max_length=512, pattern=r"^[a-zA-Z0-9_-]+$")
    customer_name: Text
    supplier_name: Text
    gps_provider: Text
    origin_location: Text
    destination_location: Text
    distance_km: float = Field(gt=0, strict=True)
    trip_start: datetime
    planned_eta: datetime
    gps_time: datetime
    current_lat: Latitude
    current_lon: Longitude
    destination_lat: Latitude
    destination_lon: Longitude

    @model_validator(mode="after")
    def active(self):
        times = (self.trip_start, self.gps_time, self.planned_eta)
        if len({t.tzinfo is None for t in times}) != 1:
            raise ValueError("Укажите смещение UTC для всех трёх дат или ни для одной")
        if not self.trip_start <= self.gps_time < self.planned_eta:
            raise ValueError("Требуется trip_start <= gps_time < planned_eta")
        return self

    def inputs(self):
        def timestamp(dt):
            if dt.tzinfo:
                dt = dt.astimezone(timezone.utc).replace(tzinfo=None)
            return dt.isoformat()

        return dict(customerNameCode=self.customer_name, supplierNameCode=self.supplier_name,
                    GpsProvider=self.gps_provider, Origin_Location=self.origin_location,
                    Destination_Location=self.destination_location, trip_start_date=timestamp(self.trip_start),
                    Data_Ping_time=timestamp(self.gps_time), Planned_ETA=timestamp(self.planned_eta),
                    Curr_lat=self.current_lat, Curr_lon=self.current_lon,
                    Des_lat_lon=f"{self.destination_lat},{self.destination_lon}", **{KM: self.distance_km})


class ShipmentContext(BaseModel):
    recipient_id: str
    planned_eta: datetime
    delay_probability: Risk


class Prediction(BaseModel):
    trip_id: str
    visit_id: str | None
    model_version: str
    delay_probability: Risk
    shipment_context: ShipmentContext


class Health(BaseModel):
    status: Literal["ok"]
    model_version: str
    model_sha256: str


def load_model(path):
    model = CatBoostClassifier().load_model(str(path))
    if (model.feature_names_ != COLUMNS or list(model.classes_) != [0, 1]
            or model.get_cat_feature_indices() != list(range(5))):
        raise RuntimeError("Файл модели несовместим с контрактом v2")
    return model


def predict(model, visit):
    try:
        x = features(pd.DataFrame([visit.inputs()]))
        if not np.isfinite(x.iloc[:, 5:].to_numpy()).all():
            raise ValueError("non-finite features")
    except (ValueError, OverflowError) as exc:
        raise HTTPException(422, "Проверьте время, координаты и длину маршрута") from exc
    prob = float(model.predict_proba(x, thread_count=1)[0, 1])
    context = ShipmentContext(recipient_id=visit.recipient_id, planned_eta=visit.planned_eta,
                              delay_probability=prob)
    return Prediction(trip_id=visit.trip_id, visit_id=visit.visit_id, model_version=VERSION,
                      delay_probability=prob, shipment_context=context)


def create_app(path=MODEL):
    @asynccontextmanager
    async def lifespan(app):
        app.state.model = load_model(path)
        app.state.digest = sha256(path.read_bytes()).hexdigest()
        yield
        del app.state.model

    app = FastAPI(title="Logistics ML", version="1.0.0", lifespan=lifespan,
                  description="Риск опоздания активного рейса относительно плана на момент GPS-отметки.")

    @app.get("/health", response_model=Health)
    def health(request: Request):
        return Health(status="ok", model_version=VERSION, model_sha256=request.app.state.digest)

    @app.post("/predict", include_in_schema=False)
    @app.post("/v1/predict", response_model=Prediction, summary="Прогноз для одного визита")
    def forecast(visit: Visit, request: Request):
        try:
            return predict(request.app.state.model, visit)
        except HTTPException:
            raise
        except Exception as exc:
            logging.error("Inference failed: %s", type(exc).__name__)
            raise HTTPException(503, "Модель не смогла выполнить прогноз") from exc

    return app


app = create_app()

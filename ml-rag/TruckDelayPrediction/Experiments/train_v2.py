"""Train and evaluate a delay forecast at the time of an in-transit GPS update."""
from pathlib import Path

import numpy as np
import pandas as pd
from catboost import CatBoostClassifier
from sklearn.metrics import average_precision_score, brier_score_loss, log_loss, roc_auc_score

ROOT = Path(__file__).resolve().parents[1]
KM = "TRANSPORTATION_DISTANCE_IN_KM"


def features(frame):
    """Use only information available at the GPS update, before the deadline."""
    start = pd.to_datetime(frame.trip_start_date, format="mixed")
    eta = pd.to_datetime(frame.Planned_ETA, format="mixed")
    ping = pd.to_datetime(frame.Data_Ping_time, format="mixed")
    if not ((start <= ping) & (ping < eta) & (frame[KM] > 0)).all():
        raise ValueError("Expected start <= GPS time < planned ETA and positive distance")
    x = frame[["customerNameCode", "supplierNameCode", "GpsProvider",
               "Origin_Location", "Destination_Location", KM]].copy()
    x["hours_left"] = (eta - ping).dt.total_seconds() / 3600
    x["hours_planned"] = (eta - start).dt.total_seconds() / 3600
    x["time_left_fraction"] = x.hours_left / x.hours_planned
    x["planned_kmh"] = x[KM] / x.hours_planned
    lat, lon = np.radians(frame.Des_lat_lon.str.split(",", expand=True).astype(float).to_numpy().T)
    y, z = np.radians(frame[["Curr_lat", "Curr_lon"]].to_numpy().T)
    hav = np.sin((lat-y)/2)**2 + np.cos(y)*np.cos(lat)*np.sin((lon-z)/2)**2
    x["direct_km_left"] = 12742 * np.arcsin(np.sqrt(hav.clip(0, 1)))
    x["minimum_kmh"] = x.direct_km_left / x.hours_left
    x["distance_left_fraction"] = x.direct_km_left / x[KM]
    return x


def load():
    old = pd.read_csv(ROOT / "Datasets/clean/train_delivery_truck_trip_data_v1.csv")
    raw = pd.read_excel(ROOT / "Datasets/Delivery truck trip data.xlsx")
    for col in ["trip_start_date", "Planned_ETA", "Data_Ping_time", "actual_eta"]:
        raw[col] = pd.to_datetime(raw[col], format="mixed")
    raw = raw.loc[(raw.delay.notna() | raw.ontime.notna()) &
                  (raw.Data_Ping_time <= raw.actual_eta) & (raw[KM] > 0)].reset_index(drop=True)
    # Verify row alignment before using the original CSV for the baseline.
    for col in ["trip_start_date", "Planned_ETA"]:
        assert (raw[col] == pd.to_datetime(old[col], format="mixed")).all()
    assert raw.delay.eq("R").astype(int).equals(old.target_delay)
    assert np.allclose(raw.Curr_lat, old.Curr_lat)
    start, ping = raw.trip_start_date, raw.Data_Ping_time
    cutoff = start.sort_values().iloc[int(len(raw)*0.7)]
    print("Rows", len(raw), "before start", (ping < start).sum(),
          "at/after deadline", (ping >= raw.Planned_ETA).sum())
    valid = raw.loc[(start <= ping) & (ping < raw.Planned_ETA) & (ping < raw.actual_eta)]
    valid = valid.sort_values("Data_Ping_time").drop_duplicates("BookingID")
    return valid, old.loc[valid.index], cutoff


def evaluate(raw, old, cutoff, end=None):
    train = (raw.trip_start_date < cutoff) & (raw.actual_eta < cutoff)
    test = raw.trip_start_date >= cutoff
    if end is not None:
        test &= raw.actual_eta < end
    y = old.target_delay
    print(cutoff, "train/test/late", train.sum(), test.sum(), y[test].sum())
    saved = CatBoostClassifier().load_model(str(ROOT / "Models/final_model_v1.cbm"))
    params = saved.get_params()
    params.update(iterations=saved.tree_count_, allow_writing_files=False, thread_count=4)
    for name, x in [("v1 retrained", old[saved.feature_names_]), ("v2", features(raw))]:
        model = CatBoostClassifier(**params)
        model.fit(x[train], y[train], cat_features=x.select_dtypes(exclude="number").columns.tolist())
        p = model.predict_proba(x[test])[:, 1]
        print(name, "ROC-AUC, AP, Brier, LogLoss",
              *(round(metric(y[test], p), 5) for metric in
                [roc_auc_score, average_precision_score, brier_score_loss, log_loss]))
    return model


if __name__ == "__main__":
    raw, old, cutoff = load()
    evaluate(raw, old, pd.Timestamp("2020-07-01"), cutoff)
    model = evaluate(raw, old, cutoff)
    model.save_model(str(ROOT / "Models/final_model_v2.cbm"))

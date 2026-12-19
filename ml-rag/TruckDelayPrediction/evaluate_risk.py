"""Chronological validation of a policy, followed by one fixed-model test."""
import argparse
import json
from hashlib import sha256
from pathlib import Path

import numpy as np
import pandas as pd
from catboost import CatBoostClassifier
from sklearn.metrics import average_precision_score, brier_score_loss, log_loss, roc_auc_score

from Experiments import train_v2


def operating_point(y, p, threshold):
    yes = p >= threshold
    tp = int(sum(yes & (y == 1)))
    fp = int(sum(yes & (y == 0)))
    fn = int(sum(~yes & (y == 1)))
    return dict(threshold=float(threshold), tp=tp, fp=fp, fn=fn, tn=len(y)-tp-fp-fn,
                precision=tp/max(tp+fp, 1), recall=tp/max(tp+fn, 1), f1=2*tp/max(2*tp+fp+fn, 1))


def evaluate(root, out):
    train_v2.ROOT = root
    raw, old, cutoff = train_v2.load()
    start = pd.Timestamp("2020-07-01")
    train = (raw.trip_start_date < start) & (raw.actual_eta < start)
    validation = (raw.trip_start_date >= start) & (raw.actual_eta < cutoff)
    test = raw.trip_start_date >= cutoff
    if (validation & test).any() or (train & validation).any():
        raise ValueError("Пересечение периодов")
    x, y = train_v2.features(raw), old.target_delay
    path = root / "Models/final_model_v2.cbm"
    saved = CatBoostClassifier().load_model(str(path))
    model = CatBoostClassifier(**saved.get_params())
    model.fit(x[train], y[train], cat_features=saved.get_cat_feature_indices())
    pv = model.predict_proba(x[validation])[:, 1]
    # Predefined grid, tie break toward fewer alerts. Do not tune on test.
    candidates = [operating_point(y[validation], pv, i / 100) for i in range(1, 100)]
    best = max(candidates, key=lambda x: (x["f1"], x["threshold"]))
    p = saved.predict_proba(x[test])[:, 1]
    actual = y[test].to_numpy()
    bins = pd.DataFrame(dict(bin=np.minimum((10*p).astype(int), 9), risk=p, late=actual))
    calibration = bins.groupby("bin").agg(n=("risk", "size"), predicted=("risk", "mean"),
                                          observed=("late", "mean")).reset_index()
    result = dict(validation_start=str(start), test_start=str(cutoff),
                  model_sha256=sha256(path.read_bytes()).hexdigest(),
                  train_n=int(train.sum()), validation_n=int(validation.sum()), test_n=int(test.sum()),
                  criterion="maximum validation F1, highest threshold on ties", validation=best,
                  tied_thresholds=[r["threshold"] for r in candidates if r["f1"] == best["f1"]],
                  test=[operating_point(actual, p, t) for t in sorted({.5, best['threshold']})],
                  test_mean_probability=float(p.mean()), test_base_rate=float(actual.mean()),
                  brier=float(brier_score_loss(actual, p)), log_loss=float(log_loss(actual, p)),
                  roc_auc=float(roc_auc_score(actual, p)), ap=float(average_precision_score(actual, p)),
                  ece10=float(np.average(abs(calibration.predicted-calibration.observed),
                                         weights=calibration.n)))
    out.mkdir(exist_ok=True, parents=True)
    (out / "risk.json").write_text(json.dumps(result, indent=2), encoding="utf-8")
    pd.DataFrame(candidates).to_csv(out / "validation.csv", index=False)
    calibration.to_csv(out / "calibration.csv", index=False)
    print(json.dumps(result, indent=2))
    return result


def plot(out):
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt

    cal = pd.read_csv(out / "calibration.csv")
    valid = pd.read_csv(out / "validation.csv")
    best = valid[valid.f1 == valid.f1.max()].iloc[-1]
    fig, (a, b) = plt.subplots(1, 2, figsize=(11,4.6), layout="constrained")
    for axis in (a, b):
        axis.set(xlim=(0,1), ylim=(0,1))
        axis.spines[["top","right"]].set_visible(False)
        axis.grid(alpha=.15)
    a.set_title("Выбор порога на валидации", weight="bold", loc="left", pad=15)
    for field, color in zip(("precision","recall","f1"), ("#143b5b","#018578","#c46727")):
        a.plot(valid.threshold, valid[field], color=color, label=field, lw=2)
    a.axvline(best.threshold, color="#555555", ls="--", lw=1)
    a.text(best.threshold+.02,.08,f"Порог {best.threshold:.2f}")
    a.legend(frameon=False, loc="lower left")
    a.set_xlabel("Порог предупреждения")
    b.set_title("Калибровка на тестовых рейсах", weight="bold", loc="left", pad=15)
    b.plot([0,1],[0,1],color="#8b9ba8",ls="--")
    b.scatter(cal.predicted,cal.observed,c="#018578",s=40+6*np.sqrt(cal.n), clip_on=False)
    for r in cal.itertuples():
        b.annotate(str(r.n), (r.predicted, r.observed), xytext=(3,8), textcoords="offset points")
    b.set(xlabel="Средняя вероятность в группе", ylabel="Доля задержек")
    b.text(.05,.92,"Подписи — число рейсов",color="#143b5b")
    fig.savefig(out/"risk.png",dpi=150)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parent)
    parser.add_argument("--out", type=Path, default=Path("risk_report"))
    args = parser.parse_args()
    evaluate(args.root, args.out)
    plot(args.out)

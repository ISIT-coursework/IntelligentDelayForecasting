"""Install the two prepared service trees and upgrade only known unmodified releases."""
from pathlib import Path
import argparse
import shutil
import hashlib
import tempfile

ROOT = Path(__file__).resolve().parent
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--projects", type=Path, default=ROOT.parent)
parser.add_argument("--check", action="store_true")
args = parser.parse_args()
projects = args.projects.resolve()
if projects.is_relative_to(ROOT):
    parser.error("Choose a parent directory outside the staging folder")

allowed = {
    "RegulationsRAG": {"src", "tests", "research", "prompts", "scripts", "configs", "data", "pyproject.toml",
                       "README.md", "IMPLEMENTATION_PLAN.md", ".gitignore", ".env.example",
                       "docker-compose.yml", "compose.services.yaml", "openapi.json", "Dockerfile", ".dockerignore"},
    "TruckDelayPrediction": {"ml_api", "tests", "examples", "requirements-api.txt",
                             "requirements-test.txt", "Dockerfile", ".dockerignore", "openapi.json",
                             "API.md", "evaluate_risk.py", "risk_report", "requirements-report.txt", "Models", "Experiments"},
}
previous_rag = {
    "src/rag/generation.py": ("fa4d83aa1235ed7773fd9794f058fb6b9bc372a84bfd5966043073c41bf0a048",
                               "79d47d14195e49191549c5e7726ff4ef4ce569cd7f4d3cbb0f4e0cf0a5f56fb3"),
    "src/rag/evaluation.py": ("eec899263e58e5985ae664e3c297f9b2a31f2149376f827f6e1061b4d20429c1",
                               "30d0e875c6625715c9f2cce7ba7bd579ae011d20dbdd255f5c8fc7be35ce803d"),
    "src/rag/pipeline.py": "36f01c43ad13bcaa2a25b3d07830d095f81d3259a6c7da35234dd0ffeb63c2de",
    "configs/B6_full.yaml": "366763129d138306421042f575850ea92a82db56ce6b6f7a2e22997d0abdbeab",
}
pending, upgrades, conflicts = {}, {}, []
for name, names in allowed.items():
    root = ROOT / name
    target = projects / name
    if not root.is_dir() or target.is_symlink() or target.resolve().parent != projects:
        parser.error(f"Check project path: {target}")
    for source in root.rglob("*"):
        rel = source.relative_to(root)
        if rel.parts[0] not in names or not source.is_file() or source.is_symlink():
            continue
        if any(s in {"__pycache__", "processed", ".env", ".pytest_cache"} for s in rel.parts):
            continue
        if rel.parts[0] in {"Models", "Experiments"} and rel.as_posix() not in (
                "Models/final_model_v2.cbm", "Experiments/train_v2.py"):
            continue
        dest = target / rel
        if not dest.resolve().is_relative_to(target.resolve()):
            parser.error(f"Unsafe destination: {dest}")
        if dest.exists():
            if dest.is_symlink() or not dest.is_file():
                conflicts.append(dest)
                continue
            current = dest.read_bytes()
            if current != source.read_bytes():
                digest = hashlib.sha256(current).hexdigest()
                if name == "RegulationsRAG" and digest in previous_rag.get(rel.as_posix(), ()):
                    upgrades[dest] = (source, digest)
                else:
                    conflicts.append(dest)
        else:
            pending[dest] = source

if conflicts:
    parser.error("No changes made. Conflicting files:\n" + "\n".join(map(str, conflicts)))
print(f"{len(pending)} new files, {len(upgrades)} version upgrades under {projects}")
if not args.check:
    for dest, source in pending.items():
        dest.parent.mkdir(parents=True, exist_ok=True)
        with dest.open("xb") as out, source.open("rb") as src:
            shutil.copyfileobj(src, out)
    for dest, (source, digest) in upgrades.items():
        with tempfile.NamedTemporaryFile(dir=dest.parent, delete=False) as out:
            tmp = Path(out.name)
        try:
            shutil.copy(source, tmp)
            if dest.is_symlink() or hashlib.sha256(dest.read_bytes()).hexdigest() != digest:
                parser.error(f"Changed during install: {dest}")
            tmp.replace(dest)
        finally:
            tmp.unlink(missing_ok=True)
    print("Both services installed. Local edits preserved.")

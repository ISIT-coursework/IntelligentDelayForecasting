"""One-time copy from the staging directory. Never replace existing files."""
import argparse
import shutil
from pathlib import Path

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("target", type=Path)
args = parser.parse_args()
root = Path(__file__).resolve().parents[1]
target = args.target.resolve()
if target.is_relative_to(root):
    parser.error("Choose a directory outside the source tree")
files = {}
for path in root.rglob("*"):
    rel = path.relative_to(root)
    if (not path.is_file() or path.is_symlink() or path.suffix == ".pyc" or
            any(t in {".git", ".idea", ".env", ".pytest_cache", "__pycache__", ".ruff_cache",
                      "processed"} or t.startswith(".venv") or t.endswith(".egg-info") for t in rel.parts)):
        continue
    if rel.parts[0] not in {"src", "tests", "scripts", "prompts", "configs", "results", "data",
                           "README.md", "IMPLEMENTATION_PLAN.md", "pyproject.toml", ".gitignore",
                           ".env.example", "docker-compose.yml", "compose.services.yaml", "Dockerfile", ".dockerignore", "openapi.json"}:
        continue
    dest = target / rel
    if not dest.resolve().is_relative_to(target):
        parser.error(f"Unsafe destination {dest}")
    if dest.exists():
        if not dest.is_file() or dest.read_bytes() != path.read_bytes():
            parser.error(f"File already exists with different content: {dest}")
    else:
        files[dest] = path

for dest, src in files.items():
    dest.parent.mkdir(parents=True, exist_ok=True)
    with dest.open("xb") as out, src.open("rb") as source:
        shutil.copyfileobj(source, out)
print(f"Copied {len(files)} files to {target}")

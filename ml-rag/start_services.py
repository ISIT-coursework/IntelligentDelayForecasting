"""Local Docker Desktop workflow. No external generation during startup."""
import argparse
import json
import subprocess
import sys
import time
from pathlib import Path
from urllib.request import urlopen

HERE = Path(__file__).resolve().parent


def run(cmd, cwd):
    subprocess.run(cmd, check=True, cwd=cwd)


def wait(port):
    for attempt in range(90):
        try:
            with urlopen(f"http://127.0.0.1:{port}/health", timeout=3) as reply:
                if json.load(reply)["status"] == "ok":
                    return
        except OSError as exc:
            if attempt == 89:
                raise RuntimeError(f"Health check failed on {port}") from exc
        time.sleep(2)
    raise RuntimeError(f"Service on {port} is not ready")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--projects", type=Path, default=HERE.parent)
    parser.add_argument("--local", action="store_true", help="Run both services directly from this checkout")
    parser.add_argument("--holdout-model", help="Run 50 held-out questions on one fixed :free model")
    parser.add_argument("--check", action="store_true", help="Only check file conflicts")
    parser.add_argument("--experiments", action="store_true", help="Run B0-B6 after startup")
    parser.add_argument("--full-context", action="store_true",
                        help="Use B6_full for the API and generation sample only")
    parser.add_argument("--stop", action="store_true")
    parser.add_argument("--generation-model", help="Explicit 20-query OpenRouter run on a fixed :free model")
    parser.add_argument("--pilot", action="store_true",
                        help="Run 20 B6_full requests with a fixed free model and prepare review.csv")
    parser.add_argument("--retry-pilot", action="store_true",
                        help="After 429 at 0/20, start a separate B6_full pilot on another free model")
    parser.add_argument("--resume", help="Resume a generation run inside the results directory")
    args = parser.parse_args()
    if args.holdout_model:
        if (not args.holdout_model.endswith(":free") or args.pilot or args.retry_pilot
                or args.generation_model or args.resume or args.experiments):
            parser.error("--holdout-model requires one :free ID and a separate run")
        args.full_context = True
    if args.retry_pilot:
        if args.resume or args.pilot or args.experiments:
            parser.error("--retry-pilot is separate from --pilot, --resume and --experiments")
        args.pilot = True
    if args.pilot:
        args.full_context = True
    if args.resume and not (args.generation_model or args.pilot):
        parser.error("--resume requires --generation-model or --pilot")
    if args.generation_model and not args.generation_model.endswith(":free"):
        parser.error("Specify an exact :free model ID")
    base = HERE if args.local else args.projects.resolve()
    rag = base / "RegulationsRAG"

    def compose(*cmd):
        env_args = []
        # Compose injects only variables declared explicitly in compose.services.yaml.
        if (HERE / ".env").exists():
            env_args += ["--env-file", str(HERE / ".env")]
        if (rag / ".env").exists():
            env_args += ["--env-file", str(rag / ".env")]
        files = ["-f", "docker-compose.yml", "-f", "compose.services.yaml"]
        if args.full_context:
            files.extend(["-f", str(HERE / "compose.full.yaml")])
        run(["docker", "compose", *env_args, *files, *cmd], rag)

    if args.stop:
        compose("down")
        return
    install = [sys.executable, "install_interfaces.py", "--projects", str(base)]
    if not args.local:
        run(install + ["--check"], HERE)
        if args.check:
            return
        run(install, HERE)
    elif args.check:
        compose("config", "--quiet")
        return
    run(["docker", "info", "--format", "{{.ServerVersion}}"], rag)
    compose("config", "--quiet")
    compose("build", "ml", "rag")
    compose("up", "-d", "qdrant", "ml")
    compose("run", "--rm", "--no-deps", "rag", "python", "scripts/wait_db.py")
    compose("stop", "rag")
    compose("run", "--rm", "--no-deps", "rag", "python", "scripts/ingest.py")
    compose("up", "-d", "--force-recreate", "--no-deps", "rag")
    wait(8001)
    wait(8000)
    run([sys.executable, "examples/check_services.py"], base / "TruckDelayPrediction")
    print("ML http://127.0.0.1:8001/docs    RAG http://127.0.0.1:8000/docs")
    if args.experiments or args.generation_model or args.pilot or args.holdout_model:
        # Keep only one pair of models in memory.
        compose("stop", "rag")
        try:
            if args.experiments:
                compose("run", "--rm", "--no-deps", "rag", "python", "scripts/run_suite.py")
            resume = ["--resume", args.resume] if args.resume else []
            if args.holdout_model:
                compose("run", "--rm", "--no-deps", "rag", "python", "scripts/holdout.py",
                        "--model", args.holdout_model)
            elif args.pilot:
                model = ["--model", args.generation_model] if args.generation_model else []
                script = "scripts/retry_pilot.py" if args.retry_pilot else "scripts/full_pilot.py"
                compose("run", "--rm", "--no-deps", "rag", "python", script, *model, *resume)
            elif args.generation_model:
                # generation_sample.py loads B6 explicitly. Override only this one-off container.
                mount = []
                if args.full_context:
                    config = rag / "configs" / "B6_full.yaml"
                    mount = ["-v", f"{config}:/service/configs/experiments/B6.yaml:ro"]
                compose("run", "--rm", "--no-deps", *mount, "rag", "python", "scripts/generation_sample.py",
                        "--model", args.generation_model, *resume)
        finally:
            compose("up", "-d", "--no-deps", "rag")
            wait(8000)


if __name__ == "__main__":
    try:
        main()
    except (OSError, RuntimeError, subprocess.CalledProcessError) as exc:
        raise SystemExit(str(exc))

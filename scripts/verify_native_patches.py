"""Replay pinned native mail patches in disposable repositories."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parents[1]
MANAGED_PATHS = {"internal", "cmd/server", "cmd/desktop", "go.mod", "go.sum"}
GIT_LOCATION_VARS = {
    "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
    "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
}


def git(repo, *args):
    result = subprocess.run(
        ["git", "-C", str(repo), "-c", "core.autocrlf=false", "-c", "core.longpaths=true", *args],
        capture_output=True,
        check=False,
        env={key: value for key, value in os.environ.items() if key.upper() not in GIT_LOCATION_VARS},
    )
    if result.returncode:
        detail = result.stderr.decode("utf-8", errors="replace").strip()
        raise ValueError(f"git {args[0]} failed ({result.returncode}): {detail}")
    return result.stdout


def changed_paths(repo, before, after, paths=()):
    return git(repo, "diff", "--name-only", "--no-renames", "-z", before, after, "--", *paths)


def tree_digest(repo, revision, paths):
    tree = git(repo, "ls-tree", "-r", "-z", "--full-tree", revision, "--", *paths)
    return hashlib.sha256(tree).hexdigest()


def require_same_tree(repo, before, after, paths, description):
    changed = changed_paths(repo, before, after, paths)
    if changed:
        names = changed.rstrip(b"\0").replace(b"\0", b"\n").decode("utf-8", errors="replace")
        raise ValueError(f"{description}:\n{names}")


def verify_series(repo, patch_dir, series, head, *, build=False):
    base = series["base"]
    scope = series["paths"]
    with tempfile.TemporaryDirectory(prefix="native-patches-") as temp:
        directory = Path(temp).resolve()
        replay = directory / "repo"
        hooks = directory / "hooks"
        replay.mkdir()
        hooks.mkdir()
        # A local alternate shares objects without a transport or writes to the source.
        objects = git(repo, "rev-parse", "--path-format=absolute", "--git-path", "objects").rstrip(b"\r\n")
        object_format = git(repo, "rev-parse", "--show-object-format").decode().strip()
        git(replay, "init", "--quiet", "--template=", f"--object-format={object_format}")
        (replay / ".git" / "objects" / "info" / "alternates").write_bytes(objects + b"\n")
        git(replay, "config", "--local", "core.hooksPath", str(hooks))
        git(replay, "checkout", "--detach", "--quiet", base)
        for entry in series["patches"]:
            name = entry["file"]
            patch = patch_dir / name
            digest = hashlib.sha256(patch.read_bytes()).hexdigest()
            if digest != entry["sha256"]:
                raise ValueError(f"{entry['id']}: SHA256 mismatch for {name}")
            git(
                replay, "-c", "user.name=Native Patch Verifier",
                "-c", "user.email=native-patches@localhost", "-c", "commit.gpgsign=false",
                "am", "--quiet", "--no-3way", "--keep-cr", "--whitespace=nowarn", str(patch),
            )
            applied = changed_paths(replay, "HEAD^", "HEAD")
            if not applied or applied != changed_paths(replay, "HEAD^", "HEAD", scope):
                raise ValueError(f"{entry['id']}: patch changes paths outside its managed scope")
            if tree_digest(replay, "HEAD", scope) != entry["tree_sha256"]:
                raise ValueError(f"{entry['id']}: replay differs from the recorded source tree")
            print(f"{entry['id']}: replayed {name}", flush=True)
        if series.get("track_head"):
            git(repo, "merge-base", "--is-ancestor", base, head)
            require_same_tree(replay, "HEAD", head, scope, "current native patch series is stale")
        if build:
            run_build(replay, directory, series)


def run_build(replay, directory, series):
    env = {**os.environ, "CGO_ENABLED": "1", "GOWORK": "off"}
    sqlite = json.loads(subprocess.check_output(
        ["go", "mod", "download", "-json", "github.com/mattn/go-sqlite3"], cwd=replay, env=env,
    ))
    include = directory / "include"
    include.mkdir()
    shutil.copyfile(Path(sqlite["Dir"]) / "sqlite3-binding.h", include / "sqlite3.h")
    env["CGO_CFLAGS"] = f'{env.get("CGO_CFLAGS", "")} -I "{include.as_posix()}"'.strip()
    binary = directory / ("WeKnora.exe" if os.name == "nt" else "WeKnora")
    subprocess.run(
        ["go", "build", "-mod=readonly", "-buildvcs=false", "-tags", "sqlite_fts5", "-o", str(binary), "./cmd/server"],
        cwd=replay,
        env=env,
        check=True,
    )
    print(f"{series['name']}: Core build passed", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--build", action="store_true", help="build Core after replaying each series")
    args = parser.parse_args()
    try:
        patch_dir = ROOT / "patches" / "native"
        manifest = json.loads((patch_dir / "series.json").read_text(encoding="utf-8"))
        if any(not series["paths"] or not series["patches"] for series in manifest):
            raise ValueError("each native series needs managed paths and at least one patch")
        if not any(series.get("track_head") and MANAGED_PATHS.issubset(series["paths"]) for series in manifest):
            raise ValueError("manifest must track all current managed paths against HEAD")
        names = [entry["file"] for series in manifest for entry in series["patches"]]
        if sorted(names) != sorted(path.name for path in patch_dir.glob("*.patch")):
            raise ValueError("manifest must list every patch file exactly once")
        head = git(ROOT, "rev-parse", "HEAD").decode().strip()
        for series in manifest:
            print(f"Replaying {series['name']} from {series['base']}", flush=True)
            verify_series(ROOT, patch_dir, series, head, build=args.build)
    except (KeyError, OSError, TypeError, ValueError, subprocess.CalledProcessError) as error:
        print(f"native patch verification failed: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())

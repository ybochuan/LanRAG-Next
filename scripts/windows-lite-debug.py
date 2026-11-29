#!/usr/bin/env python3
"""Build a test-only Windows Lite debugger from a frozen candidate's source."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import sys
import zipfile


def sha256(path):
    with path.open("rb") as file:
        return hashlib.file_digest(file, "sha256").hexdigest()


def checked_output(*args, cwd=None):
    return subprocess.check_output(args, cwd=cwd, text=True, encoding="utf-8").strip()


def restore_source(repo, candidate, output):
    manifest = json.loads((candidate / "manifest.json").read_text(encoding="utf-8"))
    head = manifest["head"]
    if checked_output("git", "rev-parse", head, cwd=repo) != head:
        raise ValueError("invalid frozen revision")
    archive = output / "head.zip"
    subprocess.run(["git", "archive", "--format=zip", "-o", str(archive), head], cwd=repo, check=True)
    source = output / "source"
    for path in (archive, candidate / "source/changed-files.zip"):
        with zipfile.ZipFile(path) as files:
            if files.testzip():
                raise ValueError("source archive checksum error")
            files.extractall(source)
    return source, manifest


def build(repo, candidate, output, cache):
    source, frozen = restore_source(repo, candidate, output)
    frozen_app = candidate / frozen["portable"]
    app = output / "LanRAG Lite"
    core = "LanRAG Desktop.exe"
    shutil.copytree(frozen_app, app, ignore=lambda path, _: {core} if Path(path) == frozen_app else set())
    cache.mkdir(parents=True, exist_ok=True)
    env = {k: v for k, v in os.environ.items() if k not in {"GOFLAGS", "CODEX_CLI_PATH"}}
    env.update(GOCACHE=str(cache), GOWORK="off", GOPROXY="off", CGO_ENABLED="1")
    module = "github.com/wailsapp/go-webview2"
    pin = checked_output("go", "list", "-mod=readonly", "-m", "-f", "{{.Version}}", module, cwd=source)
    if pin != "v1.0.22":
        raise ValueError("review the debug loader for the new WebView2 version")
    gomodcache = Path(checked_output("go", "env", "GOMODCACHE", cwd=source))
    cached_loader = gomodcache / f"{module}@{pin}"
    loader = cached_loader / "pkg/edge/create_env_go.go"
    original = loader.read_text(encoding="utf-8")
    anchor = "\te := &environmentCreatedHandler{environmentCompletedHandle}"
    if original.count(anchor) != 1:
        raise ValueError("unexpected WebView2 loader initialization")
    modified = original.replace('import (\n', 'import (\n\t"os"\n\t"strconv"\n', 1)
    modified = modified.replace(anchor, """\tif port, err := strconv.Atoi(os.Getenv("LANRAG_TEST_WEBVIEW2_PORT")); err == nil && port > 0 && port <= 65535 {
\t\tadditionalBrowserArgs += " --remote-debugging-address=127.0.0.1 --remote-debugging-port=" + strconv.Itoa(port)
\t}
""" + anchor)
    debug_loader = output / "go-webview2"
    shutil.copytree(cached_loader, debug_loader, copy_function=shutil.copyfile)
    patched = debug_loader / "pkg/edge/create_env_go.go"
    patched.write_text(modified, encoding="utf-8")
    modfile = output / "debug.mod"
    shutil.copyfile(source / "go.mod", modfile)
    shutil.copyfile(source / "go.sum", modfile.with_suffix(".sum"))
    subprocess.run(["go", "mod", "edit", f"-modfile={modfile}", f"-replace={module}={debug_loader.as_posix()}"],
                   cwd=source, env=env, check=True)

    sqlite = checked_output("go", "list", "-mod=readonly", "-m", "-f", "{{.Dir}}", "github.com/mattn/go-sqlite3", cwd=source)
    include = output / "include"
    include.mkdir()
    shutil.copyfile(Path(sqlite) / "sqlite3-binding.h", include / "sqlite3.h")
    env["CGO_CFLAGS"] = f'-I "{include.as_posix()}" -Wno-deprecated-declarations'
    handler = "github.com/Tencent/WeKnora/internal/handler"
    flags = (f"-H=windowsgui -X {handler}.Edition=lite -X {handler}.Version={frozen['build_version']} "
             f"-X {handler}.CommitID={frozen['head']} -X google.golang.org/protobuf/reflect/protoregistry.conflictPolicy=warn")
    subprocess.run(
        ["go", "build", "-mod=readonly", "-trimpath", f"-modfile={modfile}",
         "-tags", "desktop,sqlite_fts5,production", "-ldflags", flags,
         "-o", str(app / core), "./cmd/desktop"],
        cwd=source, env=env, check=True,
    )
    manifest = {
        "base_candidate": frozen["id"], "head": frozen["head"],
        "purpose": "test-only WebView2 debugging",
        "core_frozen_sha256": frozen["binary_sha256"][core], "core_debug_sha256": sha256(app / core),
        "loader": f"{module}@{pin}", "loader_sha256": sha256(loader), "debug_loader_sha256": sha256(patched),
    }
    (output / "debug-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    files = sorted(path for path in app.rglob("*") if path.is_file())
    with (output / "SHA256SUMS.txt").open("w", encoding="utf-8", newline="\n") as sums:
        for path in files:
            relative = path.relative_to(app)
            digest = sha256(path)
            if relative != Path(core) and digest != sha256(frozen_app / relative):
                raise ValueError(f"frozen payload difference: {relative}")
            sums.write(f"{digest}  {path.relative_to(output).as_posix()}\n")
    print(f"Debug payload built and hashed: {len(files)} files", flush=True)


def launch(output, candidate, run, port, codex_cli):
    app = output / "LanRAG Lite"
    core = app / "LanRAG Desktop.exe"
    debug = json.loads((output / "debug-manifest.json").read_text(encoding="utf-8"))
    frozen = json.loads((candidate / "manifest.json").read_text(encoding="utf-8"))
    if debug["base_candidate"] != frozen["id"] or sha256(core) != debug["core_debug_sha256"]:
        raise ValueError("debug payload does not match its manifest")
    if not 1024 <= port < 65536:
        raise ValueError("choose an unprivileged loopback port")
    with socket.socket() as probe:
        probe.setsockopt(socket.SOL_SOCKET, socket.SO_EXCLUSIVEADDRUSE, 1)
        probe.bind(("127.0.0.1", port))
    run.mkdir(parents=True)
    shutil.copytree(candidate / "snapshots/shared", run / "profile")
    env = {
        k: v for k, v in os.environ.items()
        if not k.startswith(("AGENTRAG_", "WEBVIEW2_")) and k != "CODEX_CLI_PATH"
    }
    env.update(LOCALAPPDATA=str(run / "profile"), LANRAG_TEST_WEBVIEW2_PORT=str(port))
    if codex_cli:
        if not codex_cli.is_absolute() or not codex_cli.is_file() or codex_cli.name.lower() != "codex.exe":
            raise ValueError("pass an absolute path to the explicitly selected codex.exe")
        env["CODEX_CLI_PATH"] = str(codex_cli.resolve(strict=True))
    with (run / "private.log").open("wb") as log:
        result = subprocess.run([str(app / "LanRAG Lite.exe")], cwd=app, env=env, stdout=log, stderr=log)
    return result.returncode


def main():
    if sys.platform != "win32":
        raise ValueError("Windows diagnostic build only")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("build", "launch"))
    parser.add_argument("--candidate", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--cache", type=Path)
    parser.add_argument("--run", type=Path)
    parser.add_argument("--port", type=int)
    parser.add_argument("--codex-cli", type=Path)
    args = parser.parse_args()
    candidate = args.candidate.resolve(strict=True)
    output = args.output.resolve()
    if output == candidate or candidate in output.parents:
        raise ValueError("choose an output directory outside the frozen candidate")
    if args.mode == "build":
        output.mkdir(parents=True)
        cache = args.cache.resolve() if args.cache else output / "go-cache"
        build(Path(__file__).resolve().parents[1], candidate, output, cache)
        return 0
    if args.run is None or args.port is None:
        parser.error("launch requires --run and --port")
    run = args.run.resolve()
    if run == candidate or candidate in run.parents:
        raise ValueError("choose a run directory outside the frozen candidate")
    return launch(output, candidate, run, args.port, args.codex_cli)


if __name__ == "__main__":
    raise SystemExit(main())

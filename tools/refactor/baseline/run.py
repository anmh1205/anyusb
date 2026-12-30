"""Run the real CLI list command handler and local API without starting a daemon."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

base = Path(__file__).resolve().parent
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("checkout", type=Path, help="fresh writable, unmodified source checkout")
parser.add_argument("--mutation-control", action="store_true",
                    help="change the expected ready port and require that exact assertion to fail")
args = parser.parse_args()
target = args.checkout.resolve()
manifest = base / "fixture.json"
fixture = json.loads(manifest.read_bytes())
revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=target, text=True).strip()
print(f"revision={revision} manifest_sha256={hashlib.sha256(manifest.read_bytes()).hexdigest()}", flush=True)
if not (target / "cli/main.go").is_file() or fixture["schema"] != "anyusb.w00/1":
    sys.exit("expected an AnyUSB checkout and compatible fixture")
env = dict(os.environ, GOPROXY="off", GOTOOLCHAIN="local", GOWORK="off", GOENV="off",
           ANYUSB_BASELINE_MANIFEST=str(manifest))
with tempfile.TemporaryDirectory(prefix="anyusb-w00-") as tmp:
    tmp = Path(tmp)
    probe = (base / "journey.gotxt").read_text()
    if args.mutation_control:
        old = 'observe("ready", []string{v.Binding})'
        if probe.count(old) != 1:
            sys.exit("negative control no longer matches assertion")
        probe = probe.replace(old, 'observe("ready", []string{"wrong-expected-port"})')
    (tmp / "journey.go").write_text(probe)
    overlay = tmp / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(target / "cli/w00_offline_test.go"): str(tmp / "journey.go")}}))
    cmd = ["go", "test", "-count=1", "-mod=readonly", "-v", "-overlay", str(overlay),
           "./cli", "-run", "^TestOfflineW00Journey$"]
    run = subprocess.run(cmd, cwd=target, env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    print(run.stdout, end="")
    names = [f'TestOfflineW00Journey/{c["name"]}' for c in fixture["cases"]]
    if args.mutation_control:
        if run.returncode == 0 or "wrong-expected-port" not in run.stdout or not all("--- FAIL: "+n in run.stdout for n in names):
            sys.exit("negative control did not produce both expected failures")
        print("CONTROL: wrong expected port detected in both independently prepared inventories")
    elif run.returncode or not all("--- PASS: "+n in run.stdout for n in names):
        sys.exit("baseline failed or required cases did not run")

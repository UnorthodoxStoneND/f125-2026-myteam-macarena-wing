"""Build and test the optional More Engine Suppliers launcher helper."""
from pathlib import Path
from hashlib import sha256
import json, os, subprocess

root = Path(__file__).resolve().parents[1]
env = os.environ.copy()
env.update(GOPATH=str(root/'.deps/go'), GOMODCACHE=str(root/'.deps/go-mod'),
           GOCACHE=str(root/'.verify/go-cache'), GOTMPDIR=str(root/'.verify/go-tmp'))
Path(env['GOTMPDIR']).mkdir(parents=True, exist_ok=True)
(root/'bin').mkdir(exist_ok=True)
subprocess.run(['go', 'test', './helper'], cwd=root, env=env, check=True)
subprocess.run(['go', 'build', '-trimpath', '-buildvcs=false', '-o', 'bin/mes-wing-helper.exe', './helper'],
               cwd=root, env=env, check=True)
report = {'status': 'pass', 'helper_sha256': sha256((root/'bin/mes-wing-helper.exe').read_bytes()).hexdigest()}
(root/'.verify/helper-validation.json').write_text(json.dumps(report, indent=2)+'\n', encoding='utf-8')

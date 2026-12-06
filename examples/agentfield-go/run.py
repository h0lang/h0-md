"""Rebuild a locked AgentField consumer and execute the local model-free replay."""
import argparse
from dataclasses import asdict
import hashlib
import json
import os
from pathlib import Path
import shutil
import sys

from winjob import run
from drive_fixture import owned_drive_fixture, timeout_cleanup_regression, reservation_regression, unicode_ownership_regression, stacked_foreign_regression

def main():
    ap=argparse.ArgumentParser()
    ap.add_argument('--go', required=True, type=Path)
    ap.add_argument('--native', required=True, type=Path)
    ap.add_argument('--out', required=True, type=Path)
    args=ap.parse_args()
    if os.name != 'nt' or sys.version_info < (3, 10):
        raise SystemExit('This recording requires Windows and Python 3.10 or newer')
    for label, path in [('Go', args.go), ('native', args.native)]:
        if not path.is_absolute() or path.suffix.lower() != '.exe':
            raise SystemExit(label+' path must be absolute and end in .exe')
    with args.native.open('rb') as native_input:
        raw=native_input.read(160257)
    if len(raw)!=160256 or hashlib.sha256(raw).hexdigest()!='3d48841c2fda4c2184e14bcb7cd4ee6866b88d0c9fc2c307cef8f00a3ea4fe86':
        raise SystemExit('Native size or SHA256 differs from released Windows v0.1.3')
    out=args.out.resolve();out.mkdir(parents=True,exist_ok=False)
    source=out/'source';source.mkdir()
    verified=out/'verified native';verified.mkdir()
    native=verified/'h0-md.exe';native.write_bytes(raw)
    package=Path(__file__).resolve().parent
    names=['main.go','native_windows.go','main_test.go','native_windows_test.go','go.mod','go.sum','verify.py','winjob.py','drive_fixture.py','run.py','test_native_input.py']
    for name in names:shutil.copyfile(package/name,source/name)
    temp=out/'tmp';temp.mkdir()
    env={k:v for k,v in os.environ.items() if k.upper() in ['SYSTEMROOT','WINDIR','COMSPEC']}
    env.update(GOENV='off',GOTOOLCHAIN='local',GOWORK='off',CGO_ENABLED='0',
               GOPATH=str(out/'gopath'),GOMODCACHE=str(out/'gopath/pkg/mod'),GOCACHE=str(out/'gocache'),
               GOTMPDIR=str(temp),TEMP=str(temp),TMP=str(temp),GOPROXY='https://proxy.golang.org',
               GOSUMDB='sum.golang.org',PATH=str(args.go.parent)+os.pathsep+str(Path(os.environ['SystemRoot'])/'System32'))
    runtime_env={k:v for k,v in env.items() if k.upper() in ['SYSTEMROOT','WINDIR','TEMP','TMP']}
    commands=[('go-version',[str(args.go),'version'],env),
              ('download',[str(args.go),'mod','download'],env),
              ('verify-modules',[str(args.go),'mod','verify'],env),
              ('native-input-control',[sys.executable,'-B',str(source/'test_native_input.py'),'--runner',str(source/'run.py'),'--go',str(args.go),'--out',str(out/'native input control')],runtime_env),
              ('guard-tests',[str(args.go),'test','-mod=readonly','-v','.'],dict(env,H0_NATIVE_PATH=str(native))),
              ('build',[str(args.go),'build','-mod=readonly','-trimpath','-o',str(source/'replay.exe'),'.'],env),
              ('runtime',[str(source/'replay.exe'),str(native),str(out/'observed-results.json')],runtime_env),
              ('independent-verification',[sys.executable,'-B','-O',str(source/'verify.py'),str(out/'observed-results.json')],runtime_env)]
    jobs=[]
    for label,cmd,command_env in commands:
        with (out/(label+'.stdout.log')).open('xb') as stdout,(out/(label+'.stderr.log')).open('xb') as stderr:
            if label=='guard-tests':
                reservation=reservation_regression(out/'drive reservation control',raw,source/'drive_fixture.py')
                print(json.dumps({'drive_reservation_control':reservation}),flush=True)
                ownership=unicode_ownership_regression(out/'drive unicode ownership control',raw)
                print(json.dumps({'drive_unicode_ownership_control':ownership}),flush=True)
                stack=stacked_foreign_regression(out/'drive stacked foreign control',raw)
                print(json.dumps({'drive_stacked_foreign_control':stack}),flush=True)
                proof=timeout_cleanup_regression(out/'drive timeout control',raw,source/'drive_fixture.py')
                print(json.dumps({'drive_timeout_cleanup_control':proof}),flush=True)
                with owned_drive_fixture(out/'guard test drive',raw) as fixture:
                    result=run(cmd,cwd=source,env=dict(command_env,**fixture),stdout=stdout,stderr=stderr,timeout=240)
            else:
                result=run(cmd,cwd=source,env=command_env,stdout=stdout,stderr=stderr,timeout=240)
        record=dict(label=label,**asdict(result));jobs.append(record)
        (out/'command-jobs.json').write_text(json.dumps(jobs,indent=2),encoding='utf-8')
        print(json.dumps(record),flush=True)
        if result.returncode or result.timed_out:raise RuntimeError(record)
        if label=='go-version' and (out/'go-version.stdout.log').read_text().strip()!='go version go1.24.13 windows/amd64':
            raise RuntimeError('Use Go 1.24.13 Windows amd64 for this recording')
    for name in names:
        if (source/name).read_bytes()!=(package/name).read_bytes():raise RuntimeError('Executed source changed: '+name)
    if (out/'runtime.stderr.log').read_bytes():raise RuntimeError('Unexpected SDK replay stderr')
    print((out/'independent-verification.stdout.log').read_text(encoding='utf-8'),flush=True)

if __name__=='__main__':
    main()

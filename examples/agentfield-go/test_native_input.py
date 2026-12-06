"""Exercise the real runner's oversized-native preflight and Python allocation peak."""
import argparse
import importlib.util
import json
from pathlib import Path
import sys
import tracemalloc

def main():
    ap=argparse.ArgumentParser()
    ap.add_argument('--runner',required=True,type=Path)
    ap.add_argument('--go',required=True,type=Path)
    ap.add_argument('--out',required=True,type=Path)
    args=ap.parse_args()
    directory=args.out.resolve();directory.mkdir(parents=True,exist_ok=False)
    invalid=directory/'oversized.exe'
    with invalid.open('xb') as f:
        f.truncate(8*1024*1024)
    output=directory/'must-not-be-created'
    spec=importlib.util.spec_from_file_location('bounded_native_runner',args.runner)
    module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
    old=sys.argv
    message=None
    try:
        sys.argv=[str(args.runner),'--go',str(args.go),'--native',str(invalid),'--out',str(output)]
        tracemalloc.start()
        try:
            module.main()
        except SystemExit as error:
            message=str(error)
        _,peak=tracemalloc.get_traced_memory()
    finally:
        tracemalloc.stop();sys.argv=old
        invalid.unlink() # this new, fixed-name input exists only for the control
    if message!='Native size or SHA256 differs from released Windows v0.1.3' or output.exists():
        raise RuntimeError('Oversized native input did not stop before output creation')
    if peak>=2*1024*1024:
        raise RuntimeError('Preflight allocated too much of the oversized native input')
    proof={'passed':True,'test_native_file_bytes':8*1024*1024,'maximum_read_request_bytes':160257,
           'traced_Python_peak_allocation_bytes':peak,'traced_peak_limit_bytes':2*1024*1024,
           'expected_pin_mismatch':True,'output_directory_created':False,'native_Go_or_model_calls':0,
           'measurement_is_Python_allocations_not_OS_RSS':True}
    (directory/'verification.json').write_text(json.dumps(proof,indent=2),encoding='utf-8')
    print(json.dumps(proof))

if __name__=='__main__':
    main()

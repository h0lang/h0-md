"""Own a disposable DOS drive alias outside the child job that exercises it."""
from contextlib import contextmanager
import ctypes
from dataclasses import asdict
import json
import os
from pathlib import Path
import sys
import time

kernel=ctypes.WinDLL('kernel32',use_last_error=True)
kernel.GetLogicalDrives.argtypes=[]
kernel.GetLogicalDrives.restype=ctypes.c_uint32
kernel.QueryDosDeviceW.argtypes=[ctypes.c_wchar_p,ctypes.c_wchar_p,ctypes.c_uint32]
kernel.QueryDosDeviceW.restype=ctypes.c_uint32
kernel.DefineDosDeviceW.argtypes=[ctypes.c_uint32,ctypes.c_wchar_p,ctypes.c_wchar_p]
kernel.DefineDosDeviceW.restype=ctypes.c_int

def query(drive):
    buf=ctypes.create_unicode_buffer(32768)
    if kernel.QueryDosDeviceW(drive,buf,len(buf)):
        return buf.value
    error=ctypes.get_last_error()
    if error==2:
        return None
    raise ctypes.WinError(error)

def define(flags,drive,target):
    if not kernel.DefineDosDeviceW(flags,drive,target):
        raise ctypes.WinError(ctypes.get_last_error())

def raw(path):
    return '\\??\\'+str(path)

def cleanup(drive,original,replacement):
    current=query(drive)
    if current is not None:
        allowed={raw(original).casefold(),raw(replacement).casefold()}
        if current.casefold() not in allowed:
            raise RuntimeError('Test mapping changed outside owned fixtures; left untouched')
        define(15,drive,current) # exact raw-target removal, no broadcast
    if query(drive) is not None:
        raise RuntimeError('Another mapping is present after owned cleanup; left untouched')
    return {'drive':drive,'exact_owned_target_or_absence_checked':True,'mapping_absent_after_cleanup':True}

@contextmanager
def owned_drive_fixture(directory,native):
    directory=Path(directory).resolve()
    directory.mkdir(parents=True,exist_ok=False)
    original=directory/'original';replacement=directory/'replacement'
    original.mkdir();replacement.mkdir()
    (original/'h0-md.exe').write_bytes(Path(native).read_bytes())
    (replacement/'h0-md.exe').write_bytes(b'unverified replacement')
    mask=kernel.GetLogicalDrives()
    if not mask:
        raise ctypes.WinError(ctypes.get_last_error())
    drive=next((letter+':' for letter in 'ZYXWVUT' if not mask&(1<<(ord(letter)-ord('A')))),None)
    if drive is None:
        raise RuntimeError('No unused drive letter for the owned regression fixture')
    if query(drive) is not None:
        raise RuntimeError('Selected drive acquired another mapping; left untouched')
    # Parent finally is installed before creation and survives termination of the child job.
    try:
        cleanup(drive,original,replacement) # absent-mapping control
        define(9,drive,raw(original))
        yield {'H0_TEST_DRIVE':drive,'H0_TEST_ORIGINAL':str(original),'H0_TEST_REPLACEMENT':str(replacement)}
    finally:
        proof=cleanup(drive,original,replacement)
        (directory/'cleanup-verification.json').write_text(json.dumps(proof,indent=2),encoding='utf-8')

def timeout_cleanup_regression(directory,native,child_script):
    from winjob import run
    directory=Path(directory).resolve()
    directory.mkdir(parents=True,exist_ok=False)
    temp=directory/'tmp';temp.mkdir()
    env={k:v for k,v in os.environ.items() if k.upper() in ['SYSTEMROOT','WINDIR']}
    env.update(TEMP=str(temp),TMP=str(temp))
    with (directory/'child.stdout.log').open('xb') as out,(directory/'child.stderr.log').open('xb') as err:
        with owned_drive_fixture(directory/'drive',native) as fixture:
            result=run([sys.executable,'-B',str(child_script),'--hold-owned-drive'],cwd=directory,
                       env=dict(env,**fixture),stdout=out,stderr=err,timeout=1)
    record=asdict(result)
    if not result.timed_out or result.returncode!=124 or result.active_processes_after_cleanup!=0:
        raise RuntimeError('Owned child did not reach the expected timeout and cleanup state')
    if b'replacement-mapped' not in (directory/'child.stdout.log').read_bytes():
        raise RuntimeError('Child did not remap the drive before termination')
    cleanup_proof=json.loads((directory/'drive/cleanup-verification.json').read_bytes())
    proof={'passed':True,'job':record,'child_remapped_before_job_termination':True,
           'mapping_cleanup_performed_by_parent_outside_terminated_job':True,
           'cleanup':cleanup_proof,'native_or_model_calls':0}
    (directory/'verification.json').write_text(json.dumps(proof,indent=2),encoding='utf-8')
    return proof

if __name__=='__main__':
    if sys.argv[1:]!=['--hold-owned-drive']:
        raise SystemExit('This helper is invoked by run.py')
    drive=os.environ['H0_TEST_DRIVE'];original=os.environ['H0_TEST_ORIGINAL'];replacement=os.environ['H0_TEST_REPLACEMENT']
    current=query(drive)
    if current is None or current.casefold()!=raw(original).casefold():
        raise SystemExit('Parent-owned fixture not established')
    define(15,drive,current)
    define(9,drive,raw(replacement))
    print('replacement-mapped',flush=True)
    time.sleep(60) # deliberately killed by the owning parent's one-second job timeout

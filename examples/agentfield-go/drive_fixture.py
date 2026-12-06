"""Own a disposable DOS drive alias outside the child job that exercises it."""
from contextlib import contextmanager
import ctypes
from concurrent.futures import ThreadPoolExecutor
from dataclasses import asdict
import json
import os
from pathlib import Path
import sys
import threading
import time

kernel=ctypes.WinDLL('kernel32',use_last_error=True)
kernel.GetLogicalDrives.argtypes=[]
kernel.GetLogicalDrives.restype=ctypes.c_uint32
kernel.QueryDosDeviceW.argtypes=[ctypes.c_wchar_p,ctypes.c_wchar_p,ctypes.c_uint32]
kernel.QueryDosDeviceW.restype=ctypes.c_uint32
kernel.DefineDosDeviceW.argtypes=[ctypes.c_uint32,ctypes.c_wchar_p,ctypes.c_wchar_p]
kernel.DefineDosDeviceW.restype=ctypes.c_int
kernel.CreateMutexW.argtypes=[ctypes.c_void_p,ctypes.c_int,ctypes.c_wchar_p]
kernel.CreateMutexW.restype=ctypes.c_void_p
kernel.WaitForSingleObject.argtypes=[ctypes.c_void_p,ctypes.c_uint32]
kernel.WaitForSingleObject.restype=ctypes.c_uint32
kernel.ReleaseMutex.argtypes=[ctypes.c_void_p]
kernel.ReleaseMutex.restype=ctypes.c_int
kernel.CloseHandle.argtypes=[ctypes.c_void_p]
kernel.CloseHandle.restype=ctypes.c_int
MUTEX_NAME='Global\\H0AgentFieldOwnedDriveFixtureReservation-v1'

@contextmanager
def drive_reservation():
    handle=kernel.CreateMutexW(None,False,MUTEX_NAME)
    if not handle:
        raise ctypes.WinError(ctypes.get_last_error())
    owned=False
    deadline=time.monotonic()+300
    try:
        while True:
            result=kernel.WaitForSingleObject(handle,1000)
            if result in (0,128):
                owned=True
                break
            if result!=258:
                raise ctypes.WinError(ctypes.get_last_error())
            if time.monotonic()>=deadline:
                raise RuntimeError('Another replay holds the drive reservation; no mapping allocated')
        yield
    finally:
        try:
            if owned and not kernel.ReleaseMutex(handle):
                raise ctypes.WinError(ctypes.get_last_error())
        finally:
            kernel.CloseHandle(handle)

def query_targets(drive):
    buf=ctypes.create_unicode_buffer(32768)
    count=kernel.QueryDosDeviceW(drive,buf,len(buf))
    if count:
        return [target for target in buf[:count].split('\0') if target]
    error=ctypes.get_last_error()
    if error==2:
        return []
    raise ctypes.WinError(error)

def query(drive):
    targets=query_targets(drive)
    return targets[0] if targets else None

def define(flags,drive,target):
    if not kernel.DefineDosDeviceW(flags,drive,target):
        raise ctypes.WinError(ctypes.get_last_error())

def raw(path):
    return '\\??\\'+str(path)

def cleanup(drive,original,replacement):
    allowed={raw(original),raw(replacement)}
    before=query_targets(drive)
    foreign=[target for target in before if target not in allowed]
    for target in before:
        if target in allowed and target in query_targets(drive):
            define(15,drive,target) # remove the exact owned entry even below a foreign current target
    after=query_targets(drive)
    if any(target in allowed for target in after):
        raise RuntimeError('Owned entries remain in the drive mapping stack')
    if [target for target in after if target not in allowed]!=foreign:
        raise RuntimeError('Foreign mapping stack changed during cleanup; no further removal attempted')
    return {'drive':drive,'exact_owned_target_or_absence_checked':True,
            'full_mapping_stack_inspected':True,'owned_entries_removed':True,
            'foreign_entries_preserved':True,'foreign_entries':len(foreign),
            'mapping_absent_after_cleanup':not after}

@contextmanager
def owned_drive_fixture(directory,native_bytes):
    directory=Path(directory).resolve()
    directory.mkdir(parents=True,exist_ok=False)
    original=directory/'original';replacement=directory/'replacement'
    original.mkdir();replacement.mkdir()
    (original/'h0-md.exe').write_bytes(native_bytes)
    (replacement/'h0-md.exe').write_bytes(b'unverified replacement')
    # The same named reservation covers allocation, use and cleanup across output directories.
    with drive_reservation():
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
            proof['named_reservation_held_through_cleanup']=True
            (directory/'cleanup-verification.json').write_text(json.dumps(proof,indent=2),encoding='utf-8')

def reservation_regression(directory,native_bytes,child_script):
    from winjob import run
    directory=Path(directory).resolve();directory.mkdir(parents=True,exist_ok=False)
    temp=directory/'tmp';temp.mkdir()
    env={k:v for k,v in os.environ.items() if k.upper() in ['SYSTEMROOT','WINDIR']}
    env.update(TEMP=str(temp),TMP=str(temp))
    with drive_reservation():
        with (directory/'probe.stdout.log').open('xb') as out,(directory/'probe.stderr.log').open('xb') as err:
            result=run([sys.executable,'-B',str(child_script),'--probe-reservation'],cwd=directory,
                       env=env,stdout=out,stderr=err,timeout=10)
    if result.returncode or result.timed_out or result.active_processes_after_cleanup:
        raise RuntimeError('Cross-process reservation probe failed')
    if (directory/'probe.stdout.log').read_bytes().strip()!=b'reservation-blocked':
        raise RuntimeError('A separate process entered the held reservation')
    barrier=threading.Barrier(2)
    state_lock=threading.Lock()
    state={'active':0,'maximum':0}
    def owner(number):
        barrier.wait(timeout=10)
        with owned_drive_fixture(directory/('owner-'+str(number)),native_bytes) as fixture:
            with state_lock:
                state['active']+=1;state['maximum']=max(state['maximum'],state['active'])
            try:
                time.sleep(0.15)
                if query(fixture['H0_TEST_DRIVE'])!=raw(fixture['H0_TEST_ORIGINAL']):
                    raise RuntimeError('Concurrent owner retargeted another fixture')
            finally:
                with state_lock:
                    state['active']-=1
        return json.loads((directory/('owner-'+str(number))/'cleanup-verification.json').read_bytes())
    with ThreadPoolExecutor(max_workers=2) as pool:
        futures=[pool.submit(owner,i) for i in range(2)]
        cleaned=[future.result() for future in futures]
    if state['maximum']!=1 or not all(p['mapping_absent_after_cleanup'] for p in cleaned):
        raise RuntimeError('Concurrent fixture ownership overlapped or leaked')
    proof={'passed':True,'separate_process_blocked_by_held_named_mutex':True,
           'probe_job':asdict(result),'concurrent_thread_owners_with_distinct_output_directories':2,
           'maximum_simultaneous_mapping_owners':state['maximum'],'cleanup':cleaned,
           'two_complete_SDK_replay_processes_tested':False,'native_or_model_calls':0}
    (directory/'verification.json').write_text(json.dumps(proof,indent=2),encoding='utf-8')
    return proof

def unicode_ownership_regression(directory,native_bytes):
    directory=Path(directory).resolve();directory.mkdir(parents=True,exist_ok=False)
    foreign=directory/'Strasse'/'original';foreign.mkdir(parents=True)
    drive=None;preserved=False
    # Keep unrelated cooperating fixtures out while this test simulates an outside remap.
    with drive_reservation():
        try:
            with owned_drive_fixture(directory/'Straße',native_bytes) as fixture:
                drive=fixture['H0_TEST_DRIVE'];original=fixture['H0_TEST_ORIGINAL']
                if raw(original)==raw(foreign) or raw(original).casefold()!=raw(foreign).casefold():
                    raise ValueError('Unicode collision precondition not established')
                if os.path.samefile(original,foreign):
                    raise ValueError('The two Windows fixture directories are not distinct')
                current=query(drive)
                if current!=raw(original):
                    raise ValueError('Owned original target not established')
                define(15,drive,current)
                define(9,drive,raw(foreign))
            if drive is None or query(drive)!=raw(foreign):
                raise RuntimeError('Fixture cleanup removed the distinct Unicode target')
            preserved=True
        finally:
            if drive is not None:
                current=query(drive)
                if current is not None:
                    if current!=raw(foreign):
                        raise RuntimeError('Unexpected mapping during Unicode-control cleanup; left untouched')
                    # This outer control created the foreign-to-fixture mapping and owns its removal.
                    define(15,drive,current)
                if query(drive) is not None:
                    raise RuntimeError('Unicode-control mapping remained after exact cleanup')
    if not preserved:
        raise RuntimeError('Unicode target preservation was not observed')
    proof={'passed':True,'distinct_Windows_directories_with_equal_Unicode_casefold':True,
           'fixture_preserved_non_owned_raw_target':True,
           'outer_control_removed_only_its_exact_simulated_foreign_target':True,
           'mapping_absent_after_final_cleanup':True,'native_or_model_calls':0}
    (directory/'verification.json').write_text(json.dumps(proof,indent=2),encoding='utf-8')
    return proof

def stacked_foreign_regression(directory,native_bytes):
    directory=Path(directory).resolve();directory.mkdir(parents=True,exist_ok=False)
    foreign=directory/'foreign';foreign.mkdir()
    drive=None;owned=set();preserved=False;removed=False
    with drive_reservation():
        try:
            with owned_drive_fixture(directory/'owned',native_bytes) as fixture:
                drive=fixture['H0_TEST_DRIVE']
                original=raw(fixture['H0_TEST_ORIGINAL'])
                owned={original,raw(fixture['H0_TEST_REPLACEMENT']),raw(foreign)}
                define(9,drive,raw(foreign)) # stack without removing the owned original first
                stack=query_targets(drive)
                if not stack or stack[0]!=raw(foreign) or original not in stack[1:]:
                    raise RuntimeError('Foreign-over-owned mapping stack not established')
            if query_targets(drive)!=[raw(foreign)]:
                raise RuntimeError('Owned entry remained below foreign mapping or foreign entry changed')
            preserved=True
            define(15,drive,raw(foreign))
            if query_targets(drive):
                raise RuntimeError('Removing foreign control entry exposed a stale fixture mapping')
            removed=True
        finally:
            if drive is not None:
                for target in query_targets(drive):
                    if target in owned and target in query_targets(drive):
                        define(15,drive,target)
                if query_targets(drive):
                    raise RuntimeError('Unexpected external mapping left untouched after stack control')
    proof={'passed':preserved and removed,'foreign_entry_stacked_above_owned_entry':True,
           'fixture_owned_entry_removed_below_foreign_current_mapping':True,
           'foreign_current_mapping_preserved':True,'removing_foreign_control_entry_exposed_no_stale_fixture':True,
           'mapping_absent_after_final_cleanup':True,'native_or_model_calls':0}
    (directory/'verification.json').write_text(json.dumps(proof,indent=2),encoding='utf-8')
    return proof

def timeout_cleanup_regression(directory,native_bytes,child_script):
    from winjob import run
    directory=Path(directory).resolve()
    directory.mkdir(parents=True,exist_ok=False)
    temp=directory/'tmp';temp.mkdir()
    env={k:v for k,v in os.environ.items() if k.upper() in ['SYSTEMROOT','WINDIR']}
    env.update(TEMP=str(temp),TMP=str(temp))
    with (directory/'child.stdout.log').open('xb') as out,(directory/'child.stderr.log').open('xb') as err:
        with owned_drive_fixture(directory/'drive',native_bytes) as fixture:
            result=run([sys.executable,'-B',str(child_script),'--hold-owned-drive'],cwd=directory,
                       env=dict(env,**fixture),stdout=out,stderr=err,timeout=5)
    record=asdict(result)
    if not result.timed_out or result.returncode!=124 or result.active_processes_after_cleanup!=0:
        raise RuntimeError('Owned child did not reach the expected timeout and cleanup state')
    if b'replacement-mapped' not in (directory/'child.stdout.log').read_bytes():
        raise RuntimeError('Child did not remap the drive before termination')
    cleanup_proof=json.loads((directory/'drive/cleanup-verification.json').read_bytes())
    if not cleanup_proof['mapping_absent_after_cleanup']:
        raise RuntimeError('Timeout control did not establish an absent drive mapping')
    proof={'passed':True,'job':record,'child_remapped_before_job_termination':True,
           'mapping_cleanup_performed_by_parent_outside_terminated_job':True,
           'cleanup':cleanup_proof,'native_or_model_calls':0}
    (directory/'verification.json').write_text(json.dumps(proof,indent=2),encoding='utf-8')
    return proof

if __name__=='__main__':
    if sys.argv[1:]==['--probe-reservation']:
        handle=kernel.CreateMutexW(None,False,MUTEX_NAME)
        if not handle:
            raise ctypes.WinError(ctypes.get_last_error())
        try:
            result=kernel.WaitForSingleObject(handle,0)
            if result in (0,128):
                kernel.ReleaseMutex(handle)
                raise SystemExit('unexpectedly acquired the held reservation')
            if result!=258:
                raise ctypes.WinError(ctypes.get_last_error())
            print('reservation-blocked',flush=True)
        finally:
            kernel.CloseHandle(handle)
        raise SystemExit(0)
    if sys.argv[1:]!=['--hold-owned-drive']:
        raise SystemExit('This helper is invoked by run.py')
    drive=os.environ['H0_TEST_DRIVE'];original=os.environ['H0_TEST_ORIGINAL'];replacement=os.environ['H0_TEST_REPLACEMENT']
    current=query(drive)
    if current is None or current!=raw(original):
        raise SystemExit('Parent-owned fixture not established')
    define(15,drive,current)
    define(9,drive,raw(replacement))
    print('replacement-mapped',flush=True)
    time.sleep(60) # deliberately killed by the owning parent's five-second job timeout

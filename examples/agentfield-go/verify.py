"""Check this small recording against fixed CommonMark HTML references."""
import json
from pathlib import Path
import sys

NATIVE_SHA = '3d48841c2fda4c2184e14bcb7cd4ee6866b88d0c9fc2c307cef8f00a3ea4fe86'

def require(condition, message):
    if not condition:
        raise ValueError(message)

def verify(path):
    r = json.loads(Path(path).read_text(encoding='utf-8'))
    require(r['passed'] is True and not r.get('error'), 'Replay failed or incomplete')
    require(r['native_sha256'] == NATIVE_SHA and r['native_bytes'] == 160256, 'Native pin differs')
    refs = [('heading', '<h1>Release notes</h1>\n'), ('empty', ''),
            ('unicode-emphasis', '<p>안녕 <strong>H0</strong></p>\n'),
            ('code-escaping', '<pre><code>&lt;a&gt;&amp;\n</code></pre>\n')]
    expected = [(name, route, html, status) for name, html in refs
                for route, status in [('original Agent.Execute', 0), ('loopback HTTP original Agent.Handler', 200)]]
    outcomes = r['outcomes']
    require(len(outcomes) == 13, 'Expected eight native successes and five pre-launch validation outcomes')
    for o, (label, route, html, status) in zip(outcomes[:8], expected):
        require(o['label'] == label and o['route'] == route and o['status'] == status, 'SDK route/order differs')
        require('html' in o and isinstance(o['html'], str) and o['html'] == html and not o.get('error'), 'HTML reference differs')
    for o, label in zip(outcomes[8:], ['missing', 'wrong-type', 'oversize', 'invalid-utf8', 'pre-cancelled']):
        error = 'context canceled' if label == 'pre-cancelled' else 'markdown must be a UTF-8 string of at most 32768 bytes'
        require(o['label'] == label and o['route'] == 'original Agent.Execute validation' and o['error'] == error, 'Validation outcome differs')
    return {'passed': True, 'original_AgentField_SDK_outcomes': 13, 'actual_native_renders': 8,
            'original_Execute_renders': 4, 'loopback_HTTP_original_Handler_renders': 4,
            'pre_launch_validation_outcomes': 5, 'model_calls': 0, 'control_plane_started': False,
            'live_agent_registration_or_deployment': False, 'CommonMark_full_spec_test': False,
            'running_native_timeout_or_cancellation_injected': False, 'external_adoption': False}

if __name__ == '__main__':
    print(json.dumps(verify(sys.argv[1]), indent=2))

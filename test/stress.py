"""Reproduce the scaling series on one or more Shuffle executables."""
import json
import subprocess
import sys
from pathlib import Path

def case(count):
    layout = json.loads(Path("examples/01-studio.json").read_text())
    layout["folders"] = [dict(f,id=f"{f['id']} {i+1}") for i in range(count) for f in layout["folders"]]
    return layout

def replay(p, r):
    space = {d['id']: d['free'] for d in p['drives']}
    if r.get('scratch'):
        space['__scratch__'] = r['scratch']
    pos = {f['id']: f['from'] for f in p['folders']}
    sizes = {f['id']: f['size'] for f in p['folders']}
    total = 0
    for m in r['moves']:
        a, b, f, v = (m[k] for k in ('from','to','folder','size'))
        assert a != b and pos[f] == a and space[b] >= v == sizes[f]
        space[b] -= v
        space[a] += v
        pos[f] = b
        total += v
    assert all(pos[f['id']]==f['to'] for f in p['folders']) and total==r['total']

if __name__ == '__main__':
    assert sys.argv[1:], 'Supply binary path(s), newest last'
    for version, exe in enumerate(sys.argv[1:]):
        print(Path(exe).name, 'folders status states steps total')
        latest=version==len(sys.argv)-2
        for count in [1,2,3,4,5]+([10,50,170] if latest else []):
            layout = case(count)
            data=json.dumps(layout).encode()
            result=json.loads(subprocess.check_output([exe,'scratch','-'],input=data,timeout=20))
            if result['status'] in ('optimal','feasible'):
                replay(layout,result)
                assert not result.get('scratch')
            print(6*count,result['status'],result['states'],len(result['moves']),result['total'])
            if latest and count<=5:
                assert result['status'] in ('optimal','feasible')

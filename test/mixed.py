"""Construct known-solvable, mixed-size swaps by reversing randomization of input order."""
import collections
import random
import subprocess
import json
import sys
from stress import replay

def mixed(n,seed):
    rng=random.Random(seed)
    free=[100,100]
    folders=[]
    for i in range(n):
        target=rng.choice([j for j in (0,1) if free[j]])
        size=rng.randint(1,free[target])
        free[target]-=size
        free[1-target]+=size
        folders.append({"id":str(i),"size":size,"from":"AB"[1-target],"to":"AB"[target]})
    p={"folders":folders,"drives":[{"id":d,"free":100} for d in "AB"]}
    replay(p,{"moves":[dict(folder=f["id"],**f) for f in folders],"total":sum(f["size"] for f in folders)})
    rng.shuffle(folders)
    return p

if __name__=='__main__':
    for exe in sys.argv[1:]:
        for count in (36,96,256,1024):
            stats=collections.Counter()
            for i in range(48):
                p=mixed(count,i)
                r=json.loads(subprocess.check_output([exe,'plan','-'],input=json.dumps(p).encode(),timeout=10))
                assert r['status']!='infeasible'
                stats[('initial' if i<24 else 'holdout',r['status'])]+=1
                if r['status']!='unknown':
                    replay(p,r)
            print(exe,count,dict(stats))

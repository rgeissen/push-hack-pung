#!/usr/bin/env python3
"""fx-rest-check.py <fx-rest-check program> <dir of audio effects> [id ...]: which effects are the same after a rest
(scripts/fx-rest-check.c), each with the settings it starts with and again fully wet with every time, decay, feedback and
size at its most (where something kept would come back later). An effect may rest only when both are the same."""
import json,os,re,subprocess,sys
from concurrent.futures import ThreadPoolExecutor
prog,root=sys.argv[1:3]; ids=sys.argv[3:] or sorted(d for d in os.listdir(root) if os.path.isdir(os.path.join(root,d)))
LONG=re.compile(r"(time|decay|feedback|fback|fdbk|regen|repeat|size|length|tail|predelay|pre_delay|sustain|release)",re.I); WET=re.compile(r"(^|_)(mix|wet|dry_wet|drywet|blend|amount)$",re.I)
def params(d):
    found=[]
    def walk(o):
        if isinstance(o,dict):
            if isinstance(o.get("key"),str) and "max" in o and isinstance(o["max"],(int,float)): found.append((o["key"],o["max"]))
            for v in o.values(): walk(v)
        elif isinstance(o,list): [walk(v) for v in o]
    try: walk(json.load(open(os.path.join(d,"module.json"))))
    except Exception: pass
    if not found:
        try: walk(json.loads(subprocess.run([prog,d,"params"],capture_output=True,timeout=60).stdout.decode(errors="replace").strip() or "[]"))
        except Exception: pass
    return dict(found)
def run(d,extra):
    try: r=subprocess.run(["nice","-n","5",prog,d,"20"]+extra,capture_output=True,timeout=240); t=[l for l in r.stdout.decode(errors="replace").split("\n") if l.startswith("RESULT")]; return t[-1][7:] if t else "broken: it ended (%d)"%r.returncode
    except subprocess.TimeoutExpired: return "broken: more than four minutes"
def one(i):
    d=os.path.join(root,i); p=params(d); far=["%s=%g"%(k,m) for k,m in p.items() if LONG.search(k) or WET.search(k)]; a=run(d,[]); b=run(d,far) if far else "same: (it has no such control)"; return i,a,b,far
good=[]
with ThreadPoolExecutor(4) as ex:
    for i,a,b,far in ex.map(one,ids):
        fine=lambda r: r.startswith("same") or r.startswith("never-rests"); ok=fine(a) and fine(b) and (a.startswith("same") or b.startswith("same")); good+= [i] if ok else []
        print("%-18s %s | start: %s | far (%d): %s"%(i,"RESTS" if ok else "no   ",a[:104],len(far),b[:120])); sys.stdout.flush()
print("may rest (%d of %d): %s"%(len(good),len(ids)," ".join(good)))

#!/usr/bin/env python3
"""Sextant's probe record for the screens drawn without a deployment (scripts/screens/probes.json, kinds.json), and
its values with a sound of its own (values/sextant.json). probe.py <a built dsp for this machine>"""
import json, os, sys, hashlib
sys.path.insert(0, os.path.dirname(__file__))
from sounds import new, get, put
R = os.path.join(os.path.dirname(os.path.abspath(__file__)), '../../../scripts/screens')
i = new(); cp = get(i, 'chain_params'); uh = get(i, 'ui_hierarchy')
vals = {p['key']: get(i, p['key']) for p in json.loads(cp)}
enum = {p['key']: p['options'] for p in json.loads(cp) if p['type'] == 'enum'}
rec = {'key': hashlib.sha256(cp.encode()).hexdigest()[:16], 'ok': True, 'probe': {'initial': vals, 'meta': {'chain_params': cp, 'ui_hierarchy': uh}}}
p = json.load(open(f'{R}/probes.json')); p['sextant'] = rec; json.dump(p, open(f'{R}/probes.json', 'w'), separators=(',', ':'), sort_keys=True)
k = json.load(open(f'{R}/kinds.json')); k['sextant'] = {'Kind': 'sound_generator', 'Name': 'Sextant'}; json.dump(k, open(f'{R}/kinds.json', 'w'), indent=0, sort_keys=True)
put(i, 'bank_select', 0); put(i, 'preset', 0); put(i, 'filter_type', 'LP 24 dB'); put(i, 'cutoff', 68); put(i, 'resonance', 32); put(i, 'filter_env', 30); put(i, 'lfo_pitch', 12); put(i, 'delay', 18)
v = {x: get(i, x) for x in vals}; v.update(preset_name=get(i, 'preset_name'), op_live='0,0,0,0,0,0', scope=','.join(['0'] * 96), live_voices='0'); get(i, 'partials'); __import__('time').sleep(.1); v['partials'] = get(i, 'partials')
json.dump(v, open(f'{R}/values/sextant.json', 'w'), indent=1); print(len(vals), 'values')

#!/usr/bin/env python3
"""Presses EDX Hub's buttons the way its window does: get an app, wait for it, take it off. Use: window.py ADDRESS"""
import json, sys, time, urllib.error, urllib.request
at, token = sys.argv[1].split('#')
def ask(path, body=None, key=token):
    r = urllib.request.Request(at + path, json.dumps(body).encode() if body else None, {'X-Hub': key, 'Content-Type': 'application/json'})
    return json.load(urllib.request.urlopen(r, timeout=60))
def app(v, alias): return next(a for a in v['apps'] if a['alias'] == alias)
def until(what, ok):
    end = time.time() + 180
    while time.time() < end:
        v = ask('api/now')
        if ok(v): return v
        time.sleep(0.3)
    sys.exit('waited too long for ' + what + ': ' + json.dumps(v)[:3000])
try:
    ask('api/now', key='0' * 64); sys.exit('a stranger got in')
except urllib.error.HTTPError as e:
    assert e.code == 403
v = until('the list', lambda v: not v['asking'] and v['apps'])
assert app(v, 'thistledown')['installed'] and not app(v, 'seedgen')['installed']
ask('api/do', {'what': 'install', 'id': app(v, 'seedgen')['id']})
v = until('the install', lambda v: not app(v, 'seedgen').get('job') or app(v, 'seedgen')['job'].get('failed'))
assert app(v, 'seedgen')['installed'], app(v, 'seedgen')
ask('api/do', {'what': 'uninstall', 'id': app(v, 'seedgen')['id']})
v = until('the uninstall', lambda v: not app(v, 'seedgen').get('job') or app(v, 'seedgen')['job'].get('failed'))
assert not app(v, 'seedgen')['installed'], app(v, 'seedgen')
print('The window works')

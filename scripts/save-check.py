"""scripts/save-check.py <address of a scratch Pung> <module of a device it has> [folder for pictures]: Save sound on Pung's own
page, for a device in Live (docs/SAVING.md), in WebKit and in Chrome: one press keeps it and says so, its name is written after,
and the letters written play no note. It leaves the presets it makes in that Pung's library."""
import json, os, sys, urllib.request
from playwright.sync_api import sync_playwright
A, mod = sys.argv[1].rstrip('/'), sys.argv[2]; bad = 0
OUT = sys.argv[3] if len(sys.argv) > 3 else ''
def g(p): return json.load(urllib.request.urlopen(A+p,timeout=20))
def ok(w,c,m=''):
    global bad; print(('ok   ' if c else 'FAIL ')+w+('' if c else '   '+str(m))); bad+=not c
n=[d['n'] for d in g('/api/devices')['devices'] if d['module']==mod][0]
def users(): return [s['name'] for s in g(f'/api/devices/{n}/sounds')['sounds'].get('user') or []]
with sync_playwright() as p:
  for eng in (p.webkit,p.chromium):
    b=eng.launch(**({'channel':'chrome'} if eng is p.chromium else {})); pg=b.new_context(viewport={'width':1280,'height':900}).new_page(); errs=[]; pg.on('pageerror',lambda e:errs.append(str(e)))
    pg.goto(A+'/#live'); pg.wait_for_timeout(2500)
    c=pg.locator(f'[data-dev="{n}"], [data-n="{n}"]'); 
    if c.count(): c.first.click(); pg.wait_for_timeout(1200)
    s=pg.locator('#snd-quick'); ok(eng.name+': Save sound stands there',s.count()==1 and s.is_visible(), pg.url)
    if not s.is_visible(): continue
    before=users(); s.click(); pg.wait_for_timeout(900); box=pg.locator('.psaved'); t=box.inner_text()
    ok('said','Saved as' in t or 'Saved over' in t or 'has not changed' in t,t); print('     ',t.replace('\n',' | '))
    if 'has not changed' in t: box.get_by_text('Save a copy').click(); pg.wait_for_timeout(900); t=box.inner_text(); print('     ',t.replace('\n',' | '))
    ok('one more preset',len(users())==len(before)+1,(before,users()))
    if OUT: pg.screenshot(path=os.path.join(OUT,f'page-save-{eng.name}.png'))
    h=[d for d in g('/api/devices')['devices'] if d['n']==n][0]['notes_in']
    box.get_by_role('button',name='Rename').click(); pg.wait_for_timeout(300); pg.keyboard.type('Page Name 1 '+eng.name); pg.keyboard.press('Enter'); pg.wait_for_timeout(1000)
    ok('renamed','Page Name 1 '+eng.name in users(),users()); ok('the letters played nothing',[d for d in g('/api/devices')['devices'] if d['n']==n][0]['notes_in']==h)
    pg.wait_for_timeout(500); ok('the page names it','Page Name 1' in pg.locator('body').inner_text())
    ok('no error on the page',not errs,errs); b.close()
print('all ok' if not bad else f'{bad} failed')
sys.exit(bad > 0)

"""Test the installed-settings UI against the real local launcher and both themes.
Usage: python qa/settings101.py path/to/launcher path/to/chrome [proof-dir]
Requires Playwright. Keeps all activity on the temporary loopback test profile.
"""
import json, os, subprocess, sys, tempfile, time
from pathlib import Path
from urllib.request import urlopen
from playwright.sync_api import sync_playwright, expect
binary, chrome = map(str, map(Path, sys.argv[1:3]))
proof = Path(sys.argv[3]) if len(sys.argv)>3 else None
if proof: proof.mkdir(parents=True,exist_ok=True)
with tempfile.TemporaryDirectory() as temp:
    ready = Path(temp)/'ready'
    env = dict(os.environ, EMBERLANE_QA_OFFLINE_ICONS='1')
    proc = subprocess.Popen([binary,'-no-browser','-data-dir',temp,'-ready-file',str(ready)],env=env)
    try:
        for _ in range(500):
            if ready.exists(): break
            if proc.poll() is not None: raise RuntimeError('launcher exited')
            time.sleep(.01)
        url = json.loads(ready.read_text())['dashboard']
        with sync_playwright() as pw:
            br = pw.chromium.launch(executable_path=chrome, args=['--no-sandbox'])
            page = br.new_page(viewport={'width':1120,'height':680}); errors=[]; hits=[]
            page.on('pageerror',lambda e:errors.append(str(e)));page.on('request',lambda r:hits.append(r.url))
            page.goto(url);page.locator('#welcome-skip').click()
            rail=page.locator('#rail'); toggle=page.locator('#rail-toggle')
            page.mouse.move(900,150);expect(rail).to_have_attribute('data-expanded','false')
            toggle.hover();expect(rail).to_have_attribute('data-expanded','true');expect(toggle).to_have_attribute('aria-pressed','false')
            toggle.click()
            for panel in ['routes','prefs','home','prefs']:
                page.locator('#rail [data-page='+panel+']').click();page.mouse.move(900,150)
                expect(rail).to_have_attribute('data-expanded','true');expect(toggle).to_have_attribute('aria-pressed','true')
            toggle.click();expect(rail).to_have_attribute('data-expanded','false')
            page.mouse.move(900,150);toggle.hover();expect(rail).to_have_attribute('data-expanded','true')
            page.mouse.move(900,150);expect(rail).to_have_attribute('data-expanded','false')
            page.locator('#quick-prefs').click()
            assert page.locator('[data-panel=prefs] .prefs-group-title,[data-panel=prefs] .pref-card,[data-panel=prefs] .prefs-more').evaluate_all('(els)=>els.every(e=>getComputedStyle(e).borderBottomWidth==="0px")')
            ids=page.locator('[data-panel=prefs] [id]').evaluate_all('(a)=>a.map(x=>x.id)')
            assert len(set(ids))==len(ids)
            assert page.locator('.prefs-group-title').all_inner_texts()==['Оформление','Windows','Обновления']
            for theme in ('dark','light'):
                page.locator('#open-themes').click();page.locator('[data-theme-choice='+theme+']').click()
                expect(page.locator('html')).to_have_attribute('data-theme',theme)
                assert json.load(urlopen(url+'api/status'))['config']['theme']==theme
                for w,h in [(1120,680),(810,510)]:
                    page.set_viewport_size({'width':w,'height':h});page.wait_for_timeout(220)
                    page.locator('#shell>main').evaluate('(e)=>e.scrollTop=0')
                    assert page.locator('#shell>main').evaluate('(e)=>e.scrollWidth<=e.clientWidth+1')
                    layout=page.locator('.prefs-group-title').evaluate_all('(e)=>e.map(x=>({x:x.getBoundingClientRect().x,y:x.getBoundingClientRect().y}))')
                    if w==1120:
                        assert abs(layout[0]['y']-layout[1]['y'])<2 and layout[1]['x']>layout[0]['x']+80,layout
                        if proof:page.screenshot(path=str(proof/('preferences-'+theme+'.png')))
                page.set_viewport_size({'width':1120,'height':680})
            for label in ['Правила для сайтов','Значки сайтов','Регион выхода','Маршрутизация']:
                assert page.locator('[data-panel=prefs]').get_by_text(label,exact=True).count()==0
            before=page.locator('#reduced').get_attribute('aria-checked')
            page.locator('#reduced').click();expect(page.locator('#reduced')).to_have_attribute('aria-checked','false' if before=='true' else 'true')
            page.get_by_text('Диагностика и инструкции',exact=True).click();page.locator('#pref-check').click();page.locator('#extension-setup').click()
            expect(page.locator('#extension-dialog')).to_be_visible();page.keyboard.press('Escape')
            page.locator('#rail [data-page=home]').click();page.locator('#choose-region:visible, #line-region:visible').first.click();expect(page.locator('#region-dialog')).to_be_visible();page.keyboard.press('Escape')
            page.locator('#rail [data-page=routes]').click();expect(page.locator('[data-panel=routes]')).to_be_visible()
            assert not errors,errors;assert all(h.startswith(url) or h.startswith('data:') for h in hits),hits
            br.close()
        print('PASS: grouped preferences, responsive in light/dark, no horizontal overflow, live theme and setting persistence, diagnostics, Chrome instructions, regions and route buttons.')
    finally:
        proc.terminate();proc.wait(timeout=5)

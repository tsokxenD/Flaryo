"""Exercise the actual freshly compiled app with its embedded UI and API. Local only."""
import os,hashlib,struct,zlib,json,subprocess,sys,tempfile,time,urllib.request
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
binary,chrome=sys.argv[1:]
os.environ["EMBERLANE_QA_OFFLINE_ICONS"]="1"
with tempfile.TemporaryDirectory() as tmp:
 root=Path(tmp);data=root/'profile'
 def start():
  marker=root/'ready';marker.unlink(missing_ok=True);p=subprocess.Popen([binary,'-no-browser','-data-dir',str(data),'-ready-file',str(marker)],stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
  for k in range(500):
   if marker.exists():break
   if p.poll() is not None:raise RuntimeError('launcher failed')
   time.sleep(.01)
  return p,json.loads(marker.read_text())['dashboard']
 def get(address):return json.load(urllib.request.urlopen(address+'api/status',timeout=5))
 def stop(p):
  p.terminate()
  try:p.wait(4)
  except subprocess.TimeoutExpired:p.kill();p.wait()
 p,addr=start()
 try:
  with sync_playwright() as playwright:
   br=playwright.chromium.launch(executable_path=chrome,args=['--no-sandbox'])
   page=br.new_page(viewport={'width':500,'height':430});logs=[];req=[]
   page.on('pageerror',lambda e:logs.append(str(e)));page.on('request',lambda e:req.append(e.url))
   page.goto(addr+'?setup=1');expect(page.locator('#welcome')).to_be_visible();expect(page.locator('#rail')).not_to_be_visible();expect(page.locator('#shell')).not_to_be_visible();assert page.locator('#welcome-skip').bounding_box()['y']<430;page.locator('#welcome-skip').click();expect(page.locator('#welcome')).not_to_be_visible();page.set_viewport_size({'width':1040,'height':635});expect(page.locator('#shell')).to_be_visible()
   assert get(addr)['tor']['state']=='off' and get(addr)['config']['welcomeDone']
   page.locator('#choose-region').click();expect(page.locator('#region-dialog')).to_be_visible();regions=page.locator('.region-item').evaluate_all('(els)=>els.map(x=>x.dataset.region)')
   assert set(regions)=={'auto','de','nl','fi','ca'},regions
   # The two real worker rows are independent: show both countries rather than just the last one.
   projected=page.evaluate("""() => { const before=data.regionScan; try {
     data.regionScan={running:true,rows:{de:{status:'running'},nl:{status:'running'},fi:{status:'queued'},ca:{status:'queued'}}};
     drawRegionPings();return [document.getElementById('region-probe-status').textContent,document.querySelectorAll('.region-item[data-probe-state="running"]').length];
   } finally {data.regionScan=before;drawRegionPings()} }""")
   assert all(x in projected[0] for x in ['Германия','Нидерланды']) and projected[1]==2,projected
   # Fixture-free native API integration: this standalone Linux launcher is
   # intentionally next to NO Tor runtime, so an offline scan must expose real
   # errors for all four countries, not pings, and keep the proxy turned off.
   assert not (Path(binary).parent/'tor-runtime').exists()
   page.locator('#measure-active-route').click()
   expect(page.locator('.region-item[data-probe-state="error"]')).to_have_count(4, timeout=7500)
   v=get(addr);assert v['tor']['state']=='off' and not v['regionScan']['running']
   assert all(x['status']=='error' and not x.get('ms') for x in v['regionScan']['rows'].values())
   fi=page.locator('button.region-item[data-region="fi"]');fi.click();expect(fi).to_have_attribute('aria-pressed','true');page.locator('#region-done').click();expect(page.locator('#region-dialog')).not_to_be_visible();assert get(addr)['config']['region']=='fi'
   page.locator('#quick-prefs').click();page.locator('#open-themes').click();page.locator('[data-theme-choice=light]').click();expect(page.locator('[data-theme-choice=light]')).to_have_attribute('aria-pressed','true')
   page.locator('#revisit-welcome').click();expect(page.locator('#welcome')).to_be_visible();expect(page.locator('#rail')).not_to_be_visible();page.locator('#welcome-skip').click();expect(page.locator('#welcome')).not_to_be_visible();assert get(addr)['tor']['state']=='off';page.locator('#quick-prefs').click()
   page.locator('#reduced').click();expect(page.locator('#reduced')).to_have_attribute('aria-checked','true')
   page.locator('#browser-button').click();expect(page.locator('#browser-button')).to_have_attribute('aria-checked','false')
   assert get(addr)['config']['theme']=='light' and not get(addr)['config']['browserButton']
   page.locator('[data-page=routes]').first.click();page.locator('#sites-tab').click();page.locator('#domain').fill('checked.example');page.locator('#domain').press('Enter');expect(page.locator('.dom-name')).to_have_text('checked.example')
   assert get(addr)['config']['rules'][0]['host']=='checked.example'
   # Adding a single host cannot silently exempt the entire site/CDN. The
   # explicit opt-in is a single UI action and preserves unrelated rules.
   expect(page.locator('#faceit-companion')).to_be_hidden()
   page.locator('#domain').fill('www.faceit.com');expect(page.locator('#faceit-companion')).to_be_hidden()
   page.locator('#domain').press('Enter');expect(page.locator('.dom-name',has_text='www.faceit.com')).to_be_visible()
   expect(page.locator('#faceit-companion')).to_be_hidden();expect(page.locator('#faceit-add')).to_be_disabled()
   assert get(addr)['config']['faceitAppSelected'] is False
   assert {x['host'] for x in get(addr)['config']['rules']}=={'checked.example','www.faceit.com'}
   client=r'C:\Users\QA\AppData\Local\FACEIT\app-2.11.5\FACEIT.exe'
   # The portable launcher lacks Windows' LocalAppData identity. Project only
   # its OS-specific status bit; rules, toggle actions and persistence stay real.
   def project_windows_status(route):
    response=route.fetch();body=response.json();body['config']['faceitAppSelected']=client in body['config']['directApps']
    route.fulfill(response=response,json=body)
   page.route('**/api/status',project_windows_status)
   page.evaluate("p=>act('appToggle',{path:p}).then(refresh)",client)
   expect(page.locator('#faceit-companion')).to_be_visible()
   assert {x['host'] for x in get(addr)['config']['rules']}=={'checked.example','www.faceit.com'}
   page.locator('#faceit-add').click()
   expect(page.locator('.dom-name').filter(has_text='assets.faceit-cdn.net')).to_be_visible()
   expect(page.locator('#faceit-add')).to_be_disabled()
   expected={'checked.example':False,'www.faceit.com':False,'faceit.com':True,'assets.faceit-cdn.net':False,'cdn-frontend.faceit-cdn.net':False}
   assert {x['host']:x.get('subdomains',False) for x in get(addr)['config']['rules']}==expected
   page.locator('#apps-tab').click()
   page.get_by_role('switch',name='Напрямую для FACEIT',exact=True).click()
   page.locator('#sites-tab').click();expect(page.locator('#faceit-companion')).to_be_hidden()
   assert get(addr)['config']['directApps']==[]
   assert {x['host']:x.get('subdomains',False) for x in get(addr)['config']['rules']}==expected
   page.unroute('**/api/status',project_windows_status)
   for host in ['*.faceit.com','assets.faceit-cdn.net','cdn-frontend.faceit-cdn.net','www.faceit.com']:
    page.get_by_role('button',name='Убрать '+host,exact=True).click()
    expect(page.get_by_role('button',name='Убрать '+host,exact=True)).to_have_count(0)
   expect(page.locator('#faceit-companion')).to_be_hidden()
   page.locator('#domain').fill('*.faceit.com');page.locator('#domain').press('Enter');expect(page.locator('.dom-name',has_text='*.faceit.com')).to_be_visible()
   assert {x['host']:x['subdomains'] for x in get(addr)['config']['rules']}=={'checked.example':False,'faceit.com':True}
   page.get_by_role('button',name='Убрать *.faceit.com').click();expect(page.locator('.dom-name')).to_have_count(1);expect(page.locator('.dom-name')).to_have_text('checked.example')
   page.locator('#domain').fill('*.faceit.com');page.locator('#domain').press('Enter');expect(page.locator('.dom-name',has_text='*.faceit.com')).to_be_visible()
   # Exercise real UI/native persistence: an EXPLICIT wildcard is shown,
   # never silently widen an exact host to all of FACEIT.
   page.locator('#domain').fill('*.faceit.com');page.locator('#domain').press('Enter');expect(page.locator('.dom-name').filter(has_text='*.faceit.com')).to_have_count(1)
   saved=get(addr)['config']['rules'];assert ('faceit.com',True) in [(x['host'],x.get('subdomains',False)) for x in saved]

   # A re-opened actual three-step wizard stages choices until Done. Skip does
   # not create rules or silently change the default exact search route policy.
   page.locator('#quick-prefs').click()
   def preset_site():
    page.locator('#revisit-welcome').click();expect(page.locator('#welcome')).to_be_visible()
    page.locator('#welcome-next').click();page.locator('#welcome-next').click()
    page.locator('#preset-sites-tab').click();page.locator('[data-preset-group="ai"]').click()
    checkbox=page.locator('input[value="*.chatgpt.com"]');checkbox.check();expect(checkbox).to_be_checked()
   preset_site();page.locator('#welcome-skip').click();expect(page.locator('#welcome')).not_to_be_visible()
   assert not any(x['host']=='chatgpt.com' for x in get(addr)['config']['rules'])
   page.locator('#quick-prefs').click();preset_site();page.locator('#welcome-next').click();expect(page.locator('#welcome')).not_to_be_visible()
   cfg=get(addr)['config'];assert any(x['host']=='chatgpt.com' and x['subdomains'] for x in cfg['rules']) and cfg['searchDirectEnabled'] and get(addr)['tor']['state']=='off'
   assert not logs,logs;assert not [u for u in req if not u.startswith(addr) and not u.startswith('data:')],req
   br.close()
 finally:stop(p)
 # Load a small static raster into the cache of a deliberately saved example;
 # on reopening there must be no download even for existing rules.
 def chunk(k,b): return struct.pack('>I',len(b))+k+b+struct.pack('>I',zlib.crc32(k+b))
 known=b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',1,1,8,6,0,0,0))+chunk(b'IDAT',zlib.compress(b'\x00\xc5\x55\x40\xff'))+chunk(b'IEND',b'')
 cached=data/'site-icons-v1';cached.mkdir(exist_ok=True);(cached/(hashlib.sha256(b'faceit.com').hexdigest()+'.png')).write_bytes(known)
 p,addr=start()
 try:
  with urllib.request.urlopen(addr+'api/site-icon?host=faceit.com') as rsp:assert rsp.headers['Content-type']=='image/png' and rsp.read()==known
  with sync_playwright() as pw:
   br=pw.chromium.launch(executable_path=chrome,args=['--no-sandbox']);pg=br.new_page(viewport={'width':1120,'height':680});hits=[]
   pg.on('request',lambda r:hits.append(r.url));pg.goto(addr);pg.locator('[data-page=routes]').first.click();pg.locator('#sites-tab').click()
   expect(pg.locator('.site-image:not(.loading)')).to_have_count(1);assert pg.locator('.site-image:not(.loading)').evaluate('(i)=>i.naturalWidth')==1;assert all(i.startswith(addr) or i.startswith('data:') for i in hits);br.close()
  c=get(addr)['config'];assert c['welcomeDone'] and c['theme']=='light' and c['reduceMotion'] and not c['browserButton'] and c['region']=='fi' and any(x['host']=='checked.example' for x in c['rules'])
 finally:stop(p)
 assert any(r['host']=='faceit.com' and r.get('subdomains') for r in c['rules'])
 print('PASS: embedded actual launcher/UI, real new profile onboarding + skip, isolated all-region offline error + no fake latency, DE/NL/FI/CA, Finland, light theme, motion, button state, site rule, local-only assets, restart persistence.')

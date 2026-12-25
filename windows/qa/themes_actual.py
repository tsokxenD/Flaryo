import json,os,pathlib,subprocess,sys,tempfile,time
from urllib.request import urlopen,Request
from playwright.sync_api import sync_playwright,expect
binary,chrome=sys.argv[1:3]
proof=pathlib.Path(sys.argv[3]);proof.mkdir(exist_ok=True,parents=True)
with tempfile.TemporaryDirectory() as data:
 data=pathlib.Path(data);ready=data/'ready';p=subprocess.Popen([binary,'-no-browser','-data-dir',str(data),'-ready-file',str(ready)])
 try:
  for _ in range(250):
   if ready.exists():break
   time.sleep(.02)
  u=json.loads(ready.read_text())['dashboard'];get=lambda:json.load(urlopen(u+'api/status'))
  with sync_playwright() as pw:
   br=pw.chromium.launch(executable_path=chrome,args=['--no-sandbox']);page=br.new_page(viewport={'width':1120,'height':680},color_scheme='dark',reduced_motion='reduce');e=[];page.on('pageerror',lambda f:e.append(str(f)))
   page.goto(u);page.locator('#welcome-skip').click();page.locator('#quick-prefs').click()
   sel=page.locator('#theme-dialog');html=page.locator('html');open=page.locator('#open-themes')
   choice=lambda t:page.locator('[data-theme-choice='+t+']')
   def select(t):
    open.click();choice(t).click();expect(sel).not_to_be_visible();expect(html).to_have_attribute('data-theme','dark' if t=='system' else t);assert get()['config']['theme']==t
   select('dark');initial=(data/'settings.json').read_bytes();mtime=(data/'settings.json').stat().st_mtime_ns
   open.click();expect(sel).to_be_visible();assert page.locator('.theme-tile').count()==7
   for n in ['dark','light','graphite','fog','midnight','terminal','system']:
    choice(n).hover();expect(html).to_have_attribute('data-theme','dark' if n=='system' else n)
    assert get()['config']['theme']=='dark'
    assert (data/'settings.json').read_bytes()==initial and (data/'settings.json').stat().st_mtime_ns==mtime
    page.locator('#theme-title').hover();expect(html).to_have_attribute('data-theme','dark')
   choice('midnight').focus();expect(html).to_have_attribute('data-theme','midnight');page.keyboard.press('Escape');expect(sel).not_to_be_visible();expect(html).to_have_attribute('data-theme','dark');assert get()['config']['theme']=='dark'
   # Test native-preview endpoint as well even though this local renderer cannot
   # call Windows' separate native title bar. It must not write settings.
   origin=u[:u.index('/',8)];req=Request(u+'api/action',json.dumps({'op':'themePreview','theme':'fog'}).encode(),{'Origin':origin,'X-Emberlane-Request':'1','Content-Type':'application/json'});assert urlopen(req).status==200 and (data/'settings.json').stat().st_mtime_ns==mtime
   for t in ['graphite','fog','midnight','terminal','dark','light']:
    select(t);page.locator('#rail [data-page=home]').click();page.mouse.move(1080,620);page.wait_for_timeout(120);page.screenshot(path=str(proof/(t+'-home.png')),animations='disabled');page.locator('#quick-prefs').click()
   select('system');page.emulate_media(color_scheme='light');expect(html).to_have_attribute('data-theme','light');page.emulate_media(color_scheme='dark');expect(html).to_have_attribute('data-theme','dark');assert get()['config']['theme']=='system'
   open.click();choice('terminal').focus();page.keyboard.press('Enter');expect(sel).not_to_be_visible();assert get()['config']['theme']=='terminal'
   assert not e,e;br.close()
  print('PASS: seven themes, exact stored theme semantics, hover + keyboard focus preview, pointer leave/Esc rollback, no hover writes, Enter/selection persisted, system follows OS media.')
 finally:p.terminate();p.wait()

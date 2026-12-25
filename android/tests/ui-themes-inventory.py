"""Exercise exact packed Web UI, with deterministic native IPC and local icon fixtures. No phone network."""
import io,sys,time,json,zipfile,mimetypes,os
from pathlib import Path
from playwright.sync_api import sync_playwright
from PIL import Image,ImageChops,ImageStat
new,old,output=map(Path,sys.argv[1:4]);output.mkdir(exist_ok=True,parents=True)
chrome=os.environ.get('CHROMIUM','/usr/bin/chromium')
apps=[{'id':f'org.fixture.app{i:03d}','label':f'Приложение {i:03d}','system':False,'shared':False} for i in range(144)]
apps += [{'id':'com.discord','label':'Discord','system':False,'shared':False},{'id':'com.openai.chatgpt','label':'ChatGPT','system':False,'shared':False},{'id':'org.telegram.messenger','label':'Telegram','system':False,'shared':False}]
icon=Image.new('RGBA',(56,56),'#448E6B');buf=io.BytesIO();icon.save(buf,'PNG');png=buf.getvalue()
colors={'dark':('#20211e','#f78c50'),'light':('#faf9f6','#f78c50'),'graphite':('#111214','#eaa77e'),'fog':('#d7d6d1','#bc927a'),'midnight':('#0e1726','#8ab4ff'),'terminal':('#0a100c','#7deca0')}
def rgb(v):return 'rgb(%d, %d, %d)'%tuple(bytes.fromhex(v[1:]))
def open_app(browser,apk,width,theme='dark',connected=False,modern=True,reduced=False):
 ctx=browser.new_context(viewport={'width':width,'height':780},device_scale_factor=1,is_mobile=True,has_touch=True,color_scheme='dark',reduced_motion='reduce' if reduced else 'no-preference')
 z=zipfile.ZipFile(apk);p=ctx.new_page();err=[];calls=[];p.on('pageerror',lambda e:err.append(str(e)))
 def route(r):
  u=r.request.url;assert u.startswith('https://emberlane.local/'),u;path=u.split('https://emberlane.local/')[1]
  if path.startswith('app-icon/'):
   calls.append(path);r.fulfill(body=png,content_type='image/png',headers={'Cache-Control':'no-store'});return
  r.fulfill(body=z.read('assets/web/'+path),content_type=mimetypes.guess_type(path)[0] or 'application/octet-stream')
 p.route('**/*',route)
 initial={'state':'up','latencyMs':227,'regionState':'applied','actualRegion':'de','latencyState':'measured','connectedElapsedMs':84000} if connected else {'state':'off'}
 init='''window.calls=[];window.appReads=0;window.iconBridge=0;window.appRev=1;window.rows=APPS;window.sysDark=true;window.st=STATE;st.measuredAt=Date.now();window.cfgTest={intro:true,region:'de',mode:'black',apps:['com.discord'],theme:THEME,reduced:REDUCED,retry:true};
 window.Ember={config:()=>JSON.stringify(cfgTest),systemDark:()=>sysDark,systemReduced:()=>false,theme(t){calls.push('theme:'+t)},apps:()=>{appReads++;return JSON.stringify(rows)},appsReady:()=>true,icon:()=>{iconBridge++;const start=performance.now();while(performance.now()-start<5){}return 'ICON'},status:()=>JSON.stringify(st),regionChecks:()=>JSON.stringify({running:false,rows:{}}),measure(){},startRegionChecks(){},cancelRegionChecks(){},connect(){calls.push('connect');st={state:'connecting',progress:12,connectPhase:'circuit',connectElapsedMs:500}},disconnect(){calls.push('disconnect');st={state:'stopping'}},saveConfig(raw){calls.push('save');cfgTest=JSON.parse(raw);return '{"ok":true}'},releaseStatus:()=>JSON.stringify({state:'current',version:'1.0.1a',auto:true,checkedAt:1777100400000})};
 '''.replace('APPS',json.dumps(apps,ensure_ascii=False)).replace('STATE',json.dumps(initial)).replace('THEME',json.dumps(theme)).replace('REDUCED','true' if reduced else 'false').replace('ICON','data:image/png;base64,'+__import__('base64').b64encode(png).decode())
 if modern:init+='Ember.appsState=()=>JSON.stringify({ready:true,loading:false,error:false,revision:appRev});Ember.reloadApps=()=>{appRev++};'
 p.add_init_script(init);p.goto('https://emberlane.local/index.html');p.evaluate('document.fonts.ready');p.wait_for_selector('.hero');p.wait_for_timeout(100)
 return ctx,z,p,err,calls
def wait(p,expr,timeout=10000):
 until=time.monotonic()+timeout/1000
 while time.monotonic()<until:
  if p.evaluate(expr):return
  p.wait_for_timeout(75)
 raise AssertionError('timeout '+expr+' / '+p.locator('#content').inner_text()[:250])
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=chrome,args=['--no-sandbox'])
 # Original dark/light unchanged as images, not merely palette constants.
 for th in ([] if os.getenv('INVENTORY_ONLY') else ['dark','light']):
  for up in [False,True]:
   shots=[]
   for apk in [old,new]:
    c,z,p,e,a=open_app(b,apk,390,th,up,apk==new,True);assert not e
    shots.append(Image.open(io.BytesIO(p.screenshot(animations='disabled'))).convert('RGB'));c.close();z.close()
   diff=ImageChops.difference(*shots);rms=max(ImageStat.Stat(diff).rms);print('original parity',th,up,'RMS',rms,flush=True);assert rms<.08
 for width in ([] if os.getenv('INVENTORY_ONLY') else [320,390]):
  c,z,p,err,calls=open_app(b,new,width)
  p.locator('[data-act=settings]').tap();p.locator('[data-act=themes]').tap();p.wait_for_selector('.theme-panel');assert p.locator('.theme-choice').count()==7
  p.locator('.theme-choice[data-theme-preview=fog]').tap();assert p.locator('html').get_attribute('data-theme')=='fog';assert p.evaluate('cfgTest.theme')=='dark';p.evaluate('window.emberBack()');assert p.locator('.theme-panel').count()==0 and p.locator('html').get_attribute('data-theme')=='dark'
  for k,(bg,key) in colors.items():
   p.locator('[data-act=themes]').tap();p.locator('.theme-choice[data-theme-preview='+k+']').tap();p.wait_for_timeout(310);assert p.locator('html').get_attribute('data-theme')==k;assert p.locator('html').evaluate("e=>getComputedStyle(e).getPropertyValue('--bg').trim()") == bg
   p.locator('[data-act=applyTheme]').tap();assert p.evaluate('cfgTest.theme')==k
   p.locator('[data-act=back]').tap();p.wait_for_selector('.hero');p.wait_for_timeout(430);assert p.locator('.hero').evaluate('e=>getComputedStyle(e).backgroundColor')==rgb(key);assert p.evaluate('document.documentElement.clientWidth===document.documentElement.scrollWidth');
   if width==390:p.screenshot(path=str(output/(k+'.png')),animations='disabled')
   p.locator('[data-act=settings]').tap()
  p.locator('[data-act=themes]').tap();p.locator('.theme-choice[data-theme-preview=system]').tap();p.locator('[data-act=applyTheme]').tap();assert p.locator('html').get_attribute('data-theme')=='dark';p.evaluate('sysDark=false;window.emberThemeChanged()');assert p.locator('html').get_attribute('data-theme')=='light';p.evaluate('sysDark=true;window.emberThemeChanged()');assert p.locator('html').get_attribute('data-theme')=='dark'
  assert p.evaluate("cfgTest.apps[0]==='com.discord'&&cfgTest.region==='de'&&cfgTest.retry===true")
  if width==390:p.locator('[data-act=themes]').tap();p.screenshot(path=str(output/'themes.png'),animations='disabled');p.evaluate('window.emberBack()')
  assert not err,err;c.close();z.close();print('PASS theme modal, system dark/light, preview/apply/back, original prefs at',width,flush=True)
 # Inventory, visible icon loading, all rows available through pagination, and native revision refresh.
 for modern,apk in [(False,old),(True,new)]:
  c,z,p,err,calls=open_app(b,apk,390,'dark',modern=modern)
  start=time.monotonic();p.locator('#dock [data-act=routes]').tap();p.wait_for_selector('[data-act=allapps]');p.locator('[data-act=allapps]').tap();p.wait_for_selector('.app-row');wait(p,"document.querySelectorAll('.app-row .nativeicon img').length>=6");ready_ms=round((time.monotonic()-start)*1000)
  # User-facing list includes all apps, including existing direct Discord rule, and local icons.
  assert p.locator('.app-row').count()==45;p.locator('#search').fill('Discord');assert p.locator('[data-pkg="com.discord"]').get_attribute('aria-pressed')=='true';p.locator('#search').fill('ChatGPT')
  p.evaluate("window.testRow=document.querySelector('[data-pkg=\"com.openai.chatgpt\"]')");p.locator('[data-pkg="com.openai.chatgpt"]').tap();assert p.locator('[data-pkg="com.openai.chatgpt"]').get_attribute('aria-pressed')=='true';assert p.evaluate('testRow===document.querySelector(\'[data-pkg="com.openai.chatgpt"]\')')==modern
  p.locator('#search').fill('Приложение 101');assert p.locator('.app-row').count()==1;wait(p,"document.querySelector('.app-row .nativeicon img')!==null");p.locator('#search').fill('')
  while p.locator('[data-act=more]').count():p.locator('[data-act=more]').tap();p.wait_for_timeout(35)
  assert p.locator('.app-row').count()==len(apps)
  p.locator('#content').evaluate('e=>e.scrollTop=e.scrollHeight');p.wait_for_timeout(550);wait(p,"document.querySelector('.app-row:last-of-type .nativeicon img')!==null")
  if modern:
   assert p.evaluate('iconBridge')==0 and calls;before=p.evaluate('appReads')
   p.evaluate("rows.push({id:'org.fixture.newpkg',label:'Новый пакет',system:false,shared:false});appRev++")
   wait(p,'appReads>'+str(before),timeout=9000);p.locator('#search').fill('Новый пакет');p.wait_for_selector('[data-pkg="org.fixture.newpkg"]');wait(p,"document.querySelector('.app-row .nativeicon img')!==null")
   p.locator('#search').fill('ChatGPT');assert p.locator('[data-pkg="com.openai.chatgpt"]').get_attribute('aria-pressed')=='true'
  p.locator('[data-act=back]').first.tap();p.locator('[data-act=saveroutes]').tap();assert p.evaluate("cfgTest.apps.includes('com.discord')&&cfgTest.apps.includes('com.openai.chatgpt')")
  print('PASS inventory modern='+str(modern),'initial list + >=6 icons fixture ms=',ready_ms,'sync icon bridge calls=',p.evaluate('iconBridge'),'local resource requests=',len(calls),flush=True);assert not err,err;c.close();z.close()
 b.close()

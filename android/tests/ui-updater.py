"""Drive actual packed Web UI using a deterministic native status fixture."""
import os,sys,zipfile,mimetypes
from playwright.sync_api import sync_playwright
apk=sys.argv[1]
with zipfile.ZipFile(apk) as z, sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=os.environ.get('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
 for theme,width in [('dark',360),('light',320)]:
  ctx=b.new_context(viewport={'width':width,'height':800},is_mobile=True,has_touch=True,color_scheme=theme)
  p=ctx.new_page();err=[];p.on('pageerror',lambda e:err.append(str(e)))
  def route(r):
   assert r.request.url.startswith('https://emberlane.local/'),r.request.url
   u=r.request.url.split('https://emberlane.local/')[1]
   r.fulfill(body=z.read('assets/web/'+u),content_type=mimetypes.guess_type(u)[0] or 'application/octet-stream')
  p.route('**/*',route)
  p.add_init_script('''window.calls=[];window.u={state:'available',version:'1.0.1a',latest:'1.0.2a',auto:true};
  window.Ember={config:()=>JSON.stringify({intro:true,region:'de',theme:THEME,mode:'black',apps:[]}),systemDark:()=>false,systemReduced:()=>true,theme(){},status:()=>JSON.stringify({state:'off'}),
  releaseStatus:()=>JSON.stringify(u),openRelease(){calls.push('download');u.updateState='downloading';u.updateTotal=10000000;u.updateBytes=2000000},cancelReleaseDownload(){calls.push('cancel');u.updateState='cancelled';u.updateHint='Загрузка отменена.'},checkRelease(){calls.push('check')},autoRelease(){}};
  '''.replace('THEME',repr(theme)))
  p.goto('https://emberlane.local/index.html');p.wait_for_selector('#release-banner:not([hidden])')
  ban=p.locator('#release-banner');assert 'Flaryo 1.0.2a' in ban.inner_text()
  assert ban.locator('[data-release=open]').inner_text()=='Скачать и установить'
  ban.locator('[data-release=open]').tap();assert p.evaluate('calls')==['download']
  assert '20%' in ban.inner_text() and ban.locator('[data-release=open]').is_disabled()
  p.evaluate("u.updateBytes=6500000;window.emberReleaseChanged()");assert '65%' in ban.inner_text()
  ban.locator('[data-release=cancel]').tap();assert p.evaluate('calls')==['download','cancel'];assert 'Загрузка отменена' in ban.inner_text()
  ban.locator('[data-release=open]').tap();p.evaluate("u.updateState='verifying';u.updateBytes=u.updateTotal;window.emberReleaseChanged()");assert 'SHA-256' in ban.inner_text()
  p.evaluate("u.updateState='error';u.updateHint='Контрольная сумма APK не совпала.';window.emberReleaseChanged()");assert 'Контрольная сумма' in ban.inner_text()
  assert ban.locator('[data-release=open]').inner_text()=='Повторить'
  p.evaluate("u.updateState='ready';u.updateHint='APK проверен.';window.emberReleaseChanged()");assert ban.locator('[data-release=open]').inner_text()=='Установить'
  p.locator('[data-act=settings]').tap();p.wait_for_selector('#release-settings')
  st=p.locator('#release-settings');assert 'Flaryo 1.0.1a' in st.inner_text() and st.locator('[data-release=open]').inner_text()=='Установить'
  st.locator('[data-release=open]').tap();assert p.evaluate("calls.filter(c=>c==='download').length") == 3
  p.evaluate("u.updateState='permission';u.updateHint='Разрешите установку APK.';window.emberReleaseChanged()");assert st.locator('[data-release=open]').is_disabled()
  p.evaluate("u.updateState='installer';u.updateHint='Подтвердите обновление в системном окне Android.';window.emberReleaseChanged()");assert 'системном окне Android' in st.inner_text() and st.locator('[data-release=open]').is_disabled()
  p.evaluate("u.state='current';u.latest='1.0.1a';u.updateState='idle';window.emberReleaseChanged()");assert st.locator('.release-open').is_hidden()
  assert p.evaluate("!document.querySelector('[data-release] a')") and not err
  ctx.close()
 b.close()
print('PASS packed Android update UI in both themes: suffix, click, progress, cancel, retry, verification, ready, permission, installer, current version.')

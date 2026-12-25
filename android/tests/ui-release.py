"""Run against packed APKs with a fixture/native bridge; never connects a user device."""
import sys, os, json, zipfile, mimetypes, time
from pathlib import Path
from playwright.sync_api import sync_playwright
apk,previous,preview=sys.argv[1:4]; chrome=os.environ.get('CHROMIUM','/usr/bin/chromium')
def load(ctx,apk,theme='dark',new=True):
    z=zipfile.ZipFile(apk)
    pg=ctx.new_page();errors=[];pg.on('pageerror',lambda x:errors.append(str(x)))
    def asset(route):
        assert route.request.url.startswith('https://emberlane.local/')
        path=route.request.url.split('https://emberlane.local/')[1]
        route.fulfill(body=z.read('assets/web/'+path),content_type=mimetypes.guess_type(path)[0] or 'application/octet-stream')
    pg.route('**/*',asset)
    setup="""window.calls=[];window.cfgTest={intro:true,region:'de',mode:'black',apps:[],theme:THEME,reduced:false,retry:true};
window.stTest={state:'off'};window.rowsTest={running:false,rows:{}};
window.Ember={config:()=>JSON.stringify(cfgTest),systemDark:()=>cfgTest.theme==='dark',systemReduced:()=>false,theme(){},apps:()=>'[]',appsReady:()=>true,icon:()=>'',
status:()=>JSON.stringify(stTest),regionChecks:()=>JSON.stringify(rowsTest),cancelRegionChecks(){calls.push('cancelScan')},
startRegionChecks(){calls.push('startScan');rowsTest={running:true,phase:'bootstrap',progress:30,rows:{}}},measure(){calls.push('measure')},
connect(){calls.push('connect');stTest={state:'connecting',progress:12,connectPhase:'circuit',connectElapsedMs:500}},
disconnect(){calls.push('disconnect');stTest={state:'stopping'}},saveConfig(){calls.push('write');return '{"ok":true}'},
releaseStatus:()=>JSON.stringify({state:RELEASESTATE,version:VERSION,latest:'1.0.1',auto:true,checkedAt:Date.now()}),openRelease(){calls.push('release')}};
"""
    pg.add_init_script(setup.replace('THEME',json.dumps(theme)).replace('RELEASESTATE',json.dumps('current' if new else 'available')).replace('VERSION',json.dumps('1.0.1' if new else '1.0.0')))
    pg.goto('https://emberlane.local/index.html');pg.evaluate('document.fonts.ready');return pg,errors,z
def wait(pg,expr,arg=None):
    until=time.monotonic()+9
    while time.monotonic()<until:
        if pg.evaluate(expr,arg):return
        pg.wait_for_timeout(100)
    raise AssertionError((expr,arg,pg.locator('#content').inner_text()[:1000]))
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=chrome,args=['--no-sandbox'])
 for theme,width in [('dark',360),('light',320)]:
    ctx=b.new_context(viewport={'width':width,'height':780},device_scale_factor=1,is_mobile=True,has_touch=True,color_scheme=theme)
    pg,errors,z=load(ctx,apk,theme)
    def tone(t):wait(pg,"(x)=>document.querySelector('.win-dial')?.dataset.tone===x",arg=t)
    def bg():return pg.locator('.hero').evaluate("(x)=>getComputedStyle(x).backgroundColor")
    tone('off');assert 'Подключиться' in pg.locator('.hero').inner_text();assert bg()=='rgb(247, 140, 80)';assert not pg.locator('#release-banner').is_visible()
    pg.locator('.hero').tap();tone('busy');assert pg.locator('.hero').get_attribute('aria-label')=='Отменить'
    pg.wait_for_timeout(450);assert pg.locator('.hero .realArc circle').evaluate("e=>e.style.strokeDashoffset")=='88'
    pg.evaluate("stTest={state:'up',latencyMs:227,regionState:'applied',actualRegion:'de',latencyState:'measured',connectedElapsedMs:1200,measuredAt:Date.now()}")
    tone('ready');pg.wait_for_timeout(950);assert bg()==('rgb(44, 52, 46)' if theme=='dark' else 'rgb(236, 245, 237)')
    assert pg.locator('.hero').get_attribute('aria-label')=='Отключить' and pg.locator('#home-latency').inner_text()=='227 мс'
    assert pg.locator('.dial-trace').count()==4 and pg.locator('.dial-trace').first.evaluate("e=>getComputedStyle(e).stroke")=='rgb(174, 240, 188)'
    assert pg.locator('.dial-left circle').first.evaluate("e=>getComputedStyle(e).fill")=='rgb(174, 234, 187)'
    assert pg.locator('.win-dial').evaluate("e=>Math.abs(e.clientWidth*.74-e.querySelector('button').offsetWidth)<1.5")
    if theme=='dark' and preview!='-':pg.locator('.win-dial').screenshot(path=preview)
    pg.locator('#dock [data-act="regions"]').tap();pg.wait_for_selector('.metric');assert pg.locator('.metric').inner_text()=='227 мс'
    pg.evaluate("stTest.latencyMs=750;stTest.measuredAt=Date.now()");wait(pg,"document.querySelector('.metric')?.textContent==='750 мс'")
    pg.evaluate("stTest.measuredAt=Date.now()-121000");wait(pg,"document.querySelector('.metric')?.textContent==='Нет замера'")
    pg.locator('[data-act=askchecks]').tap();pg.locator('[data-act=startchecks]').tap()
    pg.evaluate("rowsTest={running:false,phase:'done',rows:Object.fromEntries(['de','nl','fi','ca'].map((k,i)=>[k,{state:'measured',ms:[227,256,178,315][i],at:Date.now()}]))}")
    for k,n in [('de',227),('nl',256),('fi',178),('ca',315)]:
        wait(pg,"a=>document.querySelector('[data-region='+a[0]+'] .stack small')?.textContent.includes(a[1]+' мс')",arg=[k,n])
    assert pg.evaluate("calls.filter(c=>c==='startScan').length===1&&!calls.includes('write')&&!calls.includes('disconnect')")
    pg.locator('#dock [data-act=home]').tap();pg.locator('.hero').tap();tone('busy');wait(pg,"document.querySelector('.hero')?.disabled===true")
    pg.evaluate("stTest={state:'off'}");tone('off');pg.wait_for_timeout(250);assert bg()=='rgb(247, 140, 80)'
    assert pg.evaluate("calls.filter(c=>c==='connect').length===1&&calls.filter(c=>c==='disconnect').length===1") and not errors
    pg.locator('[data-act=settings]').tap();pg.wait_for_selector('#release-settings')
    settings=pg.locator('#content').inner_text()
    for title in ('Регион выхода','Маршрутизация','Правила для сайтов','Значки сайтов'):assert title not in settings
    assert 'Оформление' in settings and 'Обновления' in settings and 'Повтор при обрыве' in settings
    pg.locator('[data-act=back]').first.tap();pg.locator('#dock [data-act=routes]').tap();pg.wait_for_selector('.routes')
    assert pg.locator('#dock [data-act=regions]').count()==1

    ctx.close();z.close()
 ctx=b.new_context(viewport={'width':360,'height':780},is_mobile=True,has_touch=True)
 pg,errors,z=load(ctx,previous,new=False)
 pg.wait_for_selector('#release-banner:not([hidden])');assert 'Flaryo 1.0.1' in pg.locator('#release-banner').inner_text()
 pg.locator('#release-banner [data-release=open]').tap();assert pg.evaluate("calls.includes('release')");assert not errors;z.close()
 b.close()
print('PASS APK Web UI: connect/cancel-ready/disconnect, native progress arc, exact desktop connected colors, vector + geometry, latest and stale latency, 4 country results, 320/360dp, two themes, old 1.0.0 update banner/link with 1.0.1 metadata.')

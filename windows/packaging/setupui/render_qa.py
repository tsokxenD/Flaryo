"""Chromium-only visual/DOM regression. This is not a Windows Shell/installer test."""
import argparse, base64, json
from pathlib import Path
from playwright.sync_api import sync_playwright
ap=argparse.ArgumentParser();ap.add_argument('--chromium',required=True);ap.add_argument('--out',required=True,type=Path)
a=ap.parse_args();a.out.mkdir(parents=True,exist_ok=True);D=Path(__file__).parent
base={'cap':'fixture','path':r'C:\Users\User\AppData\Local\Programs\Flaryo','desktop':True,'start':True,'startup':False,'preview':False,'upgrade':False}
def generate(**flags):
 def asset(n):return base64.b64encode((D/n).read_bytes()).decode()
 return (D/'view.html').read_text().replace('__NONCE__','testnonce').replace('__FONT__',asset('inter.woff2')).replace('__MARK__',asset('mark.svg')).replace('__VERSION__','1.0.1a').replace('__BOOT__',json.dumps({**base,**flags}))
with sync_playwright() as p:
 b=p.chromium.launch(executable_path=a.chromium)
 for scale in [1,1.5,2]:
  page=b.new_page(viewport={'width':684,'height':525},device_scale_factor=scale)
  page.set_default_timeout(3000)
  page.set_content(generate());page.evaluate('document.fonts.ready');page.wait_for_timeout(300)
  page.evaluate(r"""()=>{window.test={folder:{},log:[]};window.chooseFolder=async()=>test.folder;window.startInstall=async(...args)=>{test.log.push(args);return {ok:true}};window.finish=async(...args)=>test.log.push(args)}""")
  assert page.locator('body').evaluate('(el)=>el.scrollWidth<=innerWidth')
  assert page.locator('.content').evaluate('(el)=>el.scrollHeight<=el.clientHeight+1')
  if scale==1:page.screenshot(path=str(a.out/'Flaryo-Windows-setup-live.png'))
  browse=page.get_by_role('button',name='Изменить…')
  browse.click();assert page.locator('#path').input_value()==base['path']
  page.evaluate("test.folder={error:'Папка недоступна.'}");browse.click();assert page.get_by_role('alert').text_content()=='Папка недоступна.'
  page.evaluate(r"test.folder={path:'D:\\Tools\\Flaryo'}");browse.click();assert page.locator('#path').input_value()==r'D:\Tools\Flaryo'
  page.locator('#startup').focus();page.keyboard.press('Space');assert page.locator('#startup').is_checked()
  page.locator('#startup').uncheck();page.locator('#startup').check();assert page.locator('#startup').is_checked()
  page.keyboard.press('Escape');assert page.evaluate('test.log.pop()')==['fixture',False]
  page.locator('#primary').click();assert page.evaluate('test.log.pop()')==['fixture',True,True,True]
  page.evaluate("flProgress(57,'Копируем компоненты…')");page.wait_for_timeout(45)
  v=page.locator('.track').evaluate('el=>el.firstElementChild.getBoundingClientRect().width/el.getBoundingClientRect().width');assert 0<v<.58,v
  page.wait_for_timeout(280)
  if scale==1:page.screenshot(path=str(a.out/'Flaryo-Windows-progress-live.png'))
  page.evaluate('flComplete({ok:true})');page.wait_for_timeout(300)
  assert page.locator('#launch').is_visible() and page.get_by_role('button',name='Готово').is_visible()
  if scale==1:page.screenshot(path=str(a.out/'Flaryo-Windows-finish-live.png'))
  page.locator('#launch').check();page.locator('#primary').click();assert page.evaluate('test.log.pop()')==['fixture',True]
  page.close();page=b.new_page(viewport={'width':684,'height':525},device_scale_factor=scale);page.set_content(generate(upgrade=True));assert not page.locator('#browse').is_visible() and page.get_by_text('Обновление установленной копии:',exact=False).is_visible()
  page.emulate_media(reduced_motion='reduce');assert page.locator('.fill').evaluate('e=>parseFloat(getComputedStyle(e).transitionDuration)<.002')
  page.close()
 b.close()
print('PASS Chromium: settings / progress / finish; 100/150/200% DPR; direct/label/keyboard controls; returned path/cancel/error; final options; intermediate percentage animation, reduced motion. Native Windows picker/Extract/Registry not covered.')

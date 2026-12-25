import json,pathlib,os,subprocess,sys,tempfile,time
from PIL import Image,ImageChops
from playwright.sync_api import sync_playwright
old,new,chrome,out=sys.argv[1:];out=pathlib.Path(out);out.mkdir(exist_ok=True,parents=True)
with sync_playwright() as pw:
 browser=pw.chromium.launch(executable_path=chrome,args=['--no-sandbox'])
 for i,binary in enumerate([old,new]):
  with tempfile.TemporaryDirectory() as data:
   ready=pathlib.Path(data)/'ready';p=subprocess.Popen([binary,'-no-browser','-data-dir',data,'-ready-file',str(ready)])
   try:
    for _ in range(300):
     if ready.exists():break
     time.sleep(.02)
    u=json.loads(ready.read_text())['dashboard'];page=browser.new_page(viewport={'width':1120,'height':680},color_scheme='dark',reduced_motion='reduce');page.goto(u);page.locator('#welcome-skip').click()
    for theme in ['dark','light']:
     page.locator('#quick-prefs').click()
     if i:page.locator('#open-themes').click()
     page.locator('[data-theme-choice='+theme+']').click();page.wait_for_timeout(250);page.locator('#rail [data-page=home]').click();page.mouse.move(1080,620);page.evaluate('document.fonts.ready');page.wait_for_timeout(350);page.screenshot(path=str(out/(str(i)+'-'+theme+'.png')),animations='disabled')
    page.close()
   finally:p.terminate();p.wait()
 browser.close()
for theme in ['dark','light']:
 a,b=[Image.open(out/(str(i)+'-'+theme+'.png')).convert('RGB') for i in range(2)]
 d=ImageChops.difference(a,b);print(theme,'identical' if d.getbbox() is None else str(d.getbbox())+' changed')
 if d.getbbox() is not None:raise SystemExit(1)

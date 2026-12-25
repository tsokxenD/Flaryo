"""Live Flaryo dashboard in local Chromium; only release/update backend
responses are simulated, so no installer, download or user PC is touched."""
import json, os, sys, subprocess, tempfile, time
from pathlib import Path
from playwright.sync_api import sync_playwright, expect
binary,chromium=map(str,map(Path,sys.argv[1:3]))
proof=Path(sys.argv[3])
proof.mkdir(exist_ok=True,parents=True)
with tempfile.TemporaryDirectory() as tmp:
 ready=Path(tmp)/'ready';proc=subprocess.Popen([binary,'-no-browser','-data-dir',tmp,'-ready-file',str(ready)],env=dict(os.environ,EMBERLANE_QA_OFFLINE_ICONS='1'))
 try:
  for _ in range(500):
   if ready.exists():break
   if proc.poll() is not None:raise RuntimeError('Flaryo exited')
   time.sleep(.02)
  url=json.loads(ready.read_text())['dashboard'];actions=[];mock={'state':'idle'}
  with sync_playwright() as pw:
   browser=pw.chromium.launch(executable_path=chromium,args=['--no-sandbox'])
   page=browser.new_page(viewport={'width':1120,'height':680});err=[]
   page.on('pageerror',lambda e:err.append(str(e)))
   def status(route):
    upstream=route.fetch();data=upstream.json();data['update']={'state':'available','latest':'1.0.2','installable':True};data['binaryUpdate']=dict(mock);route.fulfill(response=upstream,json=data)
   def action(route):
    data=route.request.post_data_json
    if data.get('op')=='updateInstall':
     actions.append(data);mock.update(state='downloading',bytes=1500000,total=5000000);route.fulfill(json={'ok':True})
    elif data.get('op')=='updateCancel':
     actions.append(data);mock.update(state='cancelled',message='Обновление отменено.');route.fulfill(json={'ok':True})
    else:route.continue_()
   page.route('**/api/status',status);page.route('**/api/action',action)
   page.goto(url);page.locator('#welcome-skip').click();page.locator('#quick-prefs').click();expect(page.locator('#update-heading')).to_have_text('Установлена версия 1.0.1a')
   expect(page.locator('#update-open')).to_be_visible();page.locator('#update-open').click()
   expect(page.locator('#update-confirm')).to_be_visible();page.locator('#update-not-now').click();assert not actions
   page.locator('#update-open').click();page.locator('#update-accept').click()
   expect(page.locator('#update-progress')).to_be_visible();assert actions==[{'op':'updateInstall','host':'1.0.2'}],actions
   page.screenshot(path=str(proof/'update-progress.png'));page.locator('#update-cancel').click()
   expect(page.locator('#update-status')).to_contain_text('Обновление отменено');assert actions[-1]['op']=='updateCancel';assert not err,err
   page.screenshot(path=str(proof/'update-cancelled.png'));browser.close()
  print('PASS: live dashboard suffix, explicit update confirmation, cancel before start, progress and cancellation state; update API responses were simulated.')
 finally:
  proc.terminate();proc.wait(timeout=5)

import json,os,pathlib,subprocess,sys,tempfile,time
from urllib.request import urlopen,Request
from playwright.sync_api import sync_playwright,expect
binary,chrome=sys.argv[1:]
with tempfile.TemporaryDirectory() as data:
 ready=pathlib.Path(data)/'ready';p=subprocess.Popen([binary,'-no-browser','-data-dir',data,'-ready-file',str(ready)])
 try:
  for i in range(300):
   if ready.exists():break
   time.sleep(.02)
  u=json.loads(ready.read_text())['dashboard'];get=lambda:json.load(urlopen(u+'api/status'))
  with sync_playwright() as pw:
   browser=pw.chromium.launch(executable_path=chrome,args=['--no-sandbox']);page=browser.new_page(viewport={'width':1080,'height':680});err=[];page.on("pageerror",lambda e:err.append(str(e)));page.goto(u);page.locator('#welcome-skip').click();page.locator('#rail [data-page=routes]').first.click();page.locator('#sites-tab').click()
   page.locator('#domain').fill('https://example.org/path?q=1 ; *.site.example, https://example.org/repeat')
   page.locator('#domain').press('Enter');expect(page.locator('.dom-name')).to_have_count(2)
   assert {x['host']:x['subdomains'] for x in get()['config']['rules']}=={'example.org':False,'site.example':True}
   assert get()['tor']['state']=='off' and not get()['proxy']['enabled']
   page.locator('#domain').evaluate("""i=>{const d=new DataTransfer();d.setData('text','https://docs.example/a\\nblog.example\\n*.cdn.example');i.dispatchEvent(new ClipboardEvent('paste',{clipboardData:d,bubbles:true,cancelable:true}))}""")
   assert 'docs.example, blog.example, *.cdn.example'==page.locator('#domain').input_value()
   page.locator('#domain').press('Enter');expect(page.locator('.dom-name')).to_have_count(5)
   assert {x['host'] for x in get()['config']['rules']}=={'example.org','site.example','docs.example','blog.example','cdn.example'}
   page.locator('#domain').fill('ok.example 127.0.0.1');page.locator('#domain').press('Enter');page.wait_for_timeout(350);assert len(get()['config']['rules'])==5
   assert not err,err;browser.close()
  print('PASS: live dashboard full URL, multiple separators, duplicate list, wildcard, clipboard newlines, rejected batch unchanged.')
 finally:p.terminate();p.wait()

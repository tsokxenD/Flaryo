"""Compare isolated Go core only; no physical Windows measurement claimed."""
import json,os,pathlib,statistics,subprocess,sys,tempfile,time,urllib.request
def metric(pid):
 result={}
 for f,labels in [('status',('VmRSS','VmHWM','Threads')),('smaps_rollup',('Rss','Pss','Private_Clean','Private_Dirty'))]:
  try:
   for l in pathlib.Path(f'/proc/{pid}/{f}').read_text().splitlines():
    if ':' in l and l.split(':')[0] in labels:result[l.split(':')[0]]=int(l.split(':',1)[1].split()[0])
  except OSError:pass
 return result
def probe(binary):
 out=[]
 for n in range(5):
  with tempfile.TemporaryDirectory() as data:
   pth=pathlib.Path(data)/'ready';start=time.perf_counter()
   p=subprocess.Popen([binary,'-no-browser','-ready-file',str(pth),'-data-dir',data],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
   try:
    for _ in range(500):
     if pth.exists():break
     time.sleep(.004)
    url=json.loads(pth.read_text())['dashboard'];open_time=0
    def get():
     with urllib.request.urlopen(url+'api/status',timeout=3) as r:return json.load(r)
    a=get();assert a['tor']['state']=='off';open_time=(time.perf_counter()-start)*1000
    time.sleep(.15);a=metric(p.pid);requests=[];mar=time.perf_counter()
    for _ in range(150):
     ts=time.perf_counter();get();requests.append((time.perf_counter()-ts)*1000)
    b=metric(p.pid);time.sleep(.2);out.append({'readyMs':round(open_time,2),'statusMs':round(statistics.median(requests),3),'idle':a,'afterWorkload':b,'reclaimed':metric(p.pid)})
   finally:p.terminate();p.wait(timeout=5)
 return {'samples':out,'readyMedianMs':statistics.median(x['readyMs'] for x in out),'statusMedianMs':statistics.median(x['statusMs'] for x in out),'privateMedianKiB':statistics.median(x['afterWorkload'].get('Private_Clean',0)+x['afterWorkload'].get('Private_Dirty',0) for x in out),'rssMedianKiB':statistics.median(x['afterWorkload'].get('VmRSS',0) for x in out)}
res={'environment':'Linux x64 isolated container, core-only, no desktop, no Tor or WebView2. Not a Windows RAM measurement.','original':probe(sys.argv[1]),'optimized':probe(sys.argv[2])};print(json.dumps(res,indent=2))

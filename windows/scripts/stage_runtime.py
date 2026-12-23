#!/usr/bin/env python3
"""Stage only a pinned Expert Bundle subset. Never execute or extract arbitrary archive paths."""
import argparse,hashlib,json,shutil,tarfile
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
def check(b):return hashlib.sha256(b).hexdigest()
def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('bundle',type=Path);a=p.parse_args()
 m=json.loads((ROOT/'packaging'/'runtime-lock.json').read_text()); buf=a.bundle.read_bytes()
 if check(buf)!=m['archiveSHA256']:raise SystemExit('Wrong upstream archive SHA-256; nothing staged.')
 dst=ROOT/'payload'; now=dst/'tor-runtime';found={}
 with tarfile.open(a.bundle,'r:gz') as arc:
  for member in arc:
   if not member.isfile() or member.size>32*1024*1024: continue
   name=member.name.removeprefix('./')
   for rel,digest in m['members'].items():
    if name!=rel and not name.endswith('/'+rel): continue
    if rel in found:raise SystemExit('Ambiguous archive member: '+rel)
    file=arc.extractfile(member);raw=file.read() if file else b''
    if check(raw)!=digest:raise SystemExit('Wrong member SHA-256: '+rel)
    found[rel]=raw
 if set(found)!=set(m['members']):raise SystemExit('Incomplete archive: '+','.join(set(m['members'])-set(found)))
 if now.exists():raise SystemExit('Use a fresh payload directory; existing runtime will not be overwritten.')
 now.mkdir(parents=True)
 for rel,raw in found.items():
  f=now/rel;f.parent.mkdir(parents=True,exist_ok=True);f.write_bytes(raw)
 for n in ('Expert-Bundle-16.0.4.original-package.sha256','Expert-Bundle-16.0.4.original-package.asc'):
  shutil.copy2(ROOT/'packaging'/n,now/n)
 for n in ['Go-LICENSE.txt','Go-xsys-LICENSE.txt','WebView2-bindings-LICENSE.txt','WinLoader-LICENSE.txt']:
  shutil.copy2(ROOT/'notices'/n,dst/n)
 shutil.copytree(ROOT/'notices',dst/'notices',dirs_exist_ok=True)
 shutil.copy2(ROOT/'assets/emberlane.ico',dst/'Emberlane.ico')
 for k,v in [('Установка.txt','Начало.txt'),('Проверка.txt','Проверка.txt')]:shutil.copy2(ROOT/'packaging'/k,dst/v)
 print('Staged',len(found),'verified upstream files, icon and notices.')
if __name__=='__main__':main()

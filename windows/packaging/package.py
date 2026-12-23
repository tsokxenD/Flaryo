#!/usr/bin/env python3
"""Emit bounded per-user NSIS payload and validate the ZIP/PE by re-extraction."""
import hashlib, json, os, re, shutil, subprocess, zipfile
from pathlib import Path
ROOT=Path(__file__).resolve().parent.parent
P=ROOT/'payload'
S=ROOT/'packaging'
REL=ROOT/'release'
REL.mkdir(exist_ok=True)
NSIS=Path(os.environ.get('MAKENSIS',ROOT/'toolkit/nsis-root/usr/bin/makensis'))
SEVEN=Path(os.environ.get('SEVENZIP',ROOT/'toolkit/seven/usr/lib/7zip/7z'))
files=sorted(f for f in P.rglob('*') if f.is_file() and not f.is_symlink())
assert all(not re.search(r'[\x00-\x1f"$]',str(f.relative_to(P))) for f in files)
assert all((P/k).is_file() for k in ('Emberlane.exe','Emberlane.ico','tor-runtime/tor/tor.exe','tor-runtime/tor/pluggable_transports/lyrebird.exe','tor-runtime/data/geoip'))
inst=[];rem=[]
for f in files:
    rel=f.relative_to(P)
    parent=str(rel.parent).replace('/','\\')
    path=str(rel).replace('/','\\')
    out='$INSTDIR' if parent=='.' else f'$INSTDIR\\{parent}'
    inst.extend([f'SetOutPath "{out}"',f'File "${{PAYLOAD}}/{rel.as_posix()}"'])
    rem.append(f'Delete "$INSTDIR\\{path}"')
for old in ('tor-runtime\\tor\\tor-gencert.exe','tor-runtime\\tor\\pluggable_transports\\conjure-client.exe','tor-runtime\\tor\\pluggable_transports\\README.CONJURE.md'):
    rem.append(f'Delete "$INSTDIR\\{old}"')
for d in sorted({f.parent for f in files if f.parent!=P}|{P/'tor-runtime'},key=lambda d:-len(d.parts)):
    p=str(d.relative_to(P)).replace('/','\\')
    rem.append(f'RMDir "$INSTDIR\\{p}"')
(S/'payload-install.nsh').write_text('\n'.join(inst)+'\n')
for engine in ('xray.exe','LICENSE','SOURCE.txt','upstream-windows-zip.dgst'):
    rem.append(f'Delete "$INSTDIR\\xray-runtime\\{engine}"')
rem.append('RMDir "$INSTDIR\\xray-runtime"')
(S/'payload-remove.nsh').write_text('\n'.join(rem)+'\n')
out=REL/'Emberlane-Setup.exe'
env=dict(os.environ)
if os.name != 'nt': env.setdefault('NSISDIR',str(NSIS.parent.parent/'share/nsis'))
r=subprocess.run([str(NSIS),f'-DPAYLOAD={P}',f'-DOUTFILE={out}',str(S/'Emberlane-Setup.nsi')],cwd=S,env=env,text=True,capture_output=True)
if r.returncode or re.search(r'^warning',r.stdout,re.I|re.M):
    print(r.stdout,r.stderr);raise SystemExit(1)
verify=REL/'verified'
if verify.exists():shutil.rmtree(verify)
verify.mkdir()
subprocess.run([str(SEVEN),'x','-y',f'-o{verify}',str(out)],check=True,stdout=subprocess.DEVNULL)
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
for f in files:
    d=verify/f.relative_to(P)
    assert d.is_file() and sha(d)==sha(f),str(d)
zname=REL/'Emberlane-1.0.0-Windows-Setup.zip'
with zipfile.ZipFile(zname,'w',compression=zipfile.ZIP_DEFLATED,compresslevel=9) as z:
    z.write(out,'Emberlane-Setup.exe')
    z.writestr('Установка.txt',(S/'Установка.txt').read_text().encode('utf-8-sig'))
with zipfile.ZipFile(zname) as z:
    assert not z.testzip() and hashlib.sha256(z.read(out.name)).hexdigest()==sha(out)
m={x.name:{'bytes':x.stat().st_size,'sha256':sha(x)} for x in [out,zname,P/'Emberlane.exe',P/'tor-runtime/tor/tor.exe',P/'tor-runtime/tor/pluggable_transports/lyrebird.exe']}
(REL/'checksum.json').write_text(json.dumps(m,indent=2))
print(json.dumps(m,indent=2))

"""Render native icon frames from original approved local SVGs. Inkscape + Pillow; run from Go project root."""
from pathlib import Path as P
from io import BytesIO
from PIL import Image
import struct,subprocess
sizes=(16,20,24,32,40,48,64,96,128,256)
for src,target in [('desktop','emberlane'),('tray-off','tray-off'),('tray-starting','tray-starting'),('tray-on','tray-on')]:
 svg=P('assets/brand',src+'.svg').read_bytes()
 full=Image.open(BytesIO(subprocess.check_output(['inkscape','--pipe','--export-type=png','--export-filename=-','--export-width=1024','--export-height=1024'],input=svg,stderr=subprocess.DEVNULL))).convert('RGBA')
 data=[];ds=[];off=6+16*len(sizes)
 for n in sizes:
  buf=BytesIO();full.resize((n,n),Image.Resampling.LANCZOS).save(buf,format='PNG',optimize=True);v=buf.getvalue()
  ds.append(struct.pack('<BBBBHHII',n%256,n%256,0,0,1,32,len(v),off));off+=len(v);data.append(v)
  if n==32 and target=='tray-off': P('assets/emberlane-icon.bin').write_bytes(v)
 P('assets',target+'.ico').write_bytes(struct.pack('<HHH',0,1,len(ds))+b''.join(ds)+b''.join(data))

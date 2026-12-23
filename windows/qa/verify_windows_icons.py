"""Verify every original multi-DPI frame against both compiled Windows PE icon groups."""
from pathlib import Path
from struct import unpack_from as U
import sys

def frames_ico(blob):
    typ,count=U('<HH',blob,2)
    assert typ==1
    result={}
    for i in range(count):
        w,h,_,_,_,_,size,off=U('<BBBBHHII',blob,6+i*16)
        assert w==h
        result[w or 256]=blob[off:off+size]
    return result

def groups_pe(blob):
    address=U('<I',blob,60)[0]
    assert blob[address:address+4]==b'PE\0\0'
    n=U('<H',blob,address+6)[0]
    sections=address+24+U('<H',blob,address+20)[0]
    secs=[]
    for i in range(n):
        off=sections+40*i
        secs.append((blob[off:off+8],*U('<IIII',blob,off+8)))
    base=next(raw for name,vs,va,sz,raw in secs if name.startswith(b'.rsrc'))
    def rva(addr):
        return next(raw+addr-va for _,vs,va,sz,raw in secs if va<=addr<va+max(vs,sz))
    def entries(pos):
        count=sum(U('<HH',blob,pos+12))
        return [U('<II',blob,pos+16+8*i) for i in range(count)]
    allData={}
    for typ,node in entries(base):
        if typ not in (3,14):continue
        for name,sub in entries(base+(node&0x7fffffff)):
            for _,leaf in entries(base+(sub&0x7fffffff)):
                va,size=U('<II',blob,base+leaf);ofs=rva(va);allData[typ,name]=blob[ofs:ofs+size]
    for (typ,grp),g in allData.items():
        if typ!=14:continue
        frames={}
        for i in range(U('<H',g,4)[0]):
            w,h,_,_,_,_,size,frame=U('<BBBBHHIH',g,6+i*14)
            data=allData[3,frame];assert len(data)==size and w==h
            frames[w or 256]=data
        yield grp,frames

if __name__=='__main__':
    icon,app,setup=map(Path,sys.argv[1:])
    known=frames_ico(icon.read_bytes())
    assert set(known)=={16,20,24,32,40,48,64,96,128,256}
    for p in (app,setup):
        assert any(frames==known for _,frames in groups_pe(p.read_bytes())),str(p)
    print('PASS: ten exact native icon frames in the application and installer.')

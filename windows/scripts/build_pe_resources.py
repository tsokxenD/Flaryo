"""Rebuild the Windows AMD64 COFF resource from the public ICO and version in app.go.
No extra packages, signing keys, compiler toolchain or external input are required.
"""
import re
import struct
from pathlib import Path
ROOT=Path(__file__).resolve().parent.parent
P=struct.pack
def align(buf):
    buf.extend(b'\0'*((-len(buf))%4))
def utf16(text):
    return (text+'\0').encode('utf-16le')
def version_node(key,value=b'',kind=1,children=()):
    length=len(value)//2 if kind==1 else len(value)
    out=bytearray(P('<HHH',0,length,kind)+utf16(key))
    align(out);out.extend(value)
    for child in children:
        align(out);out.extend(child)
    struct.pack_into('<H',out,0,len(out))
    return bytes(out)
def version_data(version):
    numeric=re.match(r'^(\d+)\.(\d+)\.(\d+)([a-z]?)$',version); major,minor,patch=map(int,numeric.groups()[:3]); rev=ord(numeric.group(4))-ord('a')+1 if numeric.group(4) else 0
    high,low=(major<<16)|minor,(patch<<16)|rev
    vi=P('<13I',0xfeef04bd,0x10000,high,low,high,low,0x3f,0,0x40004,1,0,0,0)
    fields={'FileDescription':'Flaryo for Windows','InternalName':'Flaryo','OriginalFilename':'Emberlane.exe','ProductName':'Flaryo','FileVersion':version,'ProductVersion':version}
    strings=version_node('040904B0',children=[version_node(k,utf16(v)) for k,v in fields.items()])
    trans=version_node('Translation',P('<HH',1033,1200),0)
    return version_node('VS_VERSION_INFO',vi,0,[version_node('StringFileInfo',children=[strings]),version_node('VarFileInfo',children=[trans])])
def resources():
    ico=(ROOT/'assets/emberlane.ico').read_bytes();reserved,kind,count=struct.unpack_from('<HHH',ico)
    assert reserved==0 and kind==1 and 0<count<=256
    names={};group=bytearray(ico[:6])
    for i in range(count):
        p=6+i*16
        sz,loc=struct.unpack_from('<II',ico,p+8);image=ico[loc:loc+sz];assert len(image)==sz
        names[i+2]={1033:image};group.extend(ico[p:p+12]+P('<H',i+2))
    v=re.search(r'^const version = "(\d+\.\d+\.\d+[a-z]?)"$',(ROOT/'app.go').read_text(),re.M).group(1)
    return {3:names,14:{1:{1033:bytes(group)}},16:{1:{1033:version_data(v)}}}
def generate():
    section=bytearray();leaves=[]
    def emit(tree):
        begin=len(section);section.extend(P('<IIHHHH',0,0,0,0,0,len(tree))+b'\0'*8*len(tree))
        for j,(n,obj) in enumerate(sorted(tree.items())):
            entry=begin+16+8*j
            if isinstance(obj,dict):struct.pack_into('<II',section,entry,n,0x80000000|emit(obj))
            else:leaves.append((entry,n,obj))
        return begin
    emit(resources()); reloc=[];todo=[]
    for entry,n,data in leaves:
        offset=len(section);struct.pack_into('<II',section,entry,n,offset)
        section.extend(P('<IIII',0,len(data),0,0));reloc.append(P('<IIH',offset,0,3));todo.append((offset,data))
    for offset,data in todo:
        align(section);struct.pack_into('<I',section,offset,len(section));section.extend(data)
    align(section);rs=b''.join(reloc)
    name=b'.rsrc\0\0\0';headers=P('<HHIIIHH',0x8664,1,0,60+len(section)+len(rs),1,0,0x104)
    headers+=P('<8sIIIIIIHHI',name,0,0,len(section),60,60+len(section),0,len(reloc),0,0x40000040)
    return headers+section+rs+P('<8sIhHBBI',name,0,1,0,3,0,4)
if __name__=='__main__': (ROOT/'icon_windows_amd64.syso').write_bytes(generate())

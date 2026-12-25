import hashlib,json,shutil,subprocess,tempfile,os,sys
from pathlib import Path
root=Path.cwd();old=Path(sys.argv[1]).resolve()
setup=root/'release/Flaryo-1.0.2-Windows-Setup.zip';update=root/'release/Flaryo-1.0.2-Windows-Update.zip'
# Exercise the actual old release's update verifier/transaction against these
# exact new binaries. The old source checkout and real installations are untouched.
with tempfile.TemporaryDirectory() as t:
 d=Path(t);shutil.copytree(old/'internal/updatebundle',d/'internal/updatebundle');(d/'go.mod').write_text('module oldflaryoqa\n\ngo 1.25\n')
 (d/'main.go').write_text(r'''package main
 import("fmt";"os";"path/filepath";"oldflaryoqa/internal/updatebundle")
 func main(){p:=os.Args[1];dig,e:=updatebundle.DigestFile(p);if e!=nil{panic(e)};st,e:=os.Stat(p);if e!=nil{panic(e)};b,e:=updatebundle.Verify(p,dig,st.Size(),"1.0.2");if e!=nil{panic(e)}
 root:=filepath.Join(os.Args[2],"install");stage:=filepath.Join(root,".flaryo-update-fixture");os.MkdirAll(stage,0700)
 for _,n:=range updatebundle.Names{if e:=os.WriteFile(filepath.Join(root,n),[]byte("original-"+n),0600);e!=nil{panic(e)}}
 data:=[]byte("protected routes/profiles/theme");os.WriteFile(filepath.Join(root,"settings.json"),data,0600)
 undo,e:=updatebundle.Apply(root,stage,b,os.Rename);if e!=nil{panic(e)}
 for _,n:=range updatebundle.Names{v,e:=os.ReadFile(filepath.Join(root,n));if e!=nil||updatebundle.Sum(v)!=updatebundle.Sum(b.Files[n]){panic("new binary not installed")}}
 v,_:=os.ReadFile(filepath.Join(root,"settings.json"));if string(v)!=string(data){panic("data modified")}
 if e=undo();e!=nil{panic(e)};for _,n:=range updatebundle.Names{v,e:=os.ReadFile(filepath.Join(root,n));if e!=nil||string(v)!="original-"+n{panic("rollback mismatch")}}
 fmt.Println("1.0.1a verifier accepted exact 1.0.2 ZIP; old transaction replaced only two binaries and rolled back without touching settings.") }
 ''')
 subprocess.run(['go','run','.',update,d],cwd=d,check=True)

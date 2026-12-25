package app.emberlane.proxy;
import java.io.*;import java.net.URI;import java.nio.charset.StandardCharsets;import java.util.concurrent.atomic.AtomicBoolean;import java.util.concurrent.atomic.AtomicLong;
/** Exercised by real DownloadWire, the exact version/identity/hash validators and streamed response decoder. */
public final class UpdateSecurityTest{
 static int passed=0;
 static void ok(boolean b){if(!b)throw new AssertionError();}
 interface Work{void run()throws Exception;}
 static void fails(Work f)throws Exception{boolean failed=false;try{f.run();}catch(IOException|IllegalArgumentException ex){failed=true;}ok(failed);passed++;}
 static byte[] bytes(String s){return s.getBytes(StandardCharsets.US_ASCII);}
 static ReleasePolicy.Asset fixture(byte[] b){return new ReleasePolicy.Asset(ReleasePolicy.CURRENT,"1.0.2a","Flaryo-1.0.2a-Android.apk",b.length,"sha256:"+UpdateIntegrity.hex(UpdateIntegrity.digest().digest(b)));}
 static void transfer(ReleasePolicy.Asset a,String response,boolean success)throws Exception{
  InputStream in=new ByteArrayInputStream(bytes(response));DownloadWire.Headers h=DownloadWire.headers(in);ByteArrayOutputStream out=new ByteArrayOutputStream();AtomicLong n=new AtomicLong();
  if(success){DownloadWire.receive(in,h,out,a,()->true,n::set);ok(n.get()==a.size&&a.sha.equals(UpdateIntegrity.hex(UpdateIntegrity.digest().digest(out.toByteArray()))));passed++;}
  else fails(()->DownloadWire.receive(in,h,out,a,()->true,n::set));
 }
 public static void main(String[] args)throws Exception{
  ok(ReleasePolicy.compare("1.0.1a","1.0.1")>0&&ReleasePolicy.compare("1.0.1b","1.0.1a")>0&&ReleasePolicy.compare("1.0.2","1.0.1z")>0&&ReleasePolicy.compare("1.0.1a","1.0.1a")==0);passed++;
  for(String invalid:new String[]{"1.0.1aa","1.0.1A","1.0.1-alpha","1.0.1+dev","1.0.1/","1.0.01a","v1.0.1a"}){ok(!ReleasePolicy.stable(invalid));passed++;}
  ReleasePolicy.Asset a=fixture(bytes("abcdef"));URI source=URI.create(a.url());
  ok(ReleasePolicy.redirect(a,source,"https://release-assets.githubusercontent.com/github-production-release-asset/1508371923/abcdef01-2345-6789-ffff-0123456789ab?sig=test").getHost().equals("release-assets.githubusercontent.com"));passed++;
  for(String bad:new String[]{"http://release-assets.githubusercontent.com/github-production-release-asset/1508371923/abcdef01?x=1",
   "https://evil.example/asset.apk","https://release-assets.githubusercontent.com.evil.example/github-production-release-asset/1508371923/abcdef01?x=1","https://release-assets.githubusercontent.com/github-production-release-asset/8888/abcdef01?x=1",
   "https://github.com/other/Flaryo/releases/download/v1.0.2a/Flaryo-1.0.2a-Android.apk","https://github.com/tsokxenD/Flaryo/releases/download/v1.0.2a/Other.apk",
   "https://x@release-assets.githubusercontent.com/github-production-release-asset/1508371923/abcdef01?x=1","https://github.com:443/tsokxenD/Flaryo/releases/download/v1.0.2a/Flaryo-1.0.2a-Android.apk",
   "https://release-assets.githubusercontent.com/github-production-release-asset/1508371923/abcdef01?x=1#fragment","/redirect/elsewhere","https://release-assets.githubusercontent.com/github-production-release-asset/1508371923/abcdef01?x=1\r\nX-Bad: 1"})
   fails(()->ReleasePolicy.redirect(a,source,bad));
  transfer(a,"HTTP/1.1 200 OK\r\nContent-Length: 6\r\n\r\nabcdef",true);
  transfer(a,"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n3\r\nabc\r\n3\r\ndef\r\n0\r\n\r\n",true);
  transfer(a,"HTTP/1.1 200 OK\r\n\r\nabcdef",true);
  transfer(a,"HTTP/1.1 200 OK\r\nContent-Length: 6\r\n\r\nabcdeg",false);
  transfer(a,"HTTP/1.1 200 OK\r\nContent-Length: 6\r\n\r\nabc",false);
  transfer(a,"HTTP/1.1 200 OK\r\nContent-Length: 7\r\n\r\nabcdefg",false);
  transfer(a,"HTTP/1.1 200 OK\r\n\r\nabcdefg",false);
  transfer(a,"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n7\r\nabcdefg\r\n0\r\n\r\n",false);
  transfer(a,"HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nContent-Length: 6\r\n\r\nabcdef",false);
  transfer(a,"HTTP/1.1 403 Forbidden\r\nContent-Length: 6\r\n\r\nabcdef",false);
  transfer(a,"HTTP/1.1 206 Partial Content\r\nContent-Length: 6\r\n\r\nabcdef",false);
  fails(()->DownloadWire.headers(new ByteArrayInputStream(bytes("HTTP/1.1 200 OK\r\nContent-Length: 1\r\nContent-Length: 6\r\n\r\n"))));
  fails(()->DownloadWire.receive(new ByteArrayInputStream(bytes("abcdef")),new DownloadWire.Headers(200),new ByteArrayOutputStream(),a,()->false,n->{}));
  byte[][] real={bytes("cert1")},fake={bytes("cert2")};
  String pkg="app.emberlane.preview.next";ok(UpdateIntegrity.identity(pkg,"1.0.1a",19,real,pkg,"1.0.2a",20,real,a));passed++;
  ok(!UpdateIntegrity.identity(pkg,"1.0.1a",19,real,"other.app","1.0.2a",20,real,a));passed++;
  ok(!UpdateIntegrity.identity(pkg,"1.0.1a",19,real,pkg,"1.0.1a",20,real,a));passed++;
  ok(!UpdateIntegrity.identity(pkg,"1.0.1a",19,real,pkg,"1.0.2a",19,real,a));passed++;
  ok(!UpdateIntegrity.identity(pkg,"1.0.1a",19,real,pkg,"1.0.2a",20,fake,a));passed++;
  ok(!UpdateIntegrity.identity(pkg,"1.0.1a",19,real,pkg,"1.0.2a",20,null,a));passed++;
  ok(!UpdateIntegrity.identity(pkg,"1.0.3",30,real,pkg,"1.0.2a",31,real,a));passed++;
  ReleasePolicy.Asset missing=new ReleasePolicy.Asset(a.repo,a.version,a.name,a.size,"");ok(!missing.verified()&&!UpdateIntegrity.identity(pkg,"1.0.1a",19,real,pkg,"1.0.2a",20,real,missing));passed++;
  if(args.length>0){
   // Download the actually published 1.0.1 asset through the production DownloadWire.
   // This is a standalone smoke test; the installed-version check still blocks downgrade.
   ReleasePolicy.Asset realAsset=new ReleasePolicy.Asset(ReleasePolicy.CURRENT,"1.0.1","Flaryo-1.0.1-Android.apk",19323860,"sha256:b6a9455facd3acc56a9e58f15bd72987ac9fb83a83586824a03790dc9a63569c");
   File f=new File(args[0]);AtomicLong last=new AtomicLong();try{new DownloadWire().download(realAsset,0,()->true,f,n->{ok(n>=last.get());last.set(n);});ok(last.get()==realAsset.size);UpdateIntegrity.hash(f,realAsset,()->true);passed++;System.out.println("PASS production GitHub HTTPS/CDN streaming download and full published SHA-256");}finally{f.delete();}
  }
  System.out.println("PASS "+passed+" updater security scenarios");
 }
}

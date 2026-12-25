package app.emberlane.proxy;
import java.io.*;import java.net.*;import java.nio.charset.StandardCharsets;import java.security.KeyStore;import java.util.concurrent.*;import java.util.concurrent.atomic.*;import javax.net.ssl.*;
/** Real JVM TLS, hostname validation, SOCKS5 authentication and redirect flow against isolated fixtures. */
public final class UpdateSocketTest {
 static SSLContext ctx;static final String CDN="release-assets.githubusercontent.com";
 static void ok(boolean b){if(!b)throw new AssertionError();}
 static byte[] bytes(String s){return s.getBytes(StandardCharsets.US_ASCII);}
 static String take(DataInputStream d)throws IOException{byte[] b=new byte[d.readUnsignedByte()];d.readFully(b);return new String(b,StandardCharsets.US_ASCII);}
 static final byte[] payload=bytes("abcdefg-Hello verified APK fixture");
 static final ReleasePolicy.Asset a=new ReleasePolicy.Asset(ReleasePolicy.CURRENT,"1.0.2a","Flaryo-1.0.2a-Android.apk",payload.length,"sha256:"+UpdateIntegrity.hex(UpdateIntegrity.digest().digest(payload)));
 static File run(String bad,boolean expected,BooleanSupplierControl mode)throws Exception{
  ServerSocket server=new ServerSocket(0,4,InetAddress.getByName("127.0.0.1"));server.setSoTimeout(3500);
  FutureTask<Void> task=new FutureTask<>(()->{for(int j=0;j<("badRedirect".equals(bad)||"routeLost".equals(bad)?1:2);j++){
   try(Socket s=server.accept()){
    s.setSoTimeout(5000);DataInputStream in=new DataInputStream(s.getInputStream());OutputStream o=s.getOutputStream();
    ok(in.readUnsignedByte()==5&&in.readUnsignedByte()==1&&in.readUnsignedByte()==2);o.write(new byte[]{5,2});o.flush();
    ok(in.readUnsignedByte()==1&&take(in).equals("flaryo-apk-update")&&take(in).equals("x"));o.write(new byte[]{1,0});o.flush();
    ok(in.readUnsignedByte()==5&&in.readUnsignedByte()==1&&in.readUnsignedByte()==0&&in.readUnsignedByte()==3);
    String host=take(in);ok(host.equals(j==0?"github.com":CDN)&&in.readUnsignedShort()==443);o.write(new byte[]{5,0,0,1,127,0,0,1,1,1});o.flush();
    try(SSLSocket ssl=(SSLSocket)ctx.getSocketFactory().createSocket(s,"localhost",server.getLocalPort(),true)){
     ssl.setUseClientMode(false);ssl.startHandshake();
     BufferedReader r=new BufferedReader(new InputStreamReader(ssl.getInputStream(),StandardCharsets.US_ASCII));
     String first=r.readLine();ok(first.startsWith(j==0?"GET /tsokxenD/Flaryo/releases/download/v1.0.2a/Flaryo-1.0.2a-Android.apk HTTP/1.1":"GET /github-production-release-asset/1508371923/abcdef01-2345?sig=test HTTP/1.1"));
     boolean hostOk=false;for(String h;(h=r.readLine())!=null&&!h.isEmpty();){ok(!h.startsWith("Authorization:")&&!h.startsWith("Cookie:"));if(h.equals("Host: "+host))hostOk=true;}ok(hostOk);
     OutputStream out=ssl.getOutputStream();
     if(j==0){
      String location="badRedirect".equals(bad)?"https://evil.example/hosted.apk":"https://"+CDN+"/github-production-release-asset/1508371923/abcdef01-2345?sig=test";
      if("routeLost".equals(bad))mode.current.set(false);
      out.write(bytes("HTTP/1.1 302 Found\r\nLocation: "+location+"\r\nContent-Length: 0\r\n\r\n"));out.flush();
     }else{
      out.write(bytes("HTTP/1.1 200 OK\r\nContent-Length: "+payload.length+"\r\n\r\n"));
      byte[] send=payload.clone();if("badHash".equals(bad))send[0]^=1;out.write(send);out.flush();
     }
    }
   }
  }return null;});Thread thread=new Thread(task);thread.setDaemon(true);thread.start();
  File f=File.createTempFile("update-test-",".apk");try{
   AtomicLong count=new AtomicLong();try {new DownloadWire().download(a,server.getLocalPort(),mode.current::get,f,n->{ok(n>=count.get());count.set(n);});ok(expected&&count.get()==a.size);UpdateIntegrity.hash(f,a,()->true);}
   catch(IOException|IllegalArgumentException ex){ok(!expected);}
   task.get(5,TimeUnit.SECONDS);return f;
  }finally{server.close();f.delete();}
 }
 static class BooleanSupplierControl{AtomicBoolean current=new AtomicBoolean(true);}
 public static void main(String[] args)throws Exception{
  KeyStore key=KeyStore.getInstance("PKCS12");char[] pp="fixture-only".toCharArray();
  try(InputStream f=new FileInputStream(args[0])){key.load(f,pp);}
  KeyManagerFactory k=KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm());k.init(key,pp);
  TrustManagerFactory t=TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm());t.init(key);
  ctx=SSLContext.getInstance("TLS");ctx.init(k.getKeyManagers(),t.getTrustManagers(),null);SSLContext.setDefault(ctx);
  run("",true,new BooleanSupplierControl());run("badHash",false,new BooleanSupplierControl());run("badRedirect",false,new BooleanSupplierControl());run("routeLost",false,new BooleanSupplierControl());
  System.out.println("PASS 4 real TLS/SOCKS5 scenarios: official URL/CDN, streamed SHA verification, wrong hash, untrusted redirect, changed route stops before second request.");
 }
}

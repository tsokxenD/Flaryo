package app.emberlane.proxy;
import java.io.*;import java.net.*;import java.nio.charset.StandardCharsets;import java.security.*;import java.util.*;import java.util.function.*;import javax.net.ssl.*;
/** Streaming APK download over the same selected route as the metadata check.
 * No cookies/auth, raw direct retry, arbitrary links, resume, or trust bypass. */
final class DownloadWire {
 private volatile boolean stopped;private Socket active;
 static final long TOTAL_NS=20L*60*1000000000L,CONNECT_NS=20L*1000000000L;
 interface Progress {void bytes(long n);}
 synchronized void cancel(){stopped=true;if(active!=null)try{active.close();}catch(IOException ignored){}}
 private synchronized void track(Socket s)throws IOException{if(stopped){s.close();throw new InterruptedIOException();}active=s;}
 private boolean live(BooleanSupplier route){return !stopped&&route.getAsBoolean();}
 private void check(BooleanSupplier route)throws IOException{if(!live(route))throw new InterruptedIOException();}
 void download(ReleasePolicy.Asset a,int port,BooleanSupplier route,File part,Progress progress)throws Exception{
  if(!a.verified()||port<0||port>65535)throw new IOException("invalid download");URI target=URI.create(a.url());long end=System.nanoTime()+TOTAL_NS;
  for(int hop=0;hop<=3;hop++){
   check(route);String host=target.getHost();long connectEnd=Math.min(end,System.nanoTime()+CONNECT_NS);
   try(Socket raw=port>0?MoatWire.connect(port,host,"flaryo-apk-update",connectEnd):new Socket(Proxy.NO_PROXY)){
    track(raw);check(route);if(port==0)raw.connect(new InetSocketAddress(host,443),Math.min(5000,MoatWire.timeLeft(connectEnd)));
    SSLSocketFactory factory=(SSLSocketFactory)SSLSocketFactory.getDefault();
    try(SSLSocket tls=(SSLSocket)factory.createSocket(raw,host,443,true)){
     track(tls);SSLParameters params=tls.getSSLParameters();params.setEndpointIdentificationAlgorithm("HTTPS");params.setServerNames(Collections.singletonList(new SNIHostName(host)));tls.setSSLParameters(params);
     tls.setSoTimeout(MoatWire.timeLeft(connectEnd));tls.startHandshake();check(route);
     String path=target.getRawPath()+(target.getRawQuery()==null?"":"?"+target.getRawQuery());
     OutputStream out=tls.getOutputStream();out.write(("GET "+path+" HTTP/1.1\r\nHost: "+host+"\r\nUser-Agent: Flaryo-APK-Update\r\nAccept: application/octet-stream\r\nAccept-Encoding: identity\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.US_ASCII));out.flush();
     InputStream incoming=tls.getInputStream();BufferedInputStream in=new BufferedInputStream(new InputStream(){
      private void next()throws IOException{check(route);tls.setSoTimeout(Math.min(20000,MoatWire.timeLeft(end)));}
      public int read()throws IOException{next();return incoming.read();}
      public int read(byte[] b,int off,int n)throws IOException{next();return incoming.read(b,off,n);}
     },32768);
     Headers response=headers(in);
     if(response.code==301||response.code==302||response.code==303||response.code==307||response.code==308){
      if(hop==3)throw new IOException("redirect limit");target=ReleasePolicy.redirect(a,target,response.get("location"));continue;
     }
     if(response.code!=200||response.get("cf-mitigated").equalsIgnoreCase("challenge"))throw new IOException("download unavailable");
     try(FileOutputStream file=new FileOutputStream(part)){receive(in,response,file,a,()->live(route),progress);file.getFD().sync();}
     check(route);return;
    }
   }finally{synchronized(this){active=null;}}
  }throw new IOException("invalid redirects");
 }
 static final class Headers{
  final int code;final Map<String,String> values=new HashMap<>();
  Headers(int code){this.code=code;}
  String get(String key){return values.getOrDefault(key,"");}
 }
 static Headers headers(InputStream in)throws IOException{
  int[] budget={32768};String status=line(in,budget);if(!status.matches("HTTP/1\\.[01] [1-5][0-9]{2}(?: .*)?"))throw new IOException("http status");
  Headers h=new Headers(Integer.parseInt(status.substring(9,12)));for(;;){String s=line(in,budget);if(s.isEmpty())return h;int i=s.indexOf(':');if(i<1||!s.substring(0,i).matches("[!#$%&'*+.^_`|~0-9A-Za-z-]+"))throw new IOException("http header");
   String k=s.substring(0,i).toLowerCase(Locale.ROOT),v=s.substring(i+1).trim();if(k.equals("content-length")||k.equals("transfer-encoding")||k.equals("content-encoding")||k.equals("location")||k.equals("cf-mitigated")){if(h.values.containsKey(k))throw new IOException("duplicate header");h.values.put(k,v);}
  }
 }
 static void receive(InputStream in,Headers h,OutputStream out,ReleasePolicy.Asset a,BooleanSupplier current,Progress progress)throws IOException{
  if(h.code!=200||!a.verified())throw new IOException("status");
  String cl=h.get("content-length"),te=h.get("transfer-encoding"),enc=h.get("content-encoding");
  if(!enc.isEmpty()&&!enc.equalsIgnoreCase("identity"))throw new IOException("content encoding");
  if(!cl.isEmpty()&&(!cl.matches("[0-9]{1,10}")||Long.parseLong(cl)!=a.size||!te.isEmpty()))throw new UpdateIntegrity.Invalid("size");
  if(!te.isEmpty()&&!te.equalsIgnoreCase("chunked"))throw new IOException("transfer encoding");
  MessageDigest d=UpdateIntegrity.digest();byte[] b=new byte[65536];long n=0;progress.bytes(0);
  if(te.equalsIgnoreCase("chunked")){
   for(;;){if(!current.getAsBoolean())throw new InterruptedIOException();String size=line(in,new int[]{8192});int sem=size.indexOf(';');if(sem>=0)size=size.substring(0,sem);
    if(!size.matches("[a-fA-F0-9]{1,8}"))throw new IOException("invalid chunk");long k=Long.parseLong(size,16);if(k==0){int[] budget={16384};while(!line(in,budget).isEmpty()){}break;}
    if(k>a.size-n)throw new UpdateIntegrity.Invalid("size");while(k>0){if(!current.getAsBoolean())throw new InterruptedIOException();int read=in.read(b,0,(int)Math.min(k,b.length));if(read<0)throw new EOFException();if(read==0)continue;out.write(b,0,read);d.update(b,0,read);n+=read;k-=read;progress.bytes(n);}
    if(in.read()!=13||in.read()!=10)throw new IOException("invalid chunk end");
   }
  }else{
   while(cl.isEmpty()||n<a.size){if(!current.getAsBoolean())throw new InterruptedIOException();
    int read=in.read(b,0,cl.isEmpty()?b.length:(int)Math.min(a.size-n,b.length));if(read<0)break;if(read==0)continue;
    if(n+read>a.size)throw new UpdateIntegrity.Invalid("size");out.write(b,0,read);d.update(b,0,read);n+=read;progress.bytes(n);
   }
  }
  if(!current.getAsBoolean())throw new InterruptedIOException();
  if(n!=a.size||!a.sha.equals(UpdateIntegrity.hex(d.digest())))throw new UpdateIntegrity.Invalid("sha256");
 }
 private static String line(InputStream in,int[] budget)throws IOException{
  ByteArrayOutputStream b=new ByteArrayOutputStream();int n;
  while((n=in.read())!=-1){if(--budget[0]<0||b.size()>16384)throw new IOException("header too large");if(n==13){if(in.read()!=10)throw new IOException("line ending");budget[0]--;return b.toString("US-ASCII");}
   if(n<32&&n!=9||n>126)throw new IOException("line ending");b.write(n);}
  throw new EOFException();
 }
}

package app.emberlane.proxy;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import java.util.concurrent.*;
import javax.net.ssl.*;
/** Run locally with an ephemeral private test CA; never changes the trust store of the APK. */
public final class LatencyParityTest{
 static int cases;
 static void ok(boolean b,String why){if(!b)throw new AssertionError(why);}
 static byte[] bytes(String s){return s.getBytes(StandardCharsets.US_ASCII);}
 static class Fake implements MoatWire.Clock{long ns;public long now(){return ns;}void add(long n){ns+=1000000*n;}}
 static class Chunks extends InputStream{
  final byte[][] chunks;final int[] delays;final Fake clock;int index,offset;
  Chunks(Fake t,String[] strings,int... ms){clock=t;delays=ms;chunks=new byte[strings.length][];for(int i=0;i<strings.length;i++)chunks[i]=bytes(strings[i]);}
  public int read(byte[] b,int off,int len){if(index>=chunks.length)return -1;if(offset==0)clock.add(delays[index]);
   byte[] c=chunks[index];int n=Math.min(len,c.length-offset);System.arraycopy(c,offset,b,off,n);offset+=n;if(offset==c.length){index++;offset=0;}return n;}
  public int read(){byte[] b=new byte[1];return read(b,0,1)<0?-1:b[0]&255;}
 }
 static void timing(int first,int rest,int tail)throws Exception{
  Fake clock=new Fake();clock.add(37000); // Service startup and circuit creation before opening the stream.
  ByteArrayOutputStream out=new ByteArrayOutputStream(){public void flush()throws IOException{super.flush();clock.add(523);}};
  String body="{\"IsTor\":true,\"IP\":\"1.1.1.1\"}";
  MoatWire.Response r=MoatWire.exchange(out,new Chunks(clock,new String[]{"HTTP/1.1 200 OK\r\n","Content-Length: "+body.length()+"\r\n\r\n",body},first,rest,tail),"check.torproject.org",clock);
  ok(r.firstByteMs==Math.max(1,first),"first byte");ok(r.headersMs==Math.max(1,first+rest),"headers");
  ok(r.body.equals(body)&&r.status==200,"must validate full body before using frozen time");
  ok(clock.ns/1000000==37000+523+first+rest+tail,"all simulated delay consumed");ok(out.toString("US-ASCII").startsWith("GET /api/ip HTTP/1.1\r\nHost: check.torproject.org\r\n"),"exact desktop endpoint");cases++;
 }
 static SSLContext ctx;
 static String marker="emberlane-route-check-4";
 static String body(String val){return "{\"IsTor\":"+val+",\"IP\":\"1.1.1.1\"}";}
 static class Endpoint implements AutoCloseable {
  final ServerSocket local;final FutureTask<Void> serving;final int port;
  Endpoint(String outcome,boolean slow)throws Exception{
   local=new ServerSocket(0,1,InetAddress.getLoopbackAddress());local.setSoTimeout(3500);port=local.getLocalPort();
   serving=new FutureTask<>(()->{try(Socket s=local.accept()){
     s.setSoTimeout(5000);DataInputStream i=new DataInputStream(s.getInputStream());OutputStream o=s.getOutputStream();
     ok(i.readUnsignedByte()==5&&i.readUnsignedByte()==1&&i.readUnsignedByte()==2,"SOCKS auth");o.write(new byte[]{5,2});o.flush();
     ok(i.readUnsignedByte()==1,"RFC 1929");byte[] tag=new byte[i.readUnsignedByte()];i.readFully(tag);ok(marker.equals(new String(tag,StandardCharsets.US_ASCII)),"route isolation");
     byte[] pass=new byte[i.readUnsignedByte()];i.readFully(pass);o.write(new byte[]{1,0});o.flush();
     ok(i.readUnsignedByte()==5&&i.readUnsignedByte()==1&&i.readUnsignedByte()==0&&i.readUnsignedByte()==3,"SOCKS remote DNS");
     byte[] host=new byte[i.readUnsignedByte()];i.readFully(host);ok("check.torproject.org".equals(new String(host,StandardCharsets.US_ASCII))&&i.readUnsignedShort()==443,"no direct connection/other endpoint");
     if(slow)Thread.sleep(340);o.write(new byte[]{5,0,0,1,127,0,0,1,1,1});o.flush();
     try(SSLSocket ssl=(SSLSocket)ctx.getSocketFactory().createSocket(s,"localhost",port,true)){
      ssl.setUseClientMode(false);ssl.startHandshake();
      BufferedReader req=new BufferedReader(new InputStreamReader(ssl.getInputStream(),StandardCharsets.US_ASCII));
      ok("GET /api/ip HTTP/1.1".equals(req.readLine()),"official path");String h;while((h=req.readLine())!=null&&!h.isEmpty()){}
      OutputStream response=ssl.getOutputStream();String b=outcome;
      if(slow)Thread.sleep(65);response.write(bytes(outcome.equals("redirect")?"HTTP/1.1 302 Found\r\n":"HTTP/1.1 200 OK\r\n"));response.flush();
      if(slow)Thread.sleep(100);
      int n=outcome.equals("truncated")?1000:b.length();
      response.write(bytes("Content-Type: application/json\r\nContent-Length: "+n+"\r\n\r\n"));response.flush();
      if(slow)Thread.sleep(400);response.write(bytes(b));response.flush();
     }
    }return null;});Thread thread=new Thread(serving);thread.setDaemon(true);thread.start();
  }
  public void close()throws Exception{try{serving.get(6,TimeUnit.SECONDS);}finally{local.close();}}
 }
 static void testNetwork()throws Exception{
  long start=System.nanoTime();
  try(Endpoint s=new Endpoint(body("true"),true)){
   TorRouteTelemetry.Sample v=TorRouteTelemetry.sample(s.port,4,k->{ok(k.equals("ip-to-country/1.1.1.1"),"live sample country from same requested stream");return "DE";},()->true);
   long total=(System.nanoTime()-start)/1000000;
   ok(v!=null&&v.country.equals("de"),"verified Germany");
   ok(v.ms>=130&&total-v.ms>=680,"exclude measured SOCKS + post-header body wait while keeping slow headers: "+total+"/"+(v!=null?v.ms:0));cases++;
  }
  for(String cc:new String[]{"de","fi","nl","ca"}){
   marker="region-9-"+cc+"-0";
   try(Endpoint s=new Endpoint(body("true"),false)){
    MoatWire.Reading r=MoatWire.measured(s.port,marker);
    ok(r.ip.equals("1.1.1.1")&&r.firstByteMs>0&&r.firstByteMs<=r.headersMs,"real fixed target and measurements");
    ok(Regions.confirmed(cc,cc.toUpperCase(java.util.Locale.ROOT),r.firstByteMs)&&!Regions.confirmed(cc,"??",r.firstByteMs),"never accept wrong exit for "+cc);cases++;
   }
  }
  marker="emberlane-route-check-4";
  for(String bad:new String[]{"redirect",body("false"),body("\"true\""),"{oops", "truncated"}){
   try(Endpoint s=new Endpoint(bad,false)){ok(TorRouteTelemetry.sample(s.port,4,null,()->true)==null,"invalid/partial proof is not a latency");cases++;}
  }
  try(Endpoint s=new Endpoint(body("true"),false)){
   final boolean[] current={true};ok(TorRouteTelemetry.sample(s.port,4,k->{current[0]=false;return "DE";},()->current[0])==null,"discard result if session changes during country lookup");cases++;
  }
 }
 public static void main(String[] args)throws Exception{
  timing(227,0,924);timing(136,91,633);timing(750,0,0);timing(0,0,10);
  for(String bad:new String[]{"127.0.0.1","::1","10.0.0.1","192.168.3.4","::","not.an.ip","2001:dead::1%lo","dddd.e.e.3","1.2.3.300", "ff01::8","fc00::5","255.255.255.255"})ok(!MoatWire.validIp(bad),"invalid/local IP");cases++;
  ok(MoatWire.validIp("2606:4700:4700::1111")&&MoatWire.validIp("1.1.1.1"),"public literals");cases++;
  KeyStore key=KeyStore.getInstance("PKCS12");char[] pp="fixture-only".toCharArray();
  try(InputStream f=new FileInputStream(args[0])){key.load(f,pp);}
  KeyManagerFactory k=KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm());k.init(key,pp);
  TrustManagerFactory t=TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm());t.init(key);
  ctx=SSLContext.getInstance("TLS");ctx.init(k.getKeyManagers(),t.getTrustManagers(),null);SSLContext.setDefault(ctx);
  testNetwork();System.out.println("PASS "+cases+" native timing/verified-response scenarios (mocked network behind real loopback SOCKS and TLS, plus deterministic stage boundaries)");
 }
}

package app.emberlane.proxy;
import java.net.*;import java.io.*;import java.util.concurrent.*;import java.nio.charset.StandardCharsets;
public final class SocksProtocolTest{
 static void eq(boolean b){if(!b)throw new AssertionError();}
 static byte[] bytes(DataInputStream i,int n)throws IOException{byte[] b=new byte[n];i.readFully(b);return b;}
 public static void main(String[] args)throws Exception{
 try(ServerSocket local=new ServerSocket(0,1,InetAddress.getByName("127.0.0.1"))){
  ExecutorService ex=Executors.newSingleThreadExecutor();Future<?> f=ex.submit(()->{try(Socket s=local.accept()){
   s.setSoTimeout(3000);DataInputStream i=new DataInputStream(s.getInputStream());OutputStream o=s.getOutputStream();
   eq(i.readUnsignedByte()==5&&i.readUnsignedByte()==1&&i.readUnsignedByte()==2);o.write(new byte[]{5,2});o.flush();
   eq(i.readUnsignedByte()==1);eq(new String(bytes(i,i.readUnsignedByte()),StandardCharsets.US_ASCII).equals("probe-test"));
   int n=i.readUnsignedByte();eq(n>=1);for(byte c:bytes(i,n))eq(c>=0x21&&c<=0x7e);o.write(new byte[]{1,0});o.flush();
   eq(i.readUnsignedByte()==5&&i.readUnsignedByte()==1&&i.readUnsignedByte()==0&&i.readUnsignedByte()==3);
   eq(new String(bytes(i,i.readUnsignedByte()),StandardCharsets.US_ASCII).equals("never-resolve-this.invalid"));eq(i.readUnsignedShort()==443);
   o.write(new byte[]{5,0,0,1,127,0,0,1,1,1});o.write(42);o.flush();
   }catch(Exception e){throw new RuntimeException(e);}});
  try(Socket s=MoatWire.connect(local.getLocalPort(),"never-resolve-this.invalid","probe-test",System.nanoTime()+3500000000L)){eq(s.getInputStream().read()==42);}
  f.get(4,TimeUnit.SECONDS);ex.shutdownNow();System.out.println("PASS diagnostic SOCKS via loopback only, printable isolation token, remote DNS for TLS hostname.");
 }}
}

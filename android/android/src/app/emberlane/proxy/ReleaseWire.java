package app.emberlane.proxy;
import java.io.*;import java.net.*;import java.nio.charset.StandardCharsets;
import javax.net.ssl.*;

/** One read-only GET to the fixed public GitHub host. No analytics, cookies or auth,
 * redirects, downloads or automatic installs. DNS goes through SOCKS when up. */
final class ReleaseWire {
 private volatile boolean stopped;private Socket active;
 synchronized void cancel(){stopped=true;if(active!=null)try{active.close();}catch(IOException ignored){}}
 private synchronized void track(Socket s)throws IOException {if(stopped){s.close();throw new InterruptedIOException();}active=s;}
 MoatWire.Response fetch(String repo,boolean useID,int port)throws IOException {
  if(!ReleasePolicy.repo(repo)||port<0||port>65535)throw new IOException("Invalid configuration");
  String host=ReleasePolicy.HOST;long end=System.nanoTime()+12_000_000_000L;
  Socket connection=null;
  try{
   if(port>0){connection=MoatWire.connect(port,host,"emberlane-public-updates",end);track(connection);}
   else {connection=new Socket(Proxy.NO_PROXY);track(connection);connection.connect(new InetSocketAddress(host,443),5000);}
   SSLSocketFactory factory=(SSLSocketFactory)SSLSocketFactory.getDefault();
   try(SSLSocket tls=(SSLSocket)factory.createSocket(connection,host,443,true)){
    track(tls);SSLParameters params=tls.getSSLParameters();params.setEndpointIdentificationAlgorithm("HTTPS");params.setServerNames(java.util.Collections.singletonList(new SNIHostName(host)));tls.setSSLParameters(params);
    tls.setSoTimeout(MoatWire.timeLeft(end));tls.startHandshake();if(stopped)throw new InterruptedIOException();
    String path=useID?ReleasePolicy.ID_PATH:"/repos/"+repo+"/releases?per_page=16";
    String request="GET "+path+" HTTP/1.1\r\nHost: api.github.com\r\nUser-Agent: Flaryo-Release-Check\r\nAccept: application/vnd.github+json\r\nX-GitHub-Api-Version: 2022-11-28\r\nAccept-Encoding: identity\r\nConnection: close\r\n\r\n";
    OutputStream out=tls.getOutputStream();out.write(request.getBytes(StandardCharsets.US_ASCII));out.flush();
    return MoatWire.readResponse(new MoatWire.DeadlineInput(tls,end),768*1024);
   }
  }finally{if(connection!=null)try{connection.close();}catch(IOException ignored){} synchronized(this){active=null;}}
 }
}

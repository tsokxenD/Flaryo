package app.emberlane.proxy;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.Locale;
import javax.net.ssl.*;

/** The loopback Tor SOCKS username isolates diagnostic streams. No user credentials are used. */
final class MoatWire {
    private static final int MAX_BODY=8192,MAX_HEADER=12000;
    static boolean verified(int port){return verified(port,"emberlane-health");}
    static boolean verified(int port,String tag){
        try{Response r=request(port,tag);return r.status==200&&Boolean.TRUE.equals(new org.json.JSONObject(r.body).opt("IsTor"));
        }catch(Exception e){return false;}
    }
    static String diagnosticAddress(int port,String tag)throws Exception{
        Response r=request(port,tag);if(r.status!=200)throw new ProbeStage.Failed("R07");
        final org.json.JSONObject result;try{result=new org.json.JSONObject(r.body);}catch(org.json.JSONException e){throw new ProbeStage.Failed("R07");}
        if(!Boolean.TRUE.equals(result.opt("IsTor")))throw new ProbeStage.Failed("R03");
        String ip=result.optString("IP","").trim();
        if(ip.length()<3||ip.length()>48||!ip.matches("[0-9a-fA-F:.]+")||(!ip.contains(".")&&!ip.contains(":")))throw new ProbeStage.Failed("R06");
        return ip;
    }
    private static Response request(int localPort,String args)throws IOException {
        final String host="check.torproject.org";
        long end=System.nanoTime()+8500000000L;
        try(Socket local=connect(localPort,host,args,end)) {
            SSLSocketFactory factory=(SSLSocketFactory)SSLSocketFactory.getDefault();
            try(SSLSocket tls=(SSLSocket)factory.createSocket(local,host,443,true)){
                SSLParameters params=tls.getSSLParameters();
                params.setEndpointIdentificationAlgorithm("HTTPS");
                params.setServerNames(java.util.Collections.singletonList(new SNIHostName(host)));
                tls.setSSLParameters(params);
                tls.setSoTimeout(timeLeft(end));
                tls.startHandshake();

                OutputStream out=tls.getOutputStream();
                out.write(("GET /api/ip HTTP/1.1\r\nHost: "+host+"\r\nAccept: application/json\r\nAccept-Encoding: identity\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.US_ASCII));out.flush();
                // Never follow redirects or retry via a raw connection.
                return readResponse(new DeadlineInput(tls,end));
            }
        }
    }

    static Socket connect(int localPort,String host,String args,long end) throws IOException {
        if(localPort<1||localPort>65535)throw new IOException("Missing local TCP port");
        byte[] dest=host.getBytes(StandardCharsets.US_ASCII), name=args.getBytes(StandardCharsets.US_ASCII);
        if(dest.length<1||dest.length>255||name.length<1||name.length>255)
            throw new IOException("Invalid SOCKS arguments");
        Socket local=new Socket(Proxy.NO_PROXY);
        boolean success=false;
        try {
            local.connect(new InetSocketAddress("127.0.0.1",localPort),timeLeft(end));
            InputStream in=new DeadlineInput(local,end);OutputStream out=local.getOutputStream();
            out.write(new byte[]{5,1,2});out.flush(); // only RFC 1929, no passwordless fallback
            byte[] r=new byte[2];readExact(in,r);
            if(r[0]!=5||r[1]!=2)throw new IOException("SOCKS credentials not accepted");
            out.write(new byte[]{1,(byte)name.length});out.write(name);out.write(new byte[]{1,0x78});out.flush();
            readExact(in,r);
            if(r[0]!=1||r[1]!=0)throw new IOException("SOCKS authentication failed");
            // Address type DOMAIN sends the official hostname, not its local DNS result.
            out.write(new byte[]{5,1,0,3,(byte)dest.length});out.write(dest);
            out.write(new byte[]{1,(byte)187});out.flush();
            byte[] reply=new byte[4];readExact(in,reply);
            if(reply[0]!=5||reply[1]!=0||reply[2]!=0)throw new IOException("SOCKS did not reach metadata service");
            int n=reply[3]==1?4:reply[3]==4?16:reply[3]==3?in.read():-1;
            if(n<1)throw new IOException("Invalid SOCKS response");
            readExact(in,new byte[n+2]);success=true;return local;
        }finally{if(!success)local.close();}
    }

    static final class Response {
        final int status;
        final String contentType,body;
        final boolean challenge;
        Response(int status,String contentType,String body,boolean challenge){this.status=status;this.contentType=contentType;this.body=body;this.challenge=challenge;}
    }

    static Response readResponse(InputStream input) throws IOException { return readResponse(input,MAX_BODY); }
    static Response readResponse(InputStream input,int maxBody) throws IOException {
        BufferedInputStream in=new BufferedInputStream(input,4096);
        int[] header={MAX_HEADER};
        String status=line(in,header);
        if(!status.matches("HTTP/1\\.[01] [1-5][0-9]{2}(?: .*)?"))throw new IOException("Invalid HTTP status");
        int code=Integer.parseInt(status.substring(9,12));
        String type="", transfer="", length="", encoding="";
        boolean challenge=false;
        for(;;){
            String s=line(in,header);if(s.isEmpty())break;
            int idx=s.indexOf(':');if(idx<1||s.charAt(0)==' '||s.charAt(0)=='\t')throw new IOException("Invalid HTTP header");
            String key=s.substring(0,idx).toLowerCase(Locale.ROOT),v=s.substring(idx+1).trim();
            switch(key){
                case "content-length": if(!length.isEmpty())throw new IOException("Repeated content length");length=v;break;
                case "transfer-encoding": if(!transfer.isEmpty())throw new IOException("Repeated transfer encoding");transfer=v.toLowerCase(Locale.ROOT);break;
                case "content-type": type=v.toLowerCase(Locale.ROOT);break;
                case "cf-mitigated": challenge="challenge".equalsIgnoreCase(v);break;
                case "content-encoding": encoding=v.toLowerCase(Locale.ROOT);break;
                default:break;
            }
        }
        if(challenge||code==429)return new Response(code,type,"",challenge);
        if(!encoding.isEmpty()&&!encoding.equals("identity"))throw new IOException("Unexpected response encoding");
        ByteArrayOutputStream data=new ByteArrayOutputStream();
        if("chunked".equals(transfer)&&length.isEmpty()){
            for(;;){
                String size=line(in,header);
                int sep=size.indexOf(';');if(sep>=0)size=size.substring(0,sep);
                if(!size.matches("[0-9a-fA-F]{1,8}"))throw new IOException("Invalid response chunk");
                long n=Long.parseLong(size,16);
                if(n==0){while(!line(in,header).isEmpty()){}break;}
                if(n>maxBody-data.size())throw new IOException("Response body too large");
                byte[] b=new byte[(int)n];readExact(in,b);data.write(b);
                if(!line(in,header).isEmpty())throw new IOException("Invalid response separator");
            }
        }else if(transfer.isEmpty()&&!length.isEmpty()){
            if(!length.matches("[0-9]{1,9}"))throw new IOException("Invalid content length");
            int n=Integer.parseInt(length);
            if(n>maxBody)throw new IOException("Response body too large");
            byte[] b=new byte[n];readExact(in,b);data.write(b);
        }else if(transfer.isEmpty()){
            byte[] b=new byte[4096];int n;
            while((n=in.read(b))!=-1){if(n>maxBody-data.size())throw new IOException("Response body too large");data.write(b,0,n);}
        }else throw new IOException("Unexpected transfer encoding");
        return new Response(code,type,new String(data.toByteArray(),StandardCharsets.UTF_8),false);
    }

    private static String line(InputStream in,int[] budget) throws IOException {
        ByteArrayOutputStream b=new ByteArrayOutputStream();int n;
        while((n=in.read())!=-1){
            if(--budget[0]<0||b.size()>4096)throw new IOException("Response header too large");
            if(n=='\r'){
                if(in.read()!='\n')throw new IOException("Invalid line terminator");
                budget[0]--;return b.toString("US-ASCII");
            }
            if(n=='\n'||n==0)throw new IOException("Invalid line terminator");
            b.write(n);
        }
        throw new EOFException("Incomplete protocol response");
    }

    private static void readExact(InputStream in,byte[] b) throws IOException {
        for(int p=0;p<b.length;){
            int n=in.read(b,p,b.length-p);
            if(n<0)throw new EOFException("Incomplete protocol response");
            p+=n;
        }
    }

    static int timeLeft(long end) throws SocketTimeoutException {
        long ns=end-System.nanoTime();
        if(ns<=0)throw new SocketTimeoutException("Metadata timeout");
        return (int)Math.max(1,(ns+999999L)/1000000L);
    }

    static final class DeadlineInput extends InputStream{
        private final Socket socket;
        private final InputStream in;
        private final long end;
        DeadlineInput(Socket socket,long end) throws IOException{this.socket=socket;this.in=socket.getInputStream();this.end=end;}
        @Override public int read() throws IOException{socket.setSoTimeout(timeLeft(end));return in.read();}
        @Override public int read(byte[] b,int o,int n) throws IOException{socket.setSoTimeout(timeLeft(end));return in.read(b,o,n);}
    }
}

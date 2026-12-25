package app.emberlane.proxy;
import android.app.Service;import android.content.*;import android.net.*;import android.os.*;
import org.torproject.jni.TorService;import net.freehaven.tor.control.TorControlConnection;import IPtProxy.Controller;
import java.io.*;import java.net.SocketTimeoutException;import javax.net.ssl.SSLException;import java.nio.charset.StandardCharsets;
import java.util.*;import java.util.concurrent.*;
/** Non-exported bound diagnostic process; only the private ProbeTorService, never the device VPN. */
public final class RegionProbeService extends Service {
 private final ExecutorService work=Executors.newSingleThreadExecutor();private final Handler main=new Handler(Looper.getMainLooper());
 private volatile int run;private volatile boolean closing,broken;private volatile Messenger receiver;
 private ServiceConnection binding;private volatile TorService core;private volatile long bindToken;
 private volatile String where="binding";private volatile int lastPct=-1;
 private void send(int g,String key,String state,int ms,String text,String code,int pct){if(closing||g!=run||receiver==null)return;sendTo(receiver,g,key,state,ms,text,code,pct);}
 static void sendTo(Messenger dest,int gen,String key,String state,int ms,String text,String code,int pct){try{Message m=Message.obtain(null,RegionCheckClient.EVENT);Bundle b=new Bundle();b.putInt("run",gen);b.putString("key",key);b.putString("state",state);b.putInt("ms",ms);b.putString("text",text);b.putString("code",code);b.putInt("pct",pct);m.setData(b);dest.send(m);}catch(RemoteException ignored){}}
 private final Messenger ipc=new Messenger(new Handler(Looper.getMainLooper(),m->{if(m.what==RegionCheckClient.CANCEL){if(m.arg1==run)stopJob();return true;}
  if(m.what!=RegionCheckClient.START||m.replyTo==null)return true;int gen=m.arg1;
  if(run!=0||closing){sendTo(m.replyTo,gen,"done","failed",-1,ProbeStage.explain("N09"),"N09",-1);return true;}
  receiver=m.replyTo;run=gen;phase(gen,"files",-1,"");work.execute(()->job(gen));
  main.postDelayed(()->{if(run==gen&&!closing){send(gen,"done","failed",-1,ProbeStage.explain("N08"),"N08",-1);stopJob();}},ProbeStage.OVERALL+1200);return true;}));
 public IBinder onBind(Intent i){return ipc.getBinder();}public boolean onUnbind(Intent i){stopJob();return false;}public void onDestroy(){stopJob();work.shutdown();super.onDestroy();}
 private void stopJob(){closing=true;unbindCore();}
 private void phase(int g,String p,int pct,String extra){where=p;lastPct=pct;send(g,"phase",p,-1,extra.isEmpty()?ProbeStage.text(p):extra,"",pct);}
 private long now(){return SystemClock.elapsedRealtime();}
 private void check(long end,String code)throws ProbeStage.Failed{if(closing||Thread.currentThread().isInterrupted())throw new ProbeStage.Failed("cancel");if(now()>=end)throw new ProbeStage.Failed(code);}
 private synchronized void unbindCore(){bindToken++;core=null;ServiceConnection sc=binding;binding=null;if(sc!=null)try{unbindService(sc);}catch(RuntimeException ignored){}}
 private synchronized void bindCore()throws ProbeStage.Failed{if(closing)throw new ProbeStage.Failed("cancel");long token=++bindToken;broken=false;
  ServiceConnection sc=new ServiceConnection(){public void onServiceConnected(ComponentName n,IBinder b){if(token!=bindToken)return;if(b instanceof TorService.LocalBinder)core=((TorService.LocalBinder)b).getService();else broken=true;}
   public void onServiceDisconnected(ComponentName n){if(token==bindToken){broken=true;core=null;}}public void onNullBinding(ComponentName n){if(token==bindToken)broken=true;}public void onBindingDied(ComponentName n){if(token==bindToken)broken=true;}};
  binding=sc;try{if(!bindService(new Intent(this,ProbeTorService.class),sc,Context.BIND_AUTO_CREATE))throw new ProbeStage.Failed("N04");}catch(RuntimeException e){throw new ProbeStage.Failed("N04");}}
 private File geo(String name)throws IOException{File dir=getDir("er_probe_geo",MODE_PRIVATE);File dest=new File(dir,name);if(dest.isFile()&&dest.length()>1000000)return dest;File temp=new File(dir,name+".part");try(InputStream i=getAssets().open("tor/"+name);OutputStream o=new FileOutputStream(temp)){byte[] b=new byte[32768];int n;while((n=i.read(b))!=-1){if(closing)throw new InterruptedIOException();o.write(b,0,n);}}if(!temp.renameTo(dest))throw new IOException();return dest;}
 private List<String> bridges()throws IOException{List<String> out=new ArrayList<>();try(BufferedReader r=new BufferedReader(new InputStreamReader(getAssets().open("transport/bridges.txt"),StandardCharsets.UTF_8))){String s;while(out.size()<2&&(s=r.readLine())!=null){String v=EmbeddedTor.bridge(s);if(v!=null&&!out.contains(v))out.add(v);}}if(out.isEmpty())throw new IOException();return out;}
 private int bootstrap(int g,long end,File f,File v4,File v6,long pt,String bridge,int k,int count)throws Exception{
  String cfg="SocksPort auto IsolateSOCKSAuth\nHTTPTunnelPort 0\nClientOnly 1\nSafeLogging 1\nLog err stdout\nUseBridges 1\nGeoIPFile "+v4+"\nGeoIPv6File "+v6+"\nClientTransportPlugin webtunnel socks5 127.0.0.1:"+pt+"\nBridge "+bridge+"\n";
  try(OutputStream o=new FileOutputStream(f)){o.write(cfg.getBytes(StandardCharsets.UTF_8));}
  String suffix=count>1?" · "+k+" из "+count:"";phase(g,"engine",-1,ProbeStage.text("engine")+suffix);bindCore();long bound=Math.min(end,now()+ProbeStage.CORE_BIND);
  while(core==null){check(bound,"N04");if(broken)throw new ProbeStage.Failed("N04");Thread.sleep(120);}
  phase(g,"control",-1,"");long cend=Math.min(end,now()+ProbeStage.CONTROL);TorControlConnection c;
  for(;;){check(cend,"N05");TorService service=core;if(service==null||broken)throw new ProbeStage.Failed("N10");c=service.getTorControlConnection();if(c!=null)break;Thread.sleep(140);}
  phase(g,"bootstrap",-1,ProbeStage.text("bootstrap")+suffix);int previous=-2;
  for(;;){check(end,"N06");if(broken||core==null)throw new ProbeStage.Failed("N10");
   String s;int port=0;try{s=c.getInfo("status/bootstrap-phase");if("1".equals(c.getInfo("status/circuit-established")))port=core.getSocksPort();}catch(Exception e){throw new ProbeStage.Failed("N05");}
   int pct=ProbeStage.progress(s);if(pct!=previous){phase(g,"bootstrap",pct,ProbeStage.text("bootstrap")+suffix);previous=pct;}
   if(port>0&&port<=65535)return port;Thread.sleep(430);
  }
 }
 private static String codeFor(Exception e){if(e instanceof ProbeStage.Failed)return ((ProbeStage.Failed)e).code;Throwable t=e;for(int i=0;i<8&&t!=null;i++,t=t.getCause()){if(t instanceof SocketTimeoutException)return "R02";if(t instanceof javax.net.ssl.SSLPeerUnverifiedException||t instanceof java.security.cert.CertificateException||t instanceof java.security.cert.CertPathValidatorException)return "R04";}return "R08";}
 private void job(int g){long end=now()+ProbeStage.OVERALL;int total=0;String terminal="",lastCountryError="";Controller pt=null;boolean started=false;File rc=null;
  try{ProbeTorService.verifyProcess();ConnectivityManager cm=(ConnectivityManager)getSystemService(CONNECTIVITY_SERVICE);if(cm!=null&&cm.getActiveNetwork()==null)throw new ProbeStage.Failed("N07");
   List<String> choices=bridges();File v4=geo("geoip"),v6=geo("geoip6");Context ctx=ProbeTorService.configContext(getApplicationContext());rc=TorService.getTorrc(ctx);
   // Never write the ordinary connection's torrc, even if a future SDK changes its path scheme.
   if(!rc.getCanonicalFile().getParentFile().equals(getDir(ProbeTorService.FOLDER,MODE_PRIVATE).getCanonicalFile()))throw new ProbeStage.Failed("N02");
   phase(g,"transport",-1,"");pt=new Controller(getDir("er_probe_pt",MODE_PRIVATE).getAbsolutePath(),false,false,"ERROR",null);pt.start("webtunnel",null);started=true;long pp=pt.port("webtunnel");
   if(pp<1||pp>65535)throw new ProbeStage.Failed("N03");int first=Math.floorMod(getSharedPreferences("er_probe",MODE_PRIVATE).getInt("last",0),choices.size());int socks=0;
   for(int i=0;i<choices.size();i++){check(end,"N08");int slot=(first+i)%choices.size();try{socks=bootstrap(g,Math.min(end,now()+ProbeStage.ATTEMPT),rc,v4,v6,pp,choices.get(slot),i+1,choices.size());getSharedPreferences("er_probe",0).edit().putInt("last",slot).apply();break;}
    catch(ProbeStage.Failed x){unbindCore();if(i+1>=choices.size()||!"N06".equals(x.code))throw x;phase(g,"transport",-1,"Пробуем запасной маршрут");Thread.sleep(1300);}}
   if(socks==0||core==null)throw new ProbeStage.Failed("N06");TorControlConnection c=core.getTorControlConnection();if(c==null)throw new ProbeStage.Failed("N05");
   phase(g,"countries",-1,"");for(String country:Regions.CHOICES){check(end,"N08");send(g,country,"measuring",-1,"","",-1);String cause="R01";boolean ok=false;
    try{c.setConf(Collections.singletonMap("ExitNodes","{"+country+"}"));long cut=Math.min(end,now()+ProbeStage.COUNTRY);
     for(int attempt=0;attempt<3&&now()+1200<cut;attempt++){check(end,"N08");
      try{MoatWire.Reading sample=MoatWire.measured(socks,"region-"+g+"-"+country+"-"+attempt);
       if(sample.ip.isEmpty())throw new ProbeStage.Failed("R06");String ip=sample.ip;int ms=sample.firstByteMs;
       String found=c.getInfo("ip-to-country/"+ip);if(found==null||!found.matches("[a-zA-Z]{2}"))cause="R06";else if(!Regions.confirmed(country,found,ms))cause="R05";
       else{ok=true;total++;send(g,country,"measured",ms,"","",-1);break;}
      }catch(Exception x){cause=codeFor(x);}if(closing)throw new ProbeStage.Failed("cancel");if(attempt<2)Thread.sleep(250);
     }
    }catch(ProbeStage.Failed x){throw x;}catch(Exception ignored){}
    if(!ok){lastCountryError=cause;send(g,country,"failed",-1,ProbeStage.explain(cause),cause,-1);}
   }
  }catch(ProbeStage.Failed x){terminal=x.code;}catch(Exception|LinkageError ex){terminal="files".equals(where)?"N02":"transport".equals(where)?"N03":"engine".equals(where)?"N04":"control".equals(where)?"N05":"bootstrap".equals(where)?"N06":"N10";}
  finally{unbindCore();if(started&&pt!=null)try{pt.stop("webtunnel");}catch(Throwable ignored){}if(rc!=null)rc.delete();if(!closing){
    if(!terminal.isEmpty())send(g,"done","failed",-1,ProbeStage.explain(terminal),terminal,-1);
    else if(total==0)send(g,"done","failed",-1,lastCountryError.isEmpty()?"Нет подтверждённых замеров":ProbeStage.explain(lastCountryError),lastCountryError,-1);
    else send(g,"done","done",-1,"Измерено: "+total+" из 4","",-1);}
   if(run==g)run=0;
  }
 }
}

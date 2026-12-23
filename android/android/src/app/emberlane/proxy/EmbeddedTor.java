package app.emberlane.proxy;

import android.content.*;
import android.os.*;
import android.telephony.TelephonyManager;
import org.json.*;
import org.torproject.jni.TorService;
import IPtProxy.Controller;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.*;
import java.util.regex.*;
import javax.net.ssl.HttpsURLConnection;

final class EmbeddedTor {
    private static final long ATTEMPT_TIMEOUT=110000;
    private int slot,ordinal;
    private static final long MIN_SAMPLE=20000;
    private static final Pattern TOKEN=Pattern.compile("[A-Za-z0-9:/?&=.%_+@,~\\[\\]-]+");
    private static EmbeddedTor instance;
    static synchronized EmbeddedTor get(Context c){if(instance==null)instance=new EmbeddedTor(c);return instance;}
    private final Context app;
    private final Handler main=new Handler(Looper.getMainLooper());
    private final ExecutorService control=Executors.newSingleThreadExecutor();
    private final ExecutorService telemetry=Executors.newSingleThreadExecutor();
    private final ExecutorService startupFiles=Executors.newSingleThreadExecutor();
    private volatile int generation;
    private volatile int port;
    private volatile String state="off", detail="Tor отключён.", region="auto", actualRegion="", transport="";
    private volatile int progress;
    private volatile String stage="off",errorCode="";
    private volatile int latencyMs=-1, latestMs=-1, regionRevision;
    private final Samples samples=new Samples();
    private volatile String latencyState="idle",regionState="idle",liveRequest="";
    private volatile long measuredAt, measuredElapsed, sampleStarted;
    private final java.util.concurrent.atomic.AtomicBoolean sampleBusy=new java.util.concurrent.atomic.AtomicBoolean(false);
    private volatile List<String> rows=Collections.emptyList();
    private volatile long bootProgressAt,attemptDeadline,attemptStarted,attemptFinished,bridgeFinished;
    private volatile Future<File[]> localFiles;
    private volatile TorService service;
    private ServiceConnection binding;
    private Controller pt;
    private boolean ptActive;
    private boolean polling;
    private Runnable readyCallback, delayedAdvance;
    private BroadcastReceiver coreSignal;private boolean wakeQueued;
    private volatile long retryVerifyAfter;
    private final boolean supported;

    EmbeddedTor(Context c){
        app=c.getApplicationContext();
        boolean abi=false;
        for(String a:Build.SUPPORTED_ABIS)if("arm64-v8a".equals(a)||"armeabi-v7a".equals(a)||"x86_64".equals(a))abi=true;
        supported=abi && new File(app.getApplicationInfo().nativeLibraryDir,"libtor.so").isFile()
            && new File(app.getApplicationInfo().nativeLibraryDir,"libgojni.so").isFile();
        if(!supported){state="unavailable";detail="В этой сборке нет нативного Tor для устройства.";}
    }
    boolean available(){return supported;}
    int readyPort(){return "ready".equals(state)?port:0;}
    String transport(){return transport;}
    void start(String requested, boolean direct, Runnable onVerified){
        if(direct)return; // RC3 intentionally supports WebTunnel only.
        final String normalized=normalizeRegion(requested);
        main.post(()->{
            if(!supported||"connecting".equals(state)||"ready".equals(state))return;
            int rev=++generation;region=normalized;actualRegion="";port=0;progress=0;
            readyCallback=onVerified;retryVerifyAfter=0;clearSample();regionRevision++;regionState="idle";liveRequest="";ordinal=0;rows=Collections.emptyList();
            transport="webtunnel";state="connecting";stage="bridge";errorCode="";
            detail="Получаем мост WebTunnel.";
            attemptStarted=SystemClock.elapsedRealtime();attemptFinished=0;bridgeFinished=0;
            attemptDeadline=attemptStarted+ATTEMPT_TIMEOUT;
            // Local preparation only. Networking begins exclusively after Connect.
            warmLocalFiles();
            arm(rev); control.execute(()->prepare(rev,normalized,true));
        });
    }
    // May be called from the visible Activity. Only reads bundled APK assets; never
    // starts a transport, opens sockets or consults the network before user consent.
    synchronized void warmLocalFiles() {
        if(supported && localFiles==null) localFiles=startupFiles.submit(() -> {
            try { return new File[]{geoFile("geoip"),geoFile("geoip6")}; }
            catch(IOException e) { synchronized(EmbeddedTor.this) {localFiles=null;} throw e; }
        });
    }
    private static String normalizeRegion(String request){return Regions.normalize(request);}
    void updateRegion(String requested){
        final String next=normalizeRegion(requested);
        main.post(()->{
            if(!"ready".equals(state)||next.equals(region)&&!("failed".equals(regionState)||"applying".equals(regionState)))return;
            if(next.equals(liveRequest)&&"applying".equals(regionState))return;
            int rev=generation, target=++regionRevision;
            liveRequest=next;regionState="applying";clearSample();
            control.execute(()->{
                if(rev!=generation||target!=regionRevision)return;
                boolean committed=false, refreshed=false;
                try{
                    TorService tor=service;
                    net.freehaven.tor.control.TorControlConnection c=tor==null?null:tor.getTorControlConnection();
                    if(c!=null){
                        if("auto".equals(next))c.resetConf(Collections.singletonList("ExitNodes"));
                        else c.setConf(Collections.singletonMap("ExitNodes","{"+next+"}"));
                        committed=true;
                        if(rev==generation&&target==regionRevision){
                            try{c.signal("NEWNYM");refreshed=true;}catch(IOException ignored){}
                        }
                    }
                }catch(Exception ignored){}
                final boolean ok=committed, signaled=refreshed;
                main.post(()->{
                    if(rev!=generation||target!=regionRevision)return;
                    if(ok)region=next;
                    regionState=ok?(signaled?"applied":"queued"):"failed";
                    main.postDelayed(()->{if(rev==generation&&target==regionRevision)refreshLatency();},1600);
                });
            });
        });
    }
    private void clearSample(){samples.clear();latestMs=-1;latencyMs=-1;measuredAt=0;measuredElapsed=0;sampleStarted=0;actualRegion="";latencyState="idle";}
    JSONObject info(){
        JSONObject o=new JSONObject();
        try{o.put("state",state).put("message",detail).put("port",readyPort())
            .put("progress",progress).put("requestedRegion",region).put("actualRegion",actualRegion)
            .put("regionState",regionState).put("liveRequestedRegion",liveRequest)
            .put("transport",transport)
            .put("stage",stage).put("errorCode",errorCode)
            .put("attemptMs",attemptStarted==0?0:Math.max(0,(attemptFinished>0?attemptFinished:SystemClock.elapsedRealtime())-attemptStarted))
            .put("bridgeMs",bridgeFinished==0?0:Math.max(0,bridgeFinished-attemptStarted)).put("latencyMs",latencyMs>=0?latencyMs:JSONObject.NULL)
            .put("measuredAt",measuredAt>0?measuredAt:JSONObject.NULL).put("latencyState",latencyState).put("measuredElapsed",measuredElapsed).put("latestMs",latestMs).put("latencyKind","tor_https_median");}
        catch(JSONException ignored){}
        return o;
    }
    private void prepare(int rev,String cc,boolean allowCached){
        try{
            if(ordinal==0){
                ArrayList<String> read=new ArrayList<>();
                try(BufferedReader r=new BufferedReader(new InputStreamReader(app.getAssets().open("transport/bridges.txt"),StandardCharsets.UTF_8))){
                    String v;while((v=r.readLine())!=null&&read.size()<2){String valid=bridge(v);if(valid!=null&&!read.contains(valid))read.add(valid);}
                }
                if(read.isEmpty())throw new IOException();
                if(rev!=generation)return;
                rows=read;
                slot=Math.floorMod(app.getSharedPreferences("link",0).getInt("healthy",0),read.size());
            }
            if(rev!=generation)return;
            String selected=rows.get(slot);
            StringBuilder config=new StringBuilder("SocksPort auto IsolateSOCKSAuth\nClientOnly 1\nSafeLogging 1\nLog warn stdout\n");
            bridgeFinished=SystemClock.elapsedRealtime();
            Controller controller=controller();
            controller.start("webtunnel",null);
            ptActive=true;
            long p=controller.port("webtunnel");
            if(p<1||p>65535)throw new IOException("WebTunnel не открыл локальный транспорт.");
            Future<File[]> preparation=localFiles;
            File[] files=preparation==null?new File[]{geoFile("geoip"),geoFile("geoip6")}:preparation.get(6000,TimeUnit.MILLISECONDS);
            File v4=files[0],v6=files[1];
            config.append("GeoIPFile ").append(v4.getAbsolutePath()).append("\n")
                  .append("GeoIPv6File ").append(v6.getAbsolutePath()).append("\n");
            if(!"auto".equals(cc))config.append("ExitNodes {").append(cc).append("}\n");
            if(rev!=generation)return;
            config.append("UseBridges 1\nClientTransportPlugin webtunnel socks5 127.0.0.1:").append(p).append("\n");
            config.append("Bridge ").append(selected).append("\n");
            File f=TorService.getTorrc(app), folder=f.getParentFile();
            if(folder==null||!folder.isDirectory())throw new IOException("Каталог Tor недоступен.");
            try(FileOutputStream os=new FileOutputStream(f)){os.write(config.toString().getBytes(StandardCharsets.UTF_8));}
            main.post(()->{if(rev==generation)bind(rev,false);});
        }catch(Throwable e){main.post(()->{if(rev==generation)fallback(rev);});}
    }
    private Controller controller() throws IOException{
        if(pt==null){
            File stateDir=new File(app.getNoBackupFilesDir(),"ipt-state");
            if(!stateDir.isDirectory()&&!stateDir.mkdirs())throw new IOException("Не удалось подготовить WebTunnel.");
            pt=new Controller(stateDir.getAbsolutePath(),false,false,"ERROR",null);
        }
        return pt;
    }
    private void arm(final int rev){main.postDelayed(()->onAttemptBudget(rev),Math.max(1,Math.min(54000,attemptDeadline-SystemClock.elapsedRealtime())));}
    private void onAttemptBudget(int rev){
        if(rev!=generation||!"connecting".equals(state))return;
        long n=SystemClock.elapsedRealtime(),g=ConnectProgress.grace(n,attemptDeadline,bootProgressAt,progress,ordinal==0&&rows.size()>1);
        if(g>0){main.postDelayed(()->onAttemptBudget(rev),g);return;}
        fallback(rev);
    }
    private void fallback(int rev){
        if(rev!=generation||!"connecting".equals(state))return;
        if(ordinal!=0||rows.size()<2||SystemClock.elapsedRealtime()+1800>=attemptDeadline){fail("route_unavailable","Не удалось проверить соединение. Проверь доступ к сети и попробуй ещё раз.");return;}
        Runnable saved=readyCallback;close();readyCallback=saved;retryVerifyAfter=0;ordinal=1;slot=1-slot;final int next=generation;final String cc=region;
        stage="fallback";detail="Пробуем запасное подключение";progress=0;arm(next);
        main.postDelayed(()->{if(next==generation)control.execute(()->prepare(next,cc,false));},1200);
    }
    private void cacheWorks(){app.getSharedPreferences("link",0).edit().putInt("healthy",slot).apply();}
    private File geoFile(String name)throws IOException{
        File dest=new File(app.getNoBackupFilesDir(),"tor-"+name+"-202612");
        if(dest.isFile()&&dest.length()>1000000)return dest;
        File stage=new File(dest.getPath()+".tmp");
        try(InputStream in=app.getAssets().open("tor/"+name);OutputStream out=new FileOutputStream(stage)){
            byte[] buf=new byte[16384];int n;while((n=in.read(buf))!=-1)out.write(buf,0,n);
        }
        if(!stage.renameTo(dest))throw new IOException("Не удалось подготовить базу регионов.");
        return dest;
    }
    private void bind(int rev,boolean usedCache){
        stage="engine";detail="Запускаем Tor и ждём первый маршрут.";bootProgressAt=SystemClock.elapsedRealtime();
        observe(rev);
        binding=new ServiceConnection(){
            @Override public void onServiceConnected(ComponentName name, IBinder b){
                if(rev!=generation)return;
                service=((TorService.LocalBinder)b).getService();
                advance(rev);
            }
            @Override public void onServiceDisconnected(ComponentName name){
                if(rev==generation){service=null;fail("tor_bootstrap","Внутренний Tor остановился.");}
            }
            @Override public void onNullBinding(ComponentName name){if(rev==generation)fail("tor_bootstrap","Android не запустил внутренний Tor.");}
        };
        try {
            if(!app.bindService(new Intent(app,TorService.class),binding,Context.BIND_AUTO_CREATE)){
                binding=null;fail("tor_bootstrap","Android не запустил внутренний Tor.");
            }
        }catch(RuntimeException e){binding=null;fail("tor_bootstrap","Android не разрешил запуск Tor.");}
    }
    // Use the upstream process-local circuit-ready event. Do not mutate the
    // control library's unsynchronized ArrayList of raw network listeners.
    private void observe(int rev){
        unobserve();
        coreSignal=new BroadcastReceiver(){@Override public void onReceive(Context context,Intent intent){
            if(rev!=generation||!"connecting".equals(state)||!TorService.STATUS_ON.equals(intent.getStringExtra(TorService.EXTRA_STATUS)))return;
            if(polling){wakeQueued=true;return;}advance(rev);
        }};
        androidx.localbroadcastmanager.content.LocalBroadcastManager.getInstance(app).registerReceiver(coreSignal,new IntentFilter(TorService.ACTION_STATUS));
    }
    private void unobserve(){
        if(coreSignal!=null){androidx.localbroadcastmanager.content.LocalBroadcastManager.getInstance(app).unregisterReceiver(coreSignal);coreSignal=null;}
        wakeQueued=false;
    }
    private void publishPhase(int observed){
        if(observed<0)return;
        if(observed>progress){progress=Math.min(100,observed);bootProgressAt=SystemClock.elapsedRealtime();}
        if(!"verify".equals(stage))stage=ConnectProgress.phase(progress);
    }
    private void scheduleAdvance(int rev,long delay){
        if(delayedAdvance!=null)main.removeCallbacks(delayedAdvance);
        delayedAdvance=()->{delayedAdvance=null;advance(rev);};main.postDelayed(delayedAdvance,delay);
    }
    private void advance(int rev){
        if(rev!=generation||!"connecting".equals(state)||polling)return;
        if(delayedAdvance!=null){main.removeCallbacks(delayedAdvance);delayedAdvance=null;}
        polling=true;
        control.execute(()->{
            int candidate=0,pct=-1;net.freehaven.tor.control.TorControlConnection c=null;
            try{
                TorService tor=service;
                c=tor==null?null:tor.getTorControlConnection();
                if(c!=null){
                    Map<String,String> info=c.getInfo(Arrays.asList("status/bootstrap-phase","status/circuit-established"));
                    pct=ProbeStage.progress(info.get("status/bootstrap-phase"));
                    if("1".equals(info.get("status/circuit-established")))candidate=tor.getSocksPort();
                }
            }catch(Exception ignored){}
            final int available=candidate,percentage=pct;
            boolean route=available>0&&available<=65535;
            if(rev!=generation)return;
            main.post(()->{if(rev==generation&&"connecting".equals(state)){
                publishPhase(percentage);if(route)stage="verify";
            }});
            final int target=regionRevision;TorRouteTelemetry.Sample checked=null;
            boolean attempted=route&&SystemClock.elapsedRealtime()>=retryVerifyAfter;
            if(attempted){
                try{checked=TorRouteTelemetry.sample(available,target,c==null?null:c::getInfo,()->rev==generation);}
                catch(Exception ignored){}
            }
            final TorRouteTelemetry.Sample first=checked;
            if(first!=null){
                main.post(()->{
                    if(rev!=generation||service==null)return;polling=false;unobserve();
                    progress=100;port=available;state="ready";stage="ready";errorCode="";attemptFinished=SystemClock.elapsedRealtime();
                    detail="Tor построил маршрут через WebTunnel.";
                    cacheWorks();record(first);sampleStarted=SystemClock.elapsedRealtime();
                    Runnable r=readyCallback;readyCallback=null;if(r!=null)r.run();
                });
            }else{final boolean hasControl=c!=null;main.post(()->{
                if(rev!=generation)return;polling=false;
                if(attempted)retryVerifyAfter=SystemClock.elapsedRealtime()+1700;
                // A process-local ready event wakes this immediately. A cheap local poll
                // reports actual bootstrap stages and covers a missed event.
                boolean wake=wakeQueued;wakeQueued=false;
                scheduleAdvance(rev,route?Math.max(100,retryVerifyAfter-SystemClock.elapsedRealtime()):wake?0:hasControl?720:200);
            });}
        });
    }
    void stop(){main.post(()->{if(supported){close();state="off";stage="off";errorCode="";detail="Tor отключён.";transport="";progress=0;clearSample();regionState="idle";liveRequest="";}});}
    private void fail(String code,String why){
        close();state="failed";stage="failed";errorCode=code;attemptFinished=SystemClock.elapsedRealtime();detail=why;progress=0;clearSample();regionState="idle";
    }
    private void close(){
        generation++;port=0;polling=false;service=null;readyCallback=null;unobserve();
        if(delayedAdvance!=null){main.removeCallbacks(delayedAdvance);delayedAdvance=null;}

        if(binding!=null){try{app.unbindService(binding);}catch(IllegalArgumentException ignored){}binding=null;}
        control.execute(()->{if(ptActive&&pt!=null){try{pt.stop("webtunnel");}catch(Throwable ignored){}ptActive=false;}});
    }

    private void record(TorRouteTelemetry.Sample v){
        long now=SystemClock.elapsedRealtime();latestMs=v.ms;latencyMs=samples.push(now,v.ms);
        actualRegion=v.country;measuredElapsed=now;measuredAt=System.currentTimeMillis();latencyState="measured";
    }
    void refreshLatency(){
        int currentPort=readyPort(),rev=generation, target=regionRevision;
        long now=SystemClock.elapsedRealtime();
        if(currentPort==0||"applying".equals(regionState)||(sampleStarted>0&&now-sampleStarted<MIN_SAMPLE)
                ||!sampleBusy.compareAndSet(false,true))return;
        sampleStarted=now;latencyState="pending";
        telemetry.execute(()->{
            try{
                TorService tor=service;
                net.freehaven.tor.control.TorControlConnection c=tor==null?null:tor.getTorControlConnection();
                TorRouteTelemetry.Sample v=TorRouteTelemetry.sample(currentPort,target,c==null?null:c::getInfo,
                    ()->rev==generation&&target==regionRevision&&currentPort==readyPort());
                main.post(()->{
                    if(rev!=generation||target!=regionRevision||currentPort!=readyPort())return;
                    if(v==null){samples.clear();latencyMs=-1;latestMs=-1;measuredAt=0;measuredElapsed=0;actualRegion="";latencyState="unavailable";}
                    else record(v);
                });
            }finally{
                sampleBusy.set(false);
                if((rev!=generation||target!=regionRevision)&&readyPort()>0)
                    main.postDelayed(this::refreshLatency,500);
            }
        });
    }

    static String bridge(String line){
        if(line==null||line.length()>1200||line.contains("\r")||line.contains("\n")||line.contains("\t"))return null;
        String s=line.trim();if(s.startsWith("Bridge "))s=s.substring(7);
        String[] parts=s.split(" +");
        if(parts.length<4||parts.length>8||!"webtunnel".equals(parts[0])
            ||!parts[1].matches("(?:[0-9.]+|\\[[0-9A-Fa-f:]+\\]):[0-9]{1,5}")||!parts[2].matches("[0-9A-Fa-f]{40}"))return null;
        try{int p=Integer.parseInt(parts[1].substring(parts[1].lastIndexOf(':')+1));if(p<1||p>65535)return null;}catch(Exception e){return null;}
        boolean url=false;
        Set<String> fields=new HashSet<>();
        for(int i=3;i<parts.length;i++){
            String v=parts[i];if(!TOKEN.matcher(v).matches())return null;
            int cut=v.indexOf('=');if(cut<1||!fields.add(v.substring(0,cut)))return null;
            if(v.startsWith("url=")){
                try{URL u=new URL(v.substring(4));if(!"https".equals(u.getProtocol())||u.getHost().isEmpty()||u.getUserInfo()!=null||u.getRef()!=null)return null;}
                catch(Exception e){return null;}url=true;
            }else if(!v.startsWith("ver=")&&!v.startsWith("addr="))return null;
        }
        return url?String.join(" ",parts):null;
    }
}

package app.emberlane.proxy;
import android.app.*;import android.content.*;import android.content.pm.ServiceInfo;import android.net.VpnService;
import android.os.*;import org.json.*;import hev.htproxy.TProxyService;
import java.io.*;import java.nio.charset.StandardCharsets;import java.util.*;import java.util.concurrent.*;
public final class TunnelService extends VpnService {
 static final String STOP="app.emberlane.proxy.STOP";
 static volatile ActiveSession session=ActiveSession.off();
 static String state(){return session.state;}
 // Called only from Android service main-thread callbacks.
 private static void transition(String state,String message){session=session.next(state,message,SystemClock.elapsedRealtime());}
 static final String CHANNEL="ember_tunnel";
 static final ExecutorService work=Executors.newSingleThreadExecutor();
 private static final ExecutorService health=Executors.newSingleThreadExecutor();
 private final Handler main=new Handler(Looper.getMainLooper());
 private volatile int generation;private int activatingRev=-1;
 private boolean stopping,fg,destroyed,retried;private int badChecks;private long due;
 private ParcelFileDescriptor tun;private File conf;private static TunnelService owner;
 private EmbeddedTor tor;
 static boolean locked(){return Arrays.asList("connecting","up","blocked","stopping").contains(state());}
 public int onStartCommand(Intent i,int flags,int startId){
  if(i==null||STOP.equals(i.getAction())){halt(false,"Выключено");return START_NOT_STICKY;}
  if(fg||stopping)return START_NOT_STICKY;
  try{NotificationManager nm=getSystemService(NotificationManager.class);nm.createNotificationChannel(new NotificationChannel(CHANNEL,"Подключение Emberlane",NotificationManager.IMPORTANCE_LOW));Notification n=notice("Подключение к прокси");if(Build.VERSION.SDK_INT>=34)startForeground(74,n,ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);else startForeground(74,n);fg=true;}
  catch(RuntimeException e){transition("failed","Android не разрешил запустить сервис.");stopSelf();return START_NOT_STICKY;}
  tor=EmbeddedTor.get(this);retried=false;badChecks=0;final int rev=++generation;transition("connecting","Подключение к прокси");
  try{Routes.check(this,Routes.read(this));if(VpnService.prepare(this)!=null||!tor.available())throw new IOException();startChecked(rev,false);}
  catch(Exception e){halt(true,"Не удалось начать подключение. Проверь разрешение VPN и выбранные приложения.");}
  return START_NOT_STICKY;
 }
 private void startChecked(int rev,boolean recovery){
  final long end=SystemClock.elapsedRealtime()+116000;
  tor.start(Routes.region(Routes.read(this)),false,()->await(rev,end,recovery));
  // Ready is delivered directly by EmbeddedTor; watchdog only covers failures/stale services.
  main.postDelayed(()->await(rev,end,recovery),900);
 }
 private void await(int rev,long limit,boolean recovery){
  if(rev!=generation||stopping||destroyed||activatingRev==rev)return;
  int p=tor.readyPort();if(p>0){activatingRev=rev;work.execute(()->activate(rev,p,recovery));return;}
  String s=tor.info().optString("state");if(s.equals("failed")||s.equals("unavailable")||SystemClock.elapsedRealtime()>=limit){if(recovery){transition("blocked","Связь не восстановилась. Пока VPN включён, выбранный трафик заблокирован.");notifyText(session.message);}else halt(true,"Проверка подключения не прошла. Попробуй ещё раз или смени сеть.");return;}
  main.postDelayed(()->await(rev,limit,recovery),900);
 }
 private void activate(int rev,int port,boolean recovery){
  try{
   if(rev!=generation)return;if(prepare(this)!=null)throw new IOException();
   JSONObject c=Routes.read(this);Routes.check(this,c);
   if(tun==null){
    Builder b=new Builder().setSession("Emberlane").setMtu(1500).addAddress("198.18.0.1",30).addAddress("fd75:c345:a128::1",64).addRoute("0.0.0.0",0).addRoute("::",0).addDnsServer("198.18.0.2");
    Set<String> pkgs=Routes.installed(this,c);boolean allow="white".equals(Routes.cleanMode(c));RouteApply.apply(allow,getPackageName(),pkgs,id->{if(!Routes.eligible(this,id))return false;try{b.addAllowedApplication(id);return true;}catch(android.content.pm.PackageManager.NameNotFoundException ignored){return false;}},id->{if(!id.equals(getPackageName())&&!Routes.eligible(this,id))return false;try{b.addDisallowedApplication(id);return true;}catch(android.content.pm.PackageManager.NameNotFoundException ignored){return false;}});
    if(rev!=generation)return;
    tun=b.establish();if(tun==null)throw new IOException();
   }
   if(rev!=generation)return;
   if(conf==null)conf=File.createTempFile("ember-route-",".yaml",getCacheDir());
   String cfg="tunnel:\n  name: tun0\n  mtu: 1500\n  ipv4: 198.18.0.1\n  ipv6: 'fd75:c345:a128::1'\n  icmp: 'off'\n"
       +"socks5:\n  address: '127.0.0.1'\n  port: "+port+"\n  udp: 'udp'\n"
       +"mapdns:\n  address: 198.18.0.2\n  port: 53\n  network: 100.64.0.0\n  netmask: 255.192.0.0\n  cache-size: 2048\n"
       +"misc:\n  connect-timeout: 6500\n  tcp-read-write-timeout: 90000\n  udp-read-write-timeout: 12000\n  log-level: error\n  max-session-count: 256\n";
   try(FileOutputStream out=new FileOutputStream(conf)){out.write(cfg.getBytes(StandardCharsets.UTF_8));}
   if(rev!=generation)return;
   owner=this;if(!TProxyService.TProxyStartService(conf.getAbsolutePath(),tun.getFd()))throw new IOException();
   for(long wait:ConnectProgress.LOCAL_RECHECK_MS){if(rev!=generation)return;if(running())break;Thread.sleep(wait);}if(!running())throw new IOException();
   main.post(()->{if(rev!=generation)return;transition("up","Подключено");notifyText(session.message);badChecks=0;due=SystemClock.elapsedRealtime()+180000;main.postDelayed(()->watch(rev),2200);});
  }catch(Throwable e){main.post(()->{if(rev!=generation)return;if(recovery){transition("blocked","Передача прервана. Выбранный трафик заблокирован.");notifyText(session.message);}else halt(true,"Android не смог включить маршрут. Проверь список приложений и разрешение VPN.");});}
 }
 boolean running(){try{return TProxyService.TProxyIsRunning();}catch(Throwable t){return false;}}
 private void watch(final int rev){if(rev!=generation||!"up".equals(state()))return;if(!running()||tor.readyPort()<=0){loss(rev);return;}
  if(SystemClock.elapsedRealtime()>=due){due=SystemClock.elapsedRealtime()+180000;int p=tor.readyPort();health.execute(()->{boolean ok=MoatWire.verified(p);main.post(()->{if(rev!=generation||!"up".equals(state()))return;if(ok)badChecks=0;else if(++badChecks>=2){loss(rev);return;}else due=SystemClock.elapsedRealtime()+12000;});});}
  main.postDelayed(()->watch(rev),2200);}
 private void loss(int rev){if(rev!=generation)return;final int next=++generation;transition("blocked","Связь прервана. Маршрут VPN не снят.");notifyText(session.message);
  work.execute(()->stopNative());tor.stop();
  if(!retried&&Routes.read(this).optBoolean("retry",true)){retried=true;main.postDelayed(()->{if(next!=generation)return;transition("blocked","Восстанавливаем соединение");startChecked(next,true);},1200);}
 }
 private void stopNative(){if(owner==this){try{if(running())TProxyService.TProxyStopService();}catch(Throwable ignored){}owner=null;}}
 private void release(){stopNative();if(tun!=null){try{tun.close();}catch(Exception ignored){}tun=null;}if(conf!=null){conf.delete();conf=null;}}
 private void halt(boolean failed,String text){if(stopping)return;stopping=true;generation++;transition(failed?"failed":"stopping",failed?text:"Отключение");if(tor!=null)tor.stop();work.execute(()->{release();main.post(()->{if(destroyed)return;if(!failed){transition("off",text);}stopForeground(STOP_FOREGROUND_REMOVE);fg=false;stopSelf();});});}
 @Override public void onDestroy(){destroyed=true;generation++;if(!stopping&&tor!=null)tor.stop();if(!state().equals("failed")){transition("off","Выключено");}work.execute(this::release);super.onDestroy();}
 @Override public void onRevoke(){main.post(()->halt(true,"Android отозвал разрешение на VPN."));}
 private void notifyText(String t){try{getSystemService(NotificationManager.class).notify(74,notice(t));}catch(RuntimeException ignored){}}
 private Notification notice(String text){
  PendingIntent a=PendingIntent.getActivity(this,1,new Intent(this,MainActivity.class),PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT);
  PendingIntent b=PendingIntent.getService(this,2,new Intent(this,TunnelService.class).setAction(STOP),PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT);
  return new Notification.Builder(this,CHANNEL).setContentTitle("Emberlane").setContentText(text).setSmallIcon(R.drawable.ember_mono).setOngoing(true).setContentIntent(a).addAction(new Notification.Action.Builder(null,"Отключить",b).build()).build();
 }
}

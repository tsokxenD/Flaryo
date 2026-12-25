package app.emberlane.proxy;
import android.app.*;import android.content.*;import android.os.*;import android.net.*;import android.view.*;import android.webkit.*;import org.json.*;
import java.util.*;import java.io.*;
public final class MainActivity extends Activity{
 private static final String HOST="emberlane.local",HOME="https://"+HOST+"/index.html";private WebView view;
 private static final VpnConsent consent=new VpnConsent();
 private RegionCheckClient regionChecks;private ReleaseMonitor releases;
 private int ownRequest=-1;private EmbeddedTor tor;private volatile boolean shown;
 private volatile String operation="",problem="";private volatile long sent;
 // One profile-local inventory and a bounded encoded-icon cache. PNGs are delivered through
 // WebView's local resource loader, never through a blocking JavascriptInterface/base64 roundtrip.
 private final android.util.LruCache<String,byte[]> icons=new android.util.LruCache<String,byte[]>(262144){protected int sizeOf(String k,byte[] v){return k.length()*2+v.length;}};
 private final java.util.concurrent.Semaphore iconSlots=new java.util.concurrent.Semaphore(2);
 private final Object inventoryLock=new Object();private String cachedApps="";private long listed,inventoryEpoch,inventoryRevision,lastInventoryEpoch=-1;private volatile long iconEpoch;private boolean scanning,inventoryError,receiverRegistered;
 private final java.util.concurrent.ExecutorService inventory=java.util.concurrent.Executors.newSingleThreadExecutor();
 private final BroadcastReceiver packageChanges=new BroadcastReceiver(){@Override public void onReceive(Context c,Intent i){invalidateInventory();}};
 private void invalidateInventory(){synchronized(inventoryLock){inventoryEpoch++;listed=0;}iconEpoch++;icons.evictAll();requestInventory(false);}
 private void requestInventory(boolean force){
  synchronized(inventoryLock){long now=SystemClock.elapsedRealtime();if(force){inventoryEpoch++;listed=0;}if(scanning||inventory.isShutdown()||listed>0&&now-listed<30000)return;
   scanning=true;inventoryError=false;final long epoch=inventoryEpoch;
   inventory.execute(()->{String rows=null;try{rows=Routes.inventory(MainActivity.this).toString();}catch(RuntimeException ignored){}boolean repeat;
    synchronized(inventoryLock){repeat=epoch!=inventoryEpoch;if(!repeat){inventoryError=rows==null;if(rows!=null){if(!rows.equals(cachedApps)||epoch!=lastInventoryEpoch){cachedApps=rows;inventoryRevision++;lastInventoryEpoch=epoch;}}listed=SystemClock.elapsedRealtime();}scanning=false;}
    if(repeat)requestInventory(false);
   });
  }
 }
 private String inventoryState(){requestInventory(false);synchronized(inventoryLock){return json("ready",!cachedApps.isEmpty(),"loading",scanning,"error",inventoryError,"revision",inventoryRevision).toString();}}
 private WebResourceResponse iconResource(String id){if(!PackageInventory.validId(id))return no();try{
  byte[] bytes=icons.get(id);if(bytes==null){iconSlots.acquire();try{bytes=icons.get(id);if(bytes==null){long e=iconEpoch;bytes=Routes.iconBytes(this,id);if(bytes!=null&&e==iconEpoch)icons.put(id,bytes);}}finally{iconSlots.release();}}
  if(bytes==null)return no();Map<String,String> h=Collections.singletonMap("Cache-Control","no-store");return new WebResourceResponse("image/png",null,200,"OK",h,new ByteArrayInputStream(bytes));
 }catch(InterruptedException ex){Thread.currentThread().interrupt();return no();}catch(RuntimeException e){return no();}}

 public void onCreate(Bundle saved){super.onCreate(saved);IntentFilter packages=new IntentFilter();packages.addAction(Intent.ACTION_PACKAGE_ADDED);packages.addAction(Intent.ACTION_PACKAGE_REMOVED);packages.addAction(Intent.ACTION_PACKAGE_REPLACED);packages.addAction(Intent.ACTION_PACKAGE_CHANGED);packages.addDataScheme("package");try{if(Build.VERSION.SDK_INT>=33)registerReceiver(packageChanges,packages,Context.RECEIVER_NOT_EXPORTED);else registerReceiver(packageChanges,packages);receiverRegistered=true;}catch(RuntimeException ignored){}if(saved!=null){ownRequest=saved.getInt("consent",-1);consent.restored(ownRequest);}
  regionChecks=new RegionCheckClient(this);tor=EmbeddedTor.get(this);releases=new ReleaseMonitor(this,tor,()->{if(shown&&view!=null)view.evaluateJavascript("window.emberReleaseChanged && window.emberReleaseChanged()",null);});view=new WebView(this);String pref=Routes.read(this).optString("theme","system");String palette="system".equals(pref)?(((getResources().getConfiguration().uiMode&48)==16)?"light":"dark"):pref;bars(palette);
  WebSettings s=view.getSettings();s.setJavaScriptEnabled(true);s.setDomStorageEnabled(true);s.setAllowFileAccess(false);s.setAllowContentAccess(false);s.setAllowUniversalAccessFromFileURLs(false);s.setAllowFileAccessFromFileURLs(false);s.setSupportMultipleWindows(false);s.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
  if(Build.VERSION.SDK_INT>=33)s.setAlgorithmicDarkeningAllowed(false);else if(Build.VERSION.SDK_INT>=29)s.setForceDark(WebSettings.FORCE_DARK_OFF);
  view.setWebViewClient(new WebViewClient(){public WebResourceResponse shouldInterceptRequest(WebView v,WebResourceRequest q){return content(q);}public boolean shouldOverrideUrlLoading(WebView v,WebResourceRequest q){return true;}public void onPageFinished(WebView v,String url){if(HOME.equals(url)&&shown)requestInventory(false);}});
  view.addJavascriptInterface(new Api(),"Ember");setContentView(view);view.loadUrl(HOME);
 }
 private void bars(String palette){boolean light="light".equals(palette)||"fog".equals(palette);int bg;switch(palette){case "light":bg=0xfffaf9f6;break;case "graphite":bg=0xff111214;break;case "fog":bg=0xffd7d6d1;break;case "midnight":bg=0xff0e1726;break;case "terminal":bg=0xff0a100c;break;default:bg=0xff20211e;}getWindow().setStatusBarColor(bg);getWindow().setNavigationBarColor(bg);getWindow().getDecorView().setSystemUiVisibility(light?(View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR|View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR):0);if(view!=null)view.setBackgroundColor(bg);}
 private WebResourceResponse no(){return new WebResourceResponse("text/plain","UTF-8",403,"Forbidden",Collections.emptyMap(),new ByteArrayInputStream(new byte[0]));}
 private WebResourceResponse content(WebResourceRequest q){Uri u=q.getUrl();String p=u.getPath();if(!"https".equals(u.getScheme())||!HOST.equals(u.getHost())||u.getUserInfo()!=null||u.getPort()!=-1||p==null||!"GET".equals(q.getMethod())||p.contains("..")||p.contains("//")||!p.matches("/[a-zA-Z0-9./_-]+"))return no();if(p.startsWith("/app-icon/")&&p.endsWith(".png")){if(u.getQuery()!=null||u.getFragment()!=null)return no();return iconResource(p.substring(10,p.length()-4));}String x=p.substring(p.lastIndexOf('.')+1);String mime=x.equals("html")?"text/html":x.equals("js")?"text/javascript":x.equals("css")?"text/css":x.equals("svg")?"image/svg+xml":x.equals("ttf")?"font/ttf":x.equals("woff2")?"font/woff2":x.equals("png")?"image/png":null;if(mime==null)return no();
  Map<String,String> h=new HashMap<>();h.put("Content-Security-Policy","default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'none'; form-action 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'");h.put("X-Content-Type-Options","nosniff");try{return new WebResourceResponse(mime,mime.startsWith("text/")?"UTF-8":null,200,"OK",h,getAssets().open("web"+p));}catch(Exception e){return no();}
 }
 private JSONObject json(Object... kv){JSONObject o=new JSONObject();try{for(int n=0;n<kv.length;n+=2)o.put((String)kv[n],kv[n+1]);}catch(Exception ignored){}return o;}
 public final class Api{
  @JavascriptInterface public String config(){return Routes.read(MainActivity.this).toString();}
  @JavascriptInterface public String saveConfig(String raw){try{JSONObject n=new JSONObject(raw),old=Routes.read(MainActivity.this);boolean busy=TunnelService.locked()||consent.pending()||launching();
   if(busy&&(!Routes.cleanMode(n).equals(Routes.cleanMode(old))||!Routes.keys(n).equals(Routes.keys(old))))return json("ok",false,"error","Для изменения маршрутов сначала отключись.").toString();
   boolean region=!Routes.region(n).equals(Routes.region(old));if(region&&busy&&!"up".equals(TunnelService.state()))return json("ok",false,"error","Дождись окончания подключения.").toString();
   JSONObject clean=Routes.save(MainActivity.this,raw);if(region&&"up".equals(TunnelService.state()))tor.updateRegion(Routes.region(clean));return json("ok",true).toString();
   }catch(Exception e){return json("ok",false,"error","Проверь выбор: для белого списка нужно хотя бы одно установленное приложение.").toString();}}
  @JavascriptInterface public boolean appsReady(){requestInventory(false);synchronized(inventoryLock){return !cachedApps.isEmpty();}}
  @JavascriptInterface public String appsState(){return inventoryState();}
  @JavascriptInterface public void reloadApps(){requestInventory(true);}
  @JavascriptInterface public String apps(){requestInventory(false);synchronized(inventoryLock){return cachedApps.isEmpty()?"[]":cachedApps;}}
  @JavascriptInterface public String status(){ActiveSession snapshot=TunnelService.session;String s=snapshot.state,m=snapshot.message;if(consent.pending()){s="permission";m="Ожидаем разрешение Android";}else if(launching()&&!TunnelService.locked()){s="connecting";m="Подключение к прокси";}else if(!problem.isEmpty()&&(s.equals("off")||s.equals("failed"))){s="failed";m=problem;}
   JSONObject x=tor.info();Object ms=x.opt("latencyMs");long mono=SystemClock.elapsedRealtime(),connected=snapshot.elapsed(mono),age=mono-x.optLong("measuredElapsed",0); String connectingPhase="";long connectingMs=-1;if("connecting".equals(s)){String inner=x.optString("state"),phase=x.optString("stage");connectingPhase="ready".equals(inner)?"vpn":"connecting".equals(inner)?("bridge".equals(phase)?"preparing":"fallback".equals(phase)?"retry":phase):"preparing";if("connecting".equals(snapshot.state)&&snapshot.stateSince>=0&&mono>=snapshot.stateSince)connectingMs=mono-snapshot.stateSince;}boolean fresh="up".equals(s)&&x.optLong("measuredElapsed",0)>0&&age>=0&&age<TorRouteTelemetry.LIVE_TTL;return json("state",s,"message",m,"connectPhase",connectingPhase,"connectElapsedMs",connectingMs>=0?Long.valueOf(connectingMs):JSONObject.NULL,"connectedElapsedMs","up".equals(s)&&connected>=0?Long.valueOf(connected):JSONObject.NULL,"progress",x.optInt("progress"),"latencyMs",fresh&&ms!=null?ms:JSONObject.NULL,"latestMs",fresh?x.optInt("latestMs",-1):-1,"actualRegion",fresh?x.optString("actualRegion"):"","measuredAt",fresh?x.optLong("measuredAt"):JSONObject.NULL,"regionState",x.optString("regionState"),"latencyState",x.optString("latencyState")).toString();}
  @JavascriptInterface public void connect(){runOnUiThread(()->begin());}
  @JavascriptInterface public void disconnect(){runOnUiThread(()->{boolean pending=consent.pending();consent.cancel();if(pending&&ownRequest!=-1){try{finishActivity(ownRequest);}catch(Exception ignored){}ownRequest=-1;}operation="";problem="";
   if(TunnelService.locked()||sent>0&&!pending&&SystemClock.elapsedRealtime()-sent<3000){try{startService(new Intent(MainActivity.this,TunnelService.class).setAction(TunnelService.STOP));}catch(RuntimeException ignored){}}sent=0;});}
  @JavascriptInterface public String releaseStatus(){return releases.json();}
  @JavascriptInterface public void checkRelease(){runOnUiThread(()->{if(shown)releases.check(true);});}
  @JavascriptInterface public void autoRelease(boolean enabled){runOnUiThread(()->{if(shown)releases.auto(enabled);});}
  @JavascriptInterface public void openRelease(){runOnUiThread(()->{if(shown)releases.download();});}
  @JavascriptInterface public void cancelReleaseDownload(){runOnUiThread(()->{if(shown)releases.cancelDownload();});}

  @JavascriptInterface public String regionChecks(){return regionChecks.json();}
  @JavascriptInterface public void startRegionChecks(){runOnUiThread(()->{if(shown&&!isFinishing())regionChecks.start();});}
  @JavascriptInterface public void cancelRegionChecks(){runOnUiThread(()->regionChecks.cancel());}
  @JavascriptInterface public void measure(){if(shown&&"up".equals(TunnelService.state()))tor.refreshLatency();}
  @JavascriptInterface public boolean systemReduced(){try{return android.provider.Settings.Global.getFloat(getContentResolver(),android.provider.Settings.Global.ANIMATOR_DURATION_SCALE,1f)==0f;}catch(RuntimeException e){return false;}}
  @JavascriptInterface public boolean systemDark(){return (getResources().getConfiguration().uiMode&android.content.res.Configuration.UI_MODE_NIGHT_MASK)==android.content.res.Configuration.UI_MODE_NIGHT_YES;}
  @JavascriptInterface public void theme(String v){runOnUiThread(()->bars(v));}
 }
 private boolean launching(){return !operation.isEmpty()&&SystemClock.elapsedRealtime()-sent<2300;}
 private void begin(){if(!shown||TunnelService.locked()||consent.pending()||launching())return;try{problem="";Routes.check(this,Routes.read(this));Intent need=android.net.VpnService.prepare(this);if(need!=null){ownRequest=consent.begin("start");startActivityForResult(need,ownRequest);}else launch();}catch(Exception e){consent.cancel();ownRequest=-1;problem="Подключение не началось. Проверь разрешение и выбор приложений.";}}
 private void launch(){try{operation="start";sent=SystemClock.elapsedRealtime();startForegroundService(new Intent(this,TunnelService.class));}catch(RuntimeException e){operation="";problem="Android не разрешил запустить сервис.";}}
 protected void onActivityResult(int id,int code,Intent data){super.onActivityResult(id,code,data);if(releases!=null&&releases.activityResult(id,code))return;if(!VpnConsent.ours(id)||id!=ownRequest)return;ownRequest=-1;if(consent.finish(id)==null)return;if(code==RESULT_OK&&android.net.VpnService.prepare(this)==null)launch();else problem="Разрешение VPN не получено. Можно попробовать снова.";}
 protected void onSaveInstanceState(Bundle b){b.putInt("consent",ownRequest);super.onSaveInstanceState(b);}
 public void onBackPressed(){if(view==null){super.onBackPressed();return;}view.evaluateJavascript("Boolean(window.emberBack && window.emberBack())",r->{if(!"true".equals(r))moveTaskToBack(true);});}
 @Override public void onConfigurationChanged(android.content.res.Configuration c){super.onConfigurationChanged(c);invalidateInventory();if(view!=null)view.evaluateJavascript("window.emberThemeChanged && window.emberThemeChanged()",null);}
 protected void onResume(){super.onResume();shown=true;releases.visible(true);tor.warmLocalFiles();if(view!=null){view.onResume();view.postDelayed(()->{if(shown)requestInventory(false);},240);}}
 protected void onPause(){shown=false;if(releases!=null)releases.visible(false);if(view!=null)view.onPause();super.onPause();}
 protected void onStop(){if(regionChecks!=null)regionChecks.cancel();super.onStop();}
 @Override public void onTrimMemory(int level){super.onTrimMemory(level);if(level>=ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW){iconEpoch++;icons.evictAll();}}
 protected void onDestroy(){if(receiverRegistered){try{unregisterReceiver(packageChanges);}catch(RuntimeException ignored){}receiverRegistered=false;}icons.evictAll();if(releases!=null)releases.close();if(regionChecks!=null)regionChecks.cancel();synchronized(inventoryLock){inventory.shutdownNow();}if(isFinishing()&&ownRequest>=0)consent.cancel();if(view!=null){view.removeJavascriptInterface("Ember");view.destroy();view=null;}super.onDestroy();}
}

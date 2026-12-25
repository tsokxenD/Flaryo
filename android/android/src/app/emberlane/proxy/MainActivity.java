package app.emberlane.proxy;
import android.app.*;import android.content.*;import android.os.*;import android.net.*;import android.view.*;import android.webkit.*;import org.json.*;
import java.util.*;import java.io.*;
public final class MainActivity extends Activity{
 private static final String HOST="emberlane.local",HOME="https://"+HOST+"/index.html";private WebView view;
 private static final VpnConsent consent=new VpnConsent();
 private RegionCheckClient regionChecks;private ReleaseMonitor releases;
 private int ownRequest=-1;private EmbeddedTor tor;private volatile boolean shown;
 private volatile String operation="",problem="";private volatile long sent;
 private final android.util.LruCache<String,String> icons=new android.util.LruCache<String,String>(550000){protected int sizeOf(String k,String v){return v.length();}};
 private volatile String cachedApps="";private volatile long listed;private boolean scanning;private final java.util.concurrent.ExecutorService inventory=java.util.concurrent.Executors.newSingleThreadExecutor();
 public void onCreate(Bundle saved){super.onCreate(saved);if(saved!=null){ownRequest=saved.getInt("consent",-1);consent.restored(ownRequest);}
  regionChecks=new RegionCheckClient(this);tor=EmbeddedTor.get(this);releases=new ReleaseMonitor(this,tor,()->{if(shown&&view!=null)view.evaluateJavascript("window.emberReleaseChanged && window.emberReleaseChanged()",null);});view=new WebView(this);String pref=Routes.read(this).optString("theme","system");boolean light="light".equals(pref)||("system".equals(pref)&&((getResources().getConfiguration().uiMode&48)==16));bars(light);
  WebSettings s=view.getSettings();s.setJavaScriptEnabled(true);s.setDomStorageEnabled(true);s.setAllowFileAccess(false);s.setAllowContentAccess(false);s.setAllowUniversalAccessFromFileURLs(false);s.setAllowFileAccessFromFileURLs(false);s.setSupportMultipleWindows(false);s.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
  if(Build.VERSION.SDK_INT>=33)s.setAlgorithmicDarkeningAllowed(false);else if(Build.VERSION.SDK_INT>=29)s.setForceDark(WebSettings.FORCE_DARK_OFF);
  view.setWebViewClient(new WebViewClient(){public WebResourceResponse shouldInterceptRequest(WebView v,WebResourceRequest q){return content(q);}public boolean shouldOverrideUrlLoading(WebView v,WebResourceRequest q){return true;}});
  view.addJavascriptInterface(new Api(),"Ember");setContentView(view);view.loadUrl(HOME);
 }
 private void bars(boolean light){int bg=light?0xfffaf9f6:0xff20211e;getWindow().setStatusBarColor(bg);getWindow().setNavigationBarColor(bg);getWindow().getDecorView().setSystemUiVisibility(light?(View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR|View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR):0);if(view!=null)view.setBackgroundColor(bg);}
 private WebResourceResponse no(){return new WebResourceResponse("text/plain","UTF-8",403,"Forbidden",Collections.emptyMap(),new ByteArrayInputStream(new byte[0]));}
 private WebResourceResponse content(WebResourceRequest q){Uri u=q.getUrl();String p=u.getPath();if(!"https".equals(u.getScheme())||!HOST.equals(u.getHost())||u.getUserInfo()!=null||u.getPort()!=-1||p==null||!"GET".equals(q.getMethod())||p.contains("..")||p.contains("//")||!p.matches("/[a-zA-Z0-9./_-]+"))return no();String x=p.substring(p.lastIndexOf('.')+1);String mime=x.equals("html")?"text/html":x.equals("js")?"text/javascript":x.equals("css")?"text/css":x.equals("svg")?"image/svg+xml":x.equals("ttf")?"font/ttf":x.equals("woff2")?"font/woff2":x.equals("png")?"image/png":null;if(mime==null)return no();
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
  @JavascriptInterface public synchronized boolean appsReady(){long now=SystemClock.elapsedRealtime();
   if(!scanning&&(cachedApps.isEmpty()||now-listed>30000)&&!inventory.isShutdown()){scanning=true;inventory.execute(()->{String rows="[]";try{rows=Routes.inventory(MainActivity.this).toString();}catch(RuntimeException ignored){}synchronized(this){cachedApps=rows;listed=SystemClock.elapsedRealtime();scanning=false;}});}
   return !cachedApps.isEmpty();
  }
  @JavascriptInterface public String apps(){appsReady();return cachedApps.isEmpty()?"[]":cachedApps;}
  @JavascriptInterface public String icon(String pkg){if(!PackageInventory.validId(pkg))return "";String v=icons.get(pkg);if(v==null){v=Routes.icon(MainActivity.this,pkg);icons.put(pkg,v);}return v;}
  @JavascriptInterface public String status(){ActiveSession snapshot=TunnelService.session;String s=snapshot.state,m=snapshot.message;if(consent.pending()){s="permission";m="Ожидаем разрешение Android";}else if(launching()&&!TunnelService.locked()){s="connecting";m="Подключение к прокси";}else if(!problem.isEmpty()&&(s.equals("off")||s.equals("failed"))){s="failed";m=problem;}
   JSONObject x=tor.info();Object ms=x.opt("latencyMs");long mono=SystemClock.elapsedRealtime(),connected=snapshot.elapsed(mono),age=mono-x.optLong("measuredElapsed",0); String connectingPhase="";long connectingMs=-1;if("connecting".equals(s)){String inner=x.optString("state"),phase=x.optString("stage");connectingPhase="ready".equals(inner)?"vpn":"connecting".equals(inner)?("bridge".equals(phase)?"preparing":"fallback".equals(phase)?"retry":phase):"preparing";if("connecting".equals(snapshot.state)&&snapshot.stateSince>=0&&mono>=snapshot.stateSince)connectingMs=mono-snapshot.stateSince;}boolean fresh="up".equals(s)&&x.optLong("measuredElapsed",0)>0&&age>=0&&age<TorRouteTelemetry.LIVE_TTL;return json("state",s,"message",m,"connectPhase",connectingPhase,"connectElapsedMs",connectingMs>=0?Long.valueOf(connectingMs):JSONObject.NULL,"connectedElapsedMs","up".equals(s)&&connected>=0?Long.valueOf(connected):JSONObject.NULL,"progress",x.optInt("progress"),"latencyMs",fresh&&ms!=null?ms:JSONObject.NULL,"latestMs",fresh?x.optInt("latestMs",-1):-1,"actualRegion",fresh?x.optString("actualRegion"):"","measuredAt",fresh?x.optLong("measuredAt"):JSONObject.NULL,"regionState",x.optString("regionState"),"latencyState",x.optString("latencyState")).toString();}
  @JavascriptInterface public void connect(){runOnUiThread(()->begin());}
  @JavascriptInterface public void disconnect(){runOnUiThread(()->{boolean pending=consent.pending();consent.cancel();if(pending&&ownRequest!=-1){try{finishActivity(ownRequest);}catch(Exception ignored){}ownRequest=-1;}operation="";problem="";
   if(TunnelService.locked()||sent>0&&!pending&&SystemClock.elapsedRealtime()-sent<3000){try{startService(new Intent(MainActivity.this,TunnelService.class).setAction(TunnelService.STOP));}catch(RuntimeException ignored){}}sent=0;});}
  @JavascriptInterface public String releaseStatus(){return releases.json();}
  @JavascriptInterface public void checkRelease(){runOnUiThread(()->{if(shown)releases.check(true);});}
  @JavascriptInterface public void autoRelease(boolean enabled){runOnUiThread(()->{if(shown)releases.auto(enabled);});}
  @JavascriptInterface public void openRelease(){runOnUiThread(()->{if(!shown)return;String page=releases.destination();if(!page.isEmpty())try{startActivity(new Intent(Intent.ACTION_VIEW,Uri.parse(page)).addCategory(Intent.CATEGORY_BROWSABLE));}catch(ActivityNotFoundException ignored){}});}
  @JavascriptInterface public String regionChecks(){return regionChecks.json();}
  @JavascriptInterface public void startRegionChecks(){runOnUiThread(()->{if(shown&&!isFinishing())regionChecks.start();});}
  @JavascriptInterface public void cancelRegionChecks(){runOnUiThread(()->regionChecks.cancel());}
  @JavascriptInterface public void measure(){if(shown&&"up".equals(TunnelService.state()))tor.refreshLatency();}
  @JavascriptInterface public boolean systemReduced(){try{return android.provider.Settings.Global.getFloat(getContentResolver(),android.provider.Settings.Global.ANIMATOR_DURATION_SCALE,1f)==0f;}catch(RuntimeException e){return false;}}
  @JavascriptInterface public boolean systemDark(){return (getResources().getConfiguration().uiMode&android.content.res.Configuration.UI_MODE_NIGHT_MASK)==android.content.res.Configuration.UI_MODE_NIGHT_YES;}
  @JavascriptInterface public void theme(String v){runOnUiThread(()->bars("light".equals(v)));}
 }
 private boolean launching(){return !operation.isEmpty()&&SystemClock.elapsedRealtime()-sent<2300;}
 private void begin(){if(!shown||TunnelService.locked()||consent.pending()||launching())return;try{problem="";Routes.check(this,Routes.read(this));Intent need=android.net.VpnService.prepare(this);if(need!=null){ownRequest=consent.begin("start");startActivityForResult(need,ownRequest);}else launch();}catch(Exception e){consent.cancel();ownRequest=-1;problem="Подключение не началось. Проверь разрешение и выбор приложений.";}}
 private void launch(){try{operation="start";sent=SystemClock.elapsedRealtime();startForegroundService(new Intent(this,TunnelService.class));}catch(RuntimeException e){operation="";problem="Android не разрешил запустить сервис.";}}
 protected void onActivityResult(int id,int code,Intent data){super.onActivityResult(id,code,data);if(!VpnConsent.ours(id)||id!=ownRequest)return;ownRequest=-1;if(consent.finish(id)==null)return;if(code==RESULT_OK&&android.net.VpnService.prepare(this)==null)launch();else problem="Разрешение VPN не получено. Можно попробовать снова.";}
 protected void onSaveInstanceState(Bundle b){b.putInt("consent",ownRequest);super.onSaveInstanceState(b);}
 public void onBackPressed(){if(view==null){super.onBackPressed();return;}view.evaluateJavascript("Boolean(window.emberBack && window.emberBack())",r->{if(!"true".equals(r))moveTaskToBack(true);});}
 @Override public void onConfigurationChanged(android.content.res.Configuration c){super.onConfigurationChanged(c);if(view!=null)view.evaluateJavascript("window.emberThemeChanged && window.emberThemeChanged()",null);}
 protected void onResume(){super.onResume();shown=true;releases.visible(true);tor.warmLocalFiles();if(view!=null)view.onResume();}
 protected void onPause(){shown=false;if(releases!=null)releases.visible(false);if(view!=null)view.onPause();super.onPause();}
 protected void onStop(){if(regionChecks!=null)regionChecks.cancel();super.onStop();}
 protected void onDestroy(){if(releases!=null)releases.close();if(regionChecks!=null)regionChecks.cancel();inventory.shutdownNow();if(isFinishing()&&ownRequest>=0)consent.cancel();if(view!=null){view.removeJavascriptInterface("Ember");view.destroy();view=null;}super.onDestroy();}
}

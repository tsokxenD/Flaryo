package app.emberlane.proxy;

import android.app.Activity;import android.content.*;import android.content.pm.PackageInfo;import android.os.*;import org.json.*;
import java.io.*;import java.nio.charset.StandardCharsets;import java.util.concurrent.*;

/** Activity-bound notification. No background service, alarm or push permission. */
final class ReleaseMonitor {
 private final android.os.Handler ui=new Handler(Looper.getMainLooper());
 private final ExecutorService worker=Executors.newSingleThreadExecutor();
 private final UpdateDownloader updater;private ReleasePolicy.Asset asset;private final SharedPreferences prefs;private final EmbeddedTor tor;private final Runnable notify;
 private final String current, repo;
 private static final long DAY=86400000L,MANUAL=60000L;
 private boolean visible,closed,automatic;private int run;private ReleaseWire wire;private Runnable deadline;
 private String state,latest="",foundRepo="";private long checkedAt,lastManualElapsed=-1,lastAutoElapsed=-1;
 ReleaseMonitor(Activity base,EmbeddedTor tor,Runnable notify){
  updater=new UpdateDownloader(base,notify);
  Context app=base.getApplicationContext();prefs=app.getSharedPreferences("public_releases",Context.MODE_PRIVATE);this.tor=tor;this.notify=notify;
  String v="",r="";try{PackageInfo p=app.getPackageManager().getPackageInfo(app.getPackageName(),0);v=p.versionName;}catch(Exception ignored){}
  try(BufferedReader in=new BufferedReader(new InputStreamReader(app.getAssets().open("config/repository.txt"),StandardCharsets.US_ASCII))){String line=in.readLine();if(line!=null)r=line.trim();}catch(Exception ignored){}
  current=ReleasePolicy.stable(v)?v:"";repo=ReleasePolicy.repo(r)?r:"";
  automatic=!repo.isEmpty()&&prefs.getBoolean("auto",true);
  checkedAt=prefs.getLong("checked",0);restore();
 }
 private void restore(){
  foundRepo=prefs.getString("latest_repo",repo);if(!ReleasePolicy.repo(foundRepo))foundRepo=repo;
  latest=prefs.getString("latest","");if(!ReleasePolicy.stable(latest))latest="";
  asset=null;
  try {if(!latest.isEmpty())asset=new ReleasePolicy.Asset(foundRepo,latest,prefs.getString("latest_name",""),prefs.getLong("latest_size",0),prefs.getString("latest_digest",""));}
  catch(IllegalArgumentException ignored){}
  state=repo.isEmpty()||current.isEmpty()?"unconfigured":latest.isEmpty()?"idle":ReleasePolicy.compare(latest,current)>0?"available":"current";
 }
 synchronized String json(){JSONObject j=new JSONObject();try{j.put("state",state).put("version",current).put("latest",latest).put("auto",automatic).put("checkedAt",checkedAt);updater.snapshot(j);}catch(JSONException ignored){}return j.toString();}
 private int routePort(){String state=TunnelService.state();return "up".equals(state)?(tor.readyPort()>0?tor.readyPort():-1):"off".equals(state)?0:-1;}
 synchronized void download(){if(visible&&!closed&&"available".equals(state)&&ReleasePolicy.stable(latest)&&ReleasePolicy.compare(latest,current)>0){final int port=routePort();updater.begin(asset,port,()->port>=0&&routePort()==port);}}
 synchronized void cancelDownload(){updater.cancel();}
 boolean activityResult(int id,int result){return updater.activityResult(id,result);}
 void visible(boolean v){synchronized(this){visible=v;updater.visible(v);ui.removeCallbacks(tick);if(v){ui.postDelayed(tick,700);notify.run();}else stopRequest();}}
 private final Runnable tick=new Runnable(){public void run(){synchronized(ReleaseMonitor.this){if(!visible||closed)return;check(false);ui.postDelayed(this,60*60*1000L);}}};
 synchronized void auto(boolean value){automatic=value&&!repo.isEmpty();prefs.edit().putBoolean("auto",automatic).apply();if(!automatic){stopRequest();}notify.run();if(automatic)check(false);}
 private void clearDeadline(){if(deadline!=null){ui.removeCallbacks(deadline);deadline=null;}}
 private void stopRequest(){clearDeadline();if(wire!=null){run++;wire.cancel();wire=null;restore();}}
 synchronized void close(){closed=true;visible=false;ui.removeCallbacks(tick);stopRequest();updater.close();worker.shutdownNow();}
 synchronized void check(boolean manual){
  if(!visible||closed||wire!=null||updater.busy()||repo.isEmpty()||current.isEmpty()||(!manual&&!automatic))return;
  long now=System.currentTimeMillis(),clock=SystemClock.elapsedRealtime();
  if(!manual&&(!ReleasePolicy.due(now,prefs.getLong("attempt",0),DAY)||lastAutoElapsed>=0&&clock>=lastAutoElapsed&&clock-lastAutoElapsed<300000L))return;
  if(manual&&lastManualElapsed>=0&&clock>=lastManualElapsed&&clock-lastManualElapsed<MANUAL)return;
  String network=TunnelService.state();final int port;
  if("up".equals(network)){port=tor.readyPort();}else if("off".equals(network)){port=0;}else{port=-1;}
  if(port<0||("up".equals(network)&&port==0)){if(manual){state="deferred";notify.run();}return;}
  if(manual)lastManualElapsed=clock;else lastAutoElapsed=clock;
  state="checking";notify.run();final int gen=++run; final ReleaseWire fetcher=wire=new ReleaseWire();
  deadline=()->{synchronized(ReleaseMonitor.this){if(gen==run&&wire==fetcher){fetcher.cancel();finish(gen,"offline",null,repo);}}};
  ui.postDelayed(deadline,14000L);
  // Timers only become persistent on completion, not after the user closes the screen.
  worker.execute(()->{
   String result="offline",source=repo;ReleasePolicy.Asset found=null;try{
    // Do not fall back from an active proxy to a direct connection.
    String s=TunnelService.state();if(port==0&&!"off".equals(s)||port>0&&(!"up".equals(s)||tor.readyPort()!=port))result="deferred";
    else{
     MoatWire.Response http=fetcher.fetch(source,true,port);
     String retry=ReleasePolicy.retryByName(source,http.status);
     // Do not trust redirects/Location, query strings, API URLs or arbitrary owners.
     // If numeric-ID API is unavailable, try one literal canonical path on the SAME transport.
     if(!retry.isEmpty()){
      String nowState=TunnelService.state();
      if(port==0&&!"off".equals(nowState)||port>0&&(!"up".equals(nowState)||tor.readyPort()!=port)){result="deferred";http=null;}
      else {http=fetcher.fetch(retry,false,port);}
     }
     if(http!=null){
      if(http.status==404){result="notPublished";}
      else if(http.status==200&&http.contentType.contains("json")){
       JSONArray releases=new JSONArray(http.body);
       // A stable repo ID survives the rename. Validate each asset using the exact
       // canonical page and download URLs of ONE allowed repo, not a mix of both.
       ReleasePolicy.Asset old=bestAsset(releases,ReleasePolicy.LEGACY),fresh=bestAsset(releases,ReleasePolicy.CURRENT);
       if(fresh!=null&&(old==null||ReleasePolicy.compare(fresh.version,old.version)>=0)){source=ReleasePolicy.CURRENT;found=fresh;}
       else if(old!=null){source=ReleasePolicy.LEGACY;found=old;}
       result=found==null?"notPublished":ReleasePolicy.compare(found.version,current)>0?"available":"current";
      }
     }
    }
   }catch(Exception ignored){}
   final String outcome=result,origin=source;final ReleasePolicy.Asset v=found;ui.post(()->finish(gen,outcome,v,origin));
  });
 }
 private synchronized void finish(int gen,String outcome,ReleasePolicy.Asset v,String origin){
  if(closed||!visible||gen!=run||wire==null)return;clearDeadline();wire=null;state=outcome;
  if(!"deferred".equals(outcome)){
   long now=System.currentTimeMillis();SharedPreferences.Editor e=prefs.edit().putLong("attempt",now);
   if("available".equals(outcome)||"current".equals(outcome)||"notPublished".equals(outcome)){
    asset=v;updater.offerChanged(v);latest=v==null?"":v.version;foundRepo=ReleasePolicy.repo(origin)?origin:repo;checkedAt=now;
    e.putString("latest",latest).putString("latest_repo",foundRepo).putLong("checked",now)
     .putString("latest_name",v==null?"":v.name).putLong("latest_size",v==null?0:v.size).putString("latest_digest",v==null||!v.verified()?"":"sha256:"+v.sha);
   }e.apply();
  }notify.run();
 }
 static String best(JSONArray releases,String repo){ReleasePolicy.Asset a=bestAsset(releases,repo);return a==null?"":a.version;}
 static ReleasePolicy.Asset bestAsset(JSONArray releases,String repo){
  ReleasePolicy.Asset best=null;
  for(int i=0;i<Math.min(releases.length(),16);i++){JSONObject r=releases.optJSONObject(i);if(r==null||!Boolean.FALSE.equals(r.opt("draft"))||!Boolean.FALSE.equals(r.opt("prerelease")))continue;
   JSONArray assets=r.optJSONArray("assets");if(assets==null)continue;
   for(int a=0;a<Math.min(assets.length(),100);a++){JSONObject x=assets.optJSONObject(a);if(x==null)continue;
    String v=ReleasePolicy.knownAsset(repo,r.optString("tag_name"),r.optString("html_url"),false,x.optString("name"),x.optString("browser_download_url"),x.optString("state"),x.optLong("size",0));
    if(!v.isEmpty()){
     ReleasePolicy.Asset candidate=new ReleasePolicy.Asset(repo,v,x.optString("name"),x.optLong("size",0),x.optString("digest"));
     if(best==null||ReleasePolicy.compare(v,best.version)>0||v.equals(best.version)&&!best.verified()&&candidate.verified())best=candidate;
    }
   }
  }return best;
 }
}

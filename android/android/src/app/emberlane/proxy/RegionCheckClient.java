package app.emberlane.proxy;
import android.app.Activity;import android.content.*;import android.os.*;import org.json.*;import java.util.*;
/** UI process only. Read-only stage and error snapshots. No local URLs, IPs, transport details or keys. */
final class RegionCheckClient {
 static final int START=1,CANCEL=2,EVENT=3;private static final java.util.concurrent.atomic.AtomicInteger NEXT=new java.util.concurrent.atomic.AtomicInteger();
 final Activity activity;final Handler main=new Handler(Looper.getMainLooper());private boolean busy,ack;
 private int run,progress=-1;private long begin,end,phaseStart;private String phase="idle",current="",code="",message="";
 private Messenger outgoing;private ServiceConnection bound;private final Map<String,Entry> rows=new LinkedHashMap<>();
 static final class Entry{String state="idle",reason="",code="";int ms=-1;long at,elapsed,start,stop;}
 RegionCheckClient(Activity a){activity=a;for(String k:Regions.CHOICES)rows.put(k,new Entry());}
 private long now(){return SystemClock.elapsedRealtime();}
 private void phase(String p,String msg,int pct){if(!p.equals(phase))phaseStart=now();phase=p;message=msg;progress=pct;}
 private synchronized void finish(int gen,String why,String outcome,String failure){if(gen!=run||!busy)return;busy=false;end=now();phase(outcome,why,-1);code=failure;current="";
  for(Entry row:rows.values())if(row.state.equals("pending")||row.state.equals("measuring")){row.state="cancelled".equals(outcome)?"cancelled":"failed";row.reason=why;row.code=failure;row.stop=end;}
  ServiceConnection b=bound;bound=null;outgoing=null;if(b!=null)try{activity.unbindService(b);}catch(Exception ignored){}
 }
 private final Messenger receiver=new Messenger(new Handler(Looper.getMainLooper(),m->{if(m.what!=EVENT)return true;Bundle b=m.getData();synchronized(this){if(!busy||b.getInt("run")!=run)return true;ack=true;
  String k=b.getString("key",""),s=b.getString("state","failed"),txt=b.getString("text",""),c=b.getString("code","");
  if(k.equals("phase")){phase(s,txt,b.getInt("pct",-1));return true;}if(k.equals("done")){finish(run,txt,s.equals("done")?"done":"failed",c);return true;}
  Entry e=rows.get(k);if(e==null)return true;e.reason=txt;e.code=c;
  if(s.equals("measuring")){current=k;e.start=now();e.stop=0;e.state=s;phase("countries",ProbeStage.text("countries"),-1);}
  else if(s.equals("measured")&&b.getInt("ms",-1)>0){e.state=s;e.ms=b.getInt("ms");e.elapsed=e.stop=now();e.at=System.currentTimeMillis();current="";}
  else{e.state="failed";e.stop=now();current="";}}return true;}));
 synchronized void start(){if(busy)return;int gen=NEXT.incrementAndGet();run=gen;busy=true;ack=false;begin=phaseStart=now();end=0;code="";current="";phase("binding",ProbeStage.text("binding"),-1);
  for(String k:Regions.CHOICES){Entry e=new Entry();e.state="pending";rows.put(k,e);}
  ServiceConnection sc=new ServiceConnection(){public void onServiceConnected(ComponentName n,IBinder binder){synchronized(RegionCheckClient.this){if(!busy||gen!=run)return;try{outgoing=new Messenger(binder);Message m=Message.obtain(null,START);m.arg1=gen;m.replyTo=receiver;outgoing.send(m);}catch(RemoteException x){finish(gen,ProbeStage.explain("N01"),"failed","N01");}}}
   public void onServiceDisconnected(ComponentName n){finish(gen,ProbeStage.explain("N10"),"failed","N10");}public void onBindingDied(ComponentName n){finish(gen,ProbeStage.explain("N10"),"failed","N10");}public void onNullBinding(ComponentName n){finish(gen,ProbeStage.explain("N01"),"failed","N01");}};
  bound=sc;try{if(!activity.bindService(new Intent(activity,RegionProbeService.class),sc,Context.BIND_AUTO_CREATE))finish(gen,ProbeStage.explain("N01"),"failed","N01");}catch(RuntimeException e){finish(gen,ProbeStage.explain("N01"),"failed","N01");}
  main.postDelayed(()->{synchronized(this){if(busy&&run==gen&&!ack)finish(gen,ProbeStage.explain("N01"),"failed","N01");}},ProbeStage.BIND_LIMIT);
  main.postDelayed(()->{synchronized(this){if(busy&&run==gen)finish(gen,ProbeStage.explain("N08"),"failed","N08");}},ProbeStage.BIND_LIMIT+ProbeStage.OVERALL+1800);
 }
 synchronized void cancel(){if(!busy)return;try{if(outgoing!=null){Message m=Message.obtain(null,CANCEL);m.arg1=run;outgoing.send(m);}}catch(RemoteException ignored){}finish(run,"Проверка отменена","cancelled","");}
 synchronized String json(){JSONObject out=new JSONObject(),v=new JSONObject();long t=now(),clock=busy?t:end;try{for(String k:Regions.CHOICES){Entry e=rows.get(k);boolean fresh=e.state.equals("measured")&&Regions.fresh(t,e.elapsed);v.put(k,new JSONObject().put("state",e.state.equals("measured")&&!fresh?"idle":e.state).put("ms",fresh?e.ms:JSONObject.NULL).put("at",fresh?e.at:JSONObject.NULL).put("elapsedMs",e.start==0?0:Math.max(0,(e.stop==0?t:e.stop)-e.start)).put("reason",e.reason).put("errorCode",e.code));}
  out.put("running",busy).put("rows",v).put("phase",phase).put("message",message).put("progress",progress).put("current",current).put("errorCode",code).put("elapsedMs",begin==0?0:Math.max(0,clock-begin)).put("phaseElapsedMs",phaseStart==0?0:Math.max(0,clock-phaseStart));
  }catch(JSONException ignored){}return out.toString();}
}

package app.emberlane.proxy;
import android.app.Activity;import android.content.*;import android.content.pm.*;import android.net.Uri;import android.os.*;import android.provider.Settings;import java.io.*;import java.util.concurrent.*;import java.util.function.BooleanSupplier;import org.json.*;
/** User-started update, then system-mediated install. Never grants permissions
 * or declares installation complete without Android replacing the app. */
final class UpdateDownloader {
 private static final int INSTALL=30741, PERMISSION=30742;
 private final Activity owner;private final Handler ui=new Handler(Looper.getMainLooper());private final Runnable redraw;
 private final ExecutorService worker=Executors.newSingleThreadExecutor();
 private volatile int generation;private volatile boolean closed;private boolean visible,askedPermission;private DownloadWire wire;
 private ReleasePolicy.Asset offer;private String state="idle",hint="";private volatile long sent,total;private long notified;
 UpdateDownloader(Activity a,Runnable notify){owner=a;redraw=notify;File dir=UpdateProvider.folder(a);File[] old=dir.listFiles();if(old!=null)for(File f:old)if(System.currentTimeMillis()-f.lastModified()>2L*86400000L)f.delete();}
 synchronized boolean busy(){return "downloading".equals(state)||"verifying".equals(state)||"installer".equals(state)||"permission".equals(state);}
 synchronized JSONObject snapshot(JSONObject out)throws JSONException{int percent=total<=0?0:(int)Math.min(100,sent*100/total);return out.put("updateState",state).put("updatePercent",percent).put("updateBytes",sent).put("updateTotal",total).put("updateHint",hint);}
 synchronized void offerChanged(ReleasePolicy.Asset candidate){if(!busy()&&offer!=null&&(candidate==null||!offer.version.equals(candidate.version)||!offer.sha.equals(candidate.sha))){offer=null;state="idle";hint="";sent=total=0;}}
 synchronized void visible(boolean yes){
  visible=yes;
  if(yes&&askedPermission){askedPermission=false;if(offer!=null&&"permission".equals(state)){state="ready";hint="";if(owner.getPackageManager().canRequestPackageInstalls())launch(false);else {hint="Разрешите установку этого APK в настройках Android.";redraw.run();}}}
 }
 private static byte[][] signatures(PackageInfo p){if(p==null||p.signingInfo==null)return null;Signature[] s=p.signingInfo.getApkContentsSigners();if(s==null)return null;byte[][] out=new byte[s.length][];for(int i=0;i<s.length;i++)out[i]=s[i].toByteArray();return out;}
 private void verifyPackage(File f,ReleasePolicy.Asset candidate)throws Exception{
  PackageManager pm=owner.getPackageManager();
  PackageInfo installed=pm.getPackageInfo(owner.getPackageName(),PackageManager.GET_SIGNING_CERTIFICATES);
  PackageInfo incoming=pm.getPackageArchiveInfo(f.getAbsolutePath(),PackageManager.GET_SIGNING_CERTIFICATES);
  if(incoming==null||!UpdateIntegrity.identity(installed.packageName,installed.versionName,installed.getLongVersionCode(),signatures(installed),
    incoming.packageName,incoming.versionName,incoming.getLongVersionCode(),signatures(incoming),candidate))
   throw new UpdateIntegrity.Invalid("identity");
 }
 synchronized void begin(ReleasePolicy.Asset a,int port,BooleanSupplier route){
  if(closed||!visible||busy())return;
  if(a==null||!a.verified()){state="error";hint="GitHub не предоставил контрольную сумму APK. Обновите список версий.";redraw.run();return;}
  offer=a;final File dir=UpdateProvider.folder(owner),ready=new File(dir,a.sha+".apk");
  if(!dir.isDirectory()&&!dir.mkdirs()){state="error";hint="Не удалось создать временную папку APK.";redraw.run();return;}
  if(!ready.isFile()&&(port<0||!route.getAsBoolean())){state="error";hint="Дождитесь подключения прокси или отключите его.";redraw.run();return;}
  if(!ready.isFile()&&dir.getUsableSpace()<a.size+8*1024*1024L){state="error";hint="Недостаточно места для загрузки обновления.";redraw.run();return;}
  int gen=++generation;sent=ready.isFile()?a.size:0;total=a.size;hint="";notified=0;boolean cached=ready.isFile();
  state=cached?"verifying":"downloading";final DownloadWire downloader=wire=new DownloadWire();redraw.run();
  worker.execute(()->{
   File part=null;String error="";
   try{
    if(cached){UpdateIntegrity.hash(ready,a,()->valid(gen));verifyPackage(ready,a);}
    else{
     part=File.createTempFile("download-", ".part.apk",dir);
     downloader.download(a,port,()->valid(gen)&&route.getAsBoolean(),part,n->progress(gen,n));
     check(gen);
     // A real SHA-256 match is required before the APK is parsed or exposed.
     ui.post(()->{synchronized(this){if(valid(gen)){state="verifying";sent=total;redraw.run();}}});
     UpdateIntegrity.hash(part,a,()->valid(gen));verifyPackage(part,a);
     synchronized(this){check(gen);if(!part.renameTo(ready))throw new IOException("cache rename");part=null;}
    }
    check(gen);
   }catch(UpdateIntegrity.Invalid invalid){error="identity".equals(invalid.getMessage())?"APK не совпадает с пакетом, версией или подписью Flaryo.":"Контрольная сумма или размер APK не совпали.";if(cached&&valid(gen))ready.delete();}
   catch(Exception failure){error=route.getAsBoolean()||cached?"Загрузка не завершена. Повторите попытку.":"Соединение изменилось. Повторите загрузку.";}
   finally{if(part!=null)part.delete();}
   final String outcome=error;ui.post(()->finish(gen,outcome,ready));
  });
 }
 private boolean valid(int gen){return !closed&&generation==gen;}
 private void check(int gen)throws IOException{if(!valid(gen))throw new InterruptedIOException();}
 private synchronized void progress(int gen,long n){
  if(!valid(gen))return;sent=n;long now=SystemClock.elapsedRealtime();
  if(n==total||now-notified>160){notified=now;ui.post(()->{synchronized(this){if(valid(gen)&&visible)redraw.run();}});}
 }
 private synchronized void finish(int gen,String outcome,File file){
  if(!valid(gen))return;wire=null;if(!outcome.isEmpty()){state="error";hint=outcome;redraw.run();return;}
  state="ready";sent=total;hint="APK проверен. Android запросит подтверждение.";redraw.run();
  if(visible)launch(true);
 }
 private synchronized void launch(boolean askPermission){
  if(!visible||closed||offer==null||!"ready".equals(state))return;File file=new File(UpdateProvider.folder(owner),offer.sha+".apk");
  if(!file.isFile()||file.length()!=offer.size){state="error";hint="Проверенный APK больше недоступен. Скачайте его снова.";redraw.run();return;}
  if(!owner.getPackageManager().canRequestPackageInstalls()){
   if(!askPermission){hint="Разрешите установку APK для Flaryo.";redraw.run();return;}
   try{state="permission";askedPermission=true;hint="Разрешите установку APK в системном меню.";redraw.run();owner.startActivityForResult(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,Uri.parse("package:"+owner.getPackageName())),PERMISSION);}
   catch(RuntimeException e){askedPermission=false;state="ready";hint="Не удалось открыть настройки установки APK.";redraw.run();}return;
  }
  try{
   Uri uri=UpdateProvider.uri(owner,offer.sha);
   Intent install=new Intent(Intent.ACTION_INSTALL_PACKAGE);install.setDataAndType(uri,UpdateProvider.MIME);
   install.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);install.setClipData(ClipData.newRawUri("Flaryo update",uri));install.putExtra(Intent.EXTRA_RETURN_RESULT,true);
   state="installer";hint="Подтвердите обновление в системном окне Android.";redraw.run();owner.startActivityForResult(install,INSTALL);
  }catch(RuntimeException e){state="ready";hint="Android не открыл установщик. Повторите попытку.";redraw.run();}
 }
 synchronized boolean activityResult(int id,int result){
  if(id==INSTALL){if(offer!=null){state="ready";hint=result==Activity.RESULT_OK?"Откройте Flaryo снова после обновления.":"Установка не завершена. Можно повторить.";redraw.run();}return true;}
  if(id==PERMISSION)return true; // onResume observes actual OS permission, not a result flag.
  return false;
 }
 synchronized void cancel(){if(!"downloading".equals(state)&&!"verifying".equals(state))return;generation++;if(wire!=null)wire.cancel();wire=null;state="cancelled";sent=0;hint="Загрузка отменена.";redraw.run();}
 synchronized void close(){closed=true;generation++;if(wire!=null)wire.cancel();wire=null;worker.shutdownNow();}
}

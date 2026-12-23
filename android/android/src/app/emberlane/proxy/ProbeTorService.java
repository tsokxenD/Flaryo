package app.emberlane.proxy;
import android.app.Application;import android.content.*;import java.io.*;
import org.torproject.jni.TorService;
/** Runs ONLY in :regioncheck. Give the stock tor-android service a separate data, control and cache namespace.
 * No ProcessBuilder, executable permissions, shell, or TCP control listener needed. */
public final class ProbeTorService extends TorService {
 static final String FOLDER="er_probe_core";
 static void verifyProcess(){String s=Application.getProcessName();if(s==null||!s.endsWith(":regioncheck"))throw new IllegalStateException("unexpected-process");}
 static Context configContext(final Context real){verifyProcess();return new ContextWrapper(real){
  @Override public File getDir(String name,int mode){return real.getDir(FOLDER,MODE_PRIVATE);}
  @Override public File getCacheDir(){return privateCache(real);}
 };}
 private static File privateCache(Context real){File d=new File(real.getCacheDir(),"er_probe_cache");if(!d.isDirectory()&&!d.mkdirs()&&!d.isDirectory())throw new IllegalStateException("cache");return d;}
 @Override public File getDir(String name,int mode){verifyProcess();return super.getDir(FOLDER,MODE_PRIVATE);}
 @Override public File getCacheDir(){verifyProcess();return privateCache(getBaseContext());}
 @Override public Context getApplicationContext(){return configContext(super.getApplicationContext());}
}

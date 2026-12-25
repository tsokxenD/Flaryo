package app.emberlane.proxy;
import org.json.*;
import java.util.*;
import android.content.*;
import android.content.pm.*;
import android.graphics.*;
import android.graphics.drawable.Drawable;
import java.io.*;
final class Routes {
 static final String PREF="emberlane.ui.v12", KEY="config";
 static synchronized JSONObject read(Context c){try{SharedPreferences pref=c.getSharedPreferences(PREF,0);JSONObject obj=new JSONObject(pref.getString(KEY,"{}"));if(obj.has("region")){String before=obj.optString("region");String norm=Regions.normalize(before);if(!norm.equals(before)){obj.put("region",norm);pref.edit().putString(KEY,obj.toString()).apply();}}return obj;}catch(Exception e){return new JSONObject();}}
 static String cleanMode(JSONObject x){return "white".equals(x.optString("mode"))?"white":"black";}
 static String region(JSONObject x){return Regions.normalize(x.optString("region","auto"));}
 static LinkedHashSet<String> keys(JSONObject x){LinkedHashSet<String> a=new LinkedHashSet<>();JSONArray rows=x.optJSONArray("apps");if(rows!=null)for(int i=0;i<rows.length()&&i<600;i++){String id=rows.optString(i);if(PackageInventory.validId(id))a.add(id);}return a;}
 static boolean eligible(Context c,String id){try{ApplicationInfo v=c.getPackageManager().getApplicationInfo(id,0); return v.enabled && (v.flags&ApplicationInfo.FLAG_INSTALLED)!=0&&v.uid!=android.os.Process.myUid() && PackageInventory.validId(id);}catch(Exception e){return false;}}
 static LinkedHashSet<String> installed(Context c,JSONObject x){LinkedHashSet<String> r=keys(x);r.removeIf(id->!eligible(c,id));return r;}
 static void check(Context c,JSONObject x)throws IOException{if(cleanMode(x).equals("white") && installed(c,x).isEmpty())throw new IOException("Выбери хотя бы одно установленное приложение.");}
 static synchronized JSONObject save(Context c,String raw)throws Exception{if(raw==null||raw.length()>100000)throw new IOException("Недопустимые настройки.");JSONObject x=new JSONObject(raw);LinkedHashSet<String> valid=installed(c,x);if(cleanMode(x).equals("white")&&valid.isEmpty())throw new IOException("Выбери хотя бы одно установленное приложение.");JSONObject n=new JSONObject();n.put("mode",cleanMode(x)).put("apps",new JSONArray(valid)).put("region",region(x));String t=x.optString("theme");n.put("theme",t.equals("light")||t.equals("dark")||t.equals("graphite")||t.equals("fog")||t.equals("midnight")||t.equals("terminal")?t:"system").put("reduced",x.optBoolean("reduced",false)).put("retry",x.optBoolean("retry",true)).put("intro",x.optBoolean("intro",false));c.getSharedPreferences(PREF,0).edit().putString(KEY,n.toString()).apply();return n;}
 static JSONArray inventory(Context c){JSONArray r=new JSONArray();PackageManager pm=c.getPackageManager();List<ApplicationInfo> list=pm.getInstalledApplications(0);ArrayList<JSONObject> out=new ArrayList<>(); ArrayList<Integer> u=new ArrayList<>();for(ApplicationInfo ai:list)u.add(ai.uid);Map<Integer,Integer> counts=PackageInventory.uidSizes(u);
 for(ApplicationInfo v:list){try{String id=v.packageName;if(v.uid==android.os.Process.myUid()||!v.enabled||(v.flags&ApplicationInfo.FLAG_INSTALLED)==0||!PackageInventory.validId(id)||pm.checkPermission(android.Manifest.permission.INTERNET,id)!=PackageManager.PERMISSION_GRANTED)continue;out.add(new JSONObject().put("id",id).put("label",String.valueOf(v.loadLabel(pm))).put("system",(v.flags&ApplicationInfo.FLAG_SYSTEM)!=0).put("shared",counts.getOrDefault(v.uid,0)>1));}catch(Exception ignored){}}
 out.sort((a,b)->a.optString("label").compareToIgnoreCase(b.optString("label")));for(JSONObject row:out)r.put(row);return r;}
 // Native icon rasterization is off the JS bridge and bounded to 56 px (29 dp display).
 static byte[] iconBytes(Context c,String id){if(!eligible(c,id))return null;Bitmap b=null;try{Drawable d=c.getPackageManager().getApplicationIcon(id);if(d==null)return null;b=Bitmap.createBitmap(56,56,Bitmap.Config.ARGB_8888);d.setBounds(0,0,56,56);d.draw(new Canvas(b));ByteArrayOutputStream os=new ByteArrayOutputStream(4096);if(!b.compress(Bitmap.CompressFormat.PNG,90,os))return null;byte[] bytes=os.toByteArray();return bytes.length<=28672?bytes:null;}catch(Exception e){return null;}finally{if(b!=null)b.recycle();}}
}

package app.emberlane.proxy;
import org.json.*;
public final class UpdateEntryTest{
 static void yes(boolean v){if(!v)throw new AssertionError();}
 public static void main(String[] args)throws Exception{
  String repo="tsokxenD/Flaryo", tag="v1.0.1", asset="Flaryo-1.0.1-Android.apk";
  String base="https://github.com/"+repo+"/releases/";
  JSONObject a=new JSONObject().put("name",asset).put("browser_download_url",base+"download/"+tag+"/"+asset).put("state","uploaded").put("size",19323860);
  JSONObject r=new JSONObject().put("draft",false).put("prerelease",false).put("tag_name",tag).put("html_url",base+"tag/"+tag).put("assets",new JSONArray().put(a));
  JSONArray releases=new JSONArray().put(r);String best=ReleaseMonitor.best(releases,repo);
  yes(best.equals("1.0.1")&&ReleasePolicy.compare(best,"1.0.0")>0&&ReleasePolicy.compare(best,"1.0.1")==0);
  r.put("draft",true);yes(ReleaseMonitor.best(releases,repo).isEmpty());r.put("draft",false).put("prerelease",true);yes(ReleaseMonitor.best(releases,repo).isEmpty());
  System.out.println("PASS baseline official 1.0.0 stable v1.0.1 release selection; draft/prerelease excluded.");
 }
}

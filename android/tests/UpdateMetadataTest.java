package app.emberlane.proxy;
import org.json.*;
public final class UpdateMetadataTest{
 static void yes(boolean v){if(!v)throw new AssertionError();}
 static JSONObject release(String ver,String digest)throws Exception{
  String repo=ReleasePolicy.CURRENT,tag="v"+ver,n="Flaryo-"+ver+"-Android.apk",base="https://github.com/"+repo+"/releases/";
  JSONObject a=new JSONObject().put("name",n).put("browser_download_url",base+"download/"+tag+"/"+n).put("state","uploaded").put("size",19323860).put("digest",digest);
  return new JSONObject().put("draft",false).put("prerelease",false).put("tag_name",tag).put("html_url",base+"tag/"+tag).put("assets",new JSONArray().put(a));
 }
 public static void main(String[] args)throws Exception{
  String d="sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";
  JSONArray rs=new JSONArray().put(release("1.0.1",d)).put(release("1.0.1a",d));
  ReleasePolicy.Asset a=ReleaseMonitor.bestAsset(rs,ReleasePolicy.CURRENT);
  yes(a.version.equals("1.0.1a")&&a.verified()&&a.sha.equals(d.substring(7))&&a.name.equals("Flaryo-1.0.1a-Android.apk"));
  JSONObject draft=release("1.0.2",d).put("draft",true),bad=release("1.0.9",d);
  bad.getJSONArray("assets").getJSONObject(0).put("browser_download_url","https://evil.invalid/file.apk");
  rs.put(draft).put(bad).put(release("1.0.1b",d));yes(ReleaseMonitor.bestAsset(rs,ReleasePolicy.CURRENT).version.equals("1.0.1b"));
  rs.put(release("1.0.2",d));yes(ReleaseMonitor.bestAsset(rs,ReleasePolicy.CURRENT).version.equals("1.0.2"));
  rs.put(release("1.0.3","md5:no"));a=ReleaseMonitor.bestAsset(rs,ReleasePolicy.CURRENT);yes(a.version.equals("1.0.3")&&!a.verified());
  System.out.println("PASS official release metadata: suffix, canonical URLs, newest release, valid SHA digest, absent digest cannot install.");
 }
}

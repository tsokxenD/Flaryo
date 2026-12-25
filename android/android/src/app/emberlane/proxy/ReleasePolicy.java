package app.emberlane.proxy;

import java.util.regex.Pattern;
import java.util.regex.Matcher;
import java.net.URI;

/** Only canonical stable public tags vMAJOR.MINOR.PATCH and this platform's published APK.
 * All navigation destinations are constructed from these constants, never remote free text. */
final class ReleasePolicy {
 static final String HOST="api.github.com";
 static final String ID_PATH="/repositories/1508371923/releases?per_page=16";
 static final String CURRENT="tsokxenD/Flaryo", LEGACY="tsokxenD/Emberlane";
 private static final Pattern V=Pattern.compile("(0|[1-9][0-9]{0,8})\\.(0|[1-9][0-9]{0,8})\\.(0|[1-9][0-9]{0,8})([a-z]?)");
 static final long MAX_APK=524288000L;
 static boolean repo(String v){return CURRENT.equals(v)||LEGACY.equals(v);}
 static String retryByName(String configured,int code){if(!repo(configured)||code!=301&&code!=302&&code!=307&&code!=308&&code!=404)return "";return CURRENT;}
 static boolean stable(String v){return v!=null&&V.matcher(v).matches();}
 static int compare(String a,String b){
  if(a==null||b==null)throw new IllegalArgumentException("invalid version");
  Matcher x=V.matcher(a),y=V.matcher(b);if(!x.matches()||!y.matches())throw new IllegalArgumentException("invalid version");
  for(int i=1;i<=3;i++){int c=Integer.compare(Integer.parseInt(x.group(i)),Integer.parseInt(y.group(i)));if(c!=0)return c;}
  return x.group(4).compareTo(y.group(4)); // 1.0.1 < 1.0.1a < 1.0.1b < 1.0.2
 }
 static String publicPage(String repo,String version){if(!repo(repo)||!stable(version))return "";return "https://github.com/"+repo+"/releases/tag/v"+version;}
 static boolean androidName(String v,String name){return ("Flaryo-"+v+"-Android.apk").equals(name)||("Emberlane-"+v+"-Android.apk").equals(name);}
 static String knownAsset(String repo,String tag,String page,boolean hidden,String name,String url,String state,long size){
  if(hidden||!repo(repo)||tag==null||!tag.startsWith("v")||!stable(tag.substring(1)))return "";
  String v=tag.substring(1);if(!publicPage(repo,v).equals(page)||!androidName(v,name)||size<=0||size>MAX_APK||!"uploaded".equals(state))return "";
  return ("https://github.com/"+repo+"/releases/download/"+tag+"/"+name).equals(url)?v:"";
 }
 static final class Asset {
  final String repo,version,name,sha;final long size;
  Asset(String repo,String version,String name,long size,String digest){
   if(!ReleasePolicy.repo(repo)||!stable(version)||!androidName(version,name)||size<1||size>MAX_APK)throw new IllegalArgumentException("invalid metadata");
   this.repo=repo;this.version=version;this.name=name;this.size=size;this.sha=digest!=null&&digest.matches("sha256:[0-9a-f]{64}")?digest.substring(7):"";
  }
  String url(){return "https://github.com/"+repo+"/releases/download/v"+version+"/"+name;}
  boolean verified(){return !sha.isEmpty();}
 }
 static URI redirect(Asset asset,URI from,String location){
  if(location==null||location.length()>12000||!location.matches("[!-~]+"))throw new IllegalArgumentException("redirect");
  URI u=from.resolve(location);String host=u.getHost(),path=u.getRawPath();
  if(!"https".equals(u.getScheme())||u.getRawUserInfo()!=null||u.getPort()!=-1||u.getRawFragment()!=null||path==null)throw new IllegalArgumentException("redirect");
  if("github.com".equals(host)&&u.getRawQuery()==null&&(
    u.toASCIIString().equals(asset.url())||
    u.toASCIIString().equals("https://github.com/"+CURRENT+"/releases/download/v"+asset.version+"/"+asset.name)))return u;
  // GitHub's signed CDN URLs are pinned to this project's immutable repository id
  // as well as a recognized host and asset path. The file still needs hash/signature.
  if(("release-assets.githubusercontent.com".equals(host)||"objects.githubusercontent.com".equals(host))
     &&path.matches("/github-production-release-asset(?:-2e65be)?/1508371923/[A-Za-z0-9-]{8,100}")
     &&u.getRawQuery()!=null&&!u.getRawQuery().isEmpty())return u;
  throw new IllegalArgumentException("redirect host/path");
 }
 static boolean due(long now,long last,long interval){return last<=0||now<last||now-last>=interval;}
 private ReleasePolicy(){}
}

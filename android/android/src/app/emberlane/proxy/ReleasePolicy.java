package app.emberlane.proxy;

import java.util.regex.Pattern;

/** Only canonical stable public tags vMAJOR.MINOR.PATCH and this platform's published APK.
 * All navigation destinations are constructed from these constants, never remote free text. */
final class ReleasePolicy {
 static final String HOST="api.github.com";
 private static final Pattern REPO=Pattern.compile("[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?/Emberlane",Pattern.CASE_INSENSITIVE);
 private static final Pattern V=Pattern.compile("(?:0|[1-9][0-9]{0,8})\\.(?:0|[1-9][0-9]{0,8})\\.(?:0|[1-9][0-9]{0,8})");
 static boolean repo(String v){return v!=null&&REPO.matcher(v).matches();}
 static boolean stable(String v){return v!=null&&V.matcher(v).matches();}
 static int compare(String a,String b){
  if(!stable(a)||!stable(b))throw new IllegalArgumentException("invalid version");
  String[] x=a.split("\\."),y=b.split("\\.");
  for(int i=0;i<3;i++){int c=Integer.compare(Integer.parseInt(x[i]),Integer.parseInt(y[i]));if(c!=0)return c;}return 0;
 }
 static String publicPage(String repo,String version){if(!repo(repo)||!stable(version))return "";return "https://github.com/"+repo+"/releases/tag/v"+version;}
 static String name(String version){return "Emberlane-"+version+"-Android.apk";}
 static String knownAsset(String repo,String tag,String page,boolean hidden,String name,String url,String state,long size){
  if(hidden||!repo(repo)||tag==null||!tag.startsWith("v")||!stable(tag.substring(1)))return "";
  String v=tag.substring(1);if(!page.equals(publicPage(repo,v))||!name(v).equals(name)||size<=0||size>524288000L||!"uploaded".equals(state))return "";
  return url.equals("https://github.com/"+repo+"/releases/download/"+tag+"/"+name(v))?v:"";
 }
 static boolean due(long now,long last,long interval){return last<=0||now<last||now-last>=interval;}
 private ReleasePolicy(){}
}

package app.emberlane.proxy;

import java.util.regex.Pattern;

/** Only canonical stable public tags vMAJOR.MINOR.PATCH and this platform's published APK.
 * All navigation destinations are constructed from these constants, never remote free text. */
final class ReleasePolicy {
 static final String HOST="api.github.com";
 static final String ID_PATH="/repositories/1508371923/releases?per_page=16";
 static final String CURRENT="tsokxenD/Flaryo", LEGACY="tsokxenD/Emberlane";
 private static final Pattern V=Pattern.compile("(?:0|[1-9][0-9]{0,8})\\.(?:0|[1-9][0-9]{0,8})\\.(?:0|[1-9][0-9]{0,8})");
 static boolean repo(String v){return CURRENT.equals(v)||LEGACY.equals(v);}
 static String retryByName(String configured,int code){if(!repo(configured)||code!=301&&code!=302&&code!=307&&code!=308&&code!=404)return "";return CURRENT;}
 static boolean stable(String v){return v!=null&&V.matcher(v).matches();}
 static int compare(String a,String b){
  if(!stable(a)||!stable(b))throw new IllegalArgumentException("invalid version");
  String[] x=a.split("\\."),y=b.split("\\.");
  for(int i=0;i<3;i++){int c=Integer.compare(Integer.parseInt(x[i]),Integer.parseInt(y[i]));if(c!=0)return c;}return 0;
 }
 static String publicPage(String repo,String version){if(!repo(repo)||!stable(version))return "";return "https://github.com/"+repo+"/releases/tag/v"+version;}
 static boolean androidName(String v,String name){return ("Flaryo-"+v+"-Android.apk").equals(name)||("Emberlane-"+v+"-Android.apk").equals(name);}
 static String knownAsset(String repo,String tag,String page,boolean hidden,String name,String url,String state,long size){
  if(hidden||!repo(repo)||tag==null||!tag.startsWith("v")||!stable(tag.substring(1)))return "";
  String v=tag.substring(1);if(!publicPage(repo,v).equals(page)||!androidName(v,name)||size<=0||size>524288000L||!"uploaded".equals(state))return "";
  return ("https://github.com/"+repo+"/releases/download/"+tag+"/"+name).equals(url)?v:"";
 }
 static boolean due(long now,long last,long interval){return last<=0||now<last||now-last>=interval;}
 private ReleasePolicy(){}
}

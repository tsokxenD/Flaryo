package app.emberlane.proxy;
public final class ReleasePolicyTest{
 static void assertThat(boolean b){if(!b)throw new AssertionError();}
 public static void main(String[] args){
  assertThat(ReleasePolicy.compare("1.0.1","1.0.0")>0); // First future Flaryo update.
  assertThat(ReleasePolicy.ID_PATH.equals("/repositories/1508371923/releases?per_page=16"));
  String repo="tsokxenD/Emberlane",page="https://github.com/"+repo+"/releases/tag/v1.0.2",name="Emberlane-1.0.2-Android.apk",url="https://github.com/"+repo+"/releases/download/v1.0.2/"+name;
  assertThat(ReleasePolicy.repo(repo));for(String bad:new String[]{"","x/other","user/Emberlane?a=b","u//Emberlane","user.example/Emberlane","github.com/user/Emberlane"})assertThat(!ReleasePolicy.repo(bad));
  assertThat(ReleasePolicy.compare("1.10.1","1.9.88")>0);assertThat(ReleasePolicy.compare("1.0.0","1.0.0")==0);assertThat(ReleasePolicy.compare("0.9.9","1.0.0")<0);
  for(String bad:new String[]{"v1.0.0","1.0.0-beta.1","1.0.0+meta","01.0.0","1.0","1/0/1","0.1.00","100000000000000000.0.1","../1.2.3"})assertThat(!ReleasePolicy.stable(bad));
  assertThat("1.0.2".equals(ReleasePolicy.knownAsset(repo,"v1.0.2",page,false,name,url,"uploaded",23800000)));
  assertThat(ReleasePolicy.knownAsset(repo,"v1.0.2",page,true,name,url,"uploaded",1).isEmpty());
  assertThat(ReleasePolicy.knownAsset(repo,"v1.0.2",page,false,name,url,"starter",1).isEmpty());
  assertThat(ReleasePolicy.knownAsset(repo,"v1.0.2",page,false,"Emberlane-1.0.2-Windows.exe",url,"uploaded",1).isEmpty());
  assertThat(ReleasePolicy.knownAsset(repo,"v1.0.2",page,false,name,url,"uploaded",0).isEmpty());
  assertThat(ReleasePolicy.knownAsset(repo,"v1.0.2",page,false,name,url.replace("/tsokxenD/","/Other/"),"uploaded",1).isEmpty());
  assertThat(ReleasePolicy.knownAsset(repo,"v1.0.2",page.replace("https:","http:"),false,name,url,"uploaded",1).isEmpty());
  assertThat(ReleasePolicy.knownAsset(repo,"v1.0.2",page,false,name,url+"?track=true","uploaded",1).isEmpty());
  assertThat(!ReleasePolicy.due(999,980,20));assertThat(ReleasePolicy.due(1000,980,20));assertThat(ReleasePolicy.due(979,980,20));
  for(String r:new String[]{ReleasePolicy.CURRENT,ReleasePolicy.LEGACY}){
   String other=r.equals(ReleasePolicy.CURRENT)?ReleasePolicy.LEGACY:ReleasePolicy.CURRENT;
   for(int status:new int[]{301,302,307,308,404})assertThat(ReleasePolicy.CURRENT.equals(ReleasePolicy.retryByName(r,status)));
   for(int status:new int[]{200,401,403,429,500})assertThat(ReleasePolicy.retryByName(r,status).isEmpty());
   String pp=ReleasePolicy.publicPage(r,"1.0.2");assertThat(pp.equals("https://github.com/"+r+"/releases/tag/v1.0.2"));
   for(String nn:new String[]{"Flaryo-1.0.2-Android.apk","Emberlane-1.0.2-Android.apk"}){
    String uu="https://github.com/"+r+"/releases/download/v1.0.2/"+nn;
    assertThat(ReleasePolicy.knownAsset(r,"v1.0.2",pp,false,nn,uu,"uploaded",2).equals("1.0.2"));
    assertThat(ReleasePolicy.knownAsset(r,"v1.0.2",pp,false,nn,uu.replace(r,other),"uploaded",2).isEmpty());
   }
  }
  for(String rr:new String[]{"Other/Flaryo","Other/Emberlane","tsokxenD/Flaryo-old","tsokxenD/FLARYO?x","tsokxenD/Flaryo/../Emberlane","https://evil.example/"}){assertThat(!ReleasePolicy.repo(rr));assertThat(ReleasePolicy.retryByName(rr,301).isEmpty());}
  System.out.println("PASS stable version ordering, Android-only asset, pinned URLs, release state, update cooldown");
 }
}

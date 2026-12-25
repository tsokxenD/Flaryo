package app.emberlane.proxy;
import java.io.*;
import java.util.*;
import java.security.cert.X509Certificate;
import com.android.apksig.ApkVerifier;
import org.json.*;
/** Run with exact original v1.0.1a ReleasePolicy, ReleaseMonitor and UpdateIntegrity sources. */
public final class ExactUpgradeTest {
 static void require(boolean ok,String msg){if(!ok)throw new AssertionError(msg);}
 static byte[][] verifiedSigners(File file)throws Exception{
  ApkVerifier.Result r=new ApkVerifier.Builder(file).build().verify();require(r.isVerified(),"APK signature not verified");List<X509Certificate> cs=r.getSignerCertificates();byte[][] out=new byte[cs.size()][];for(int i=0;i<out.length;i++)out[i]=cs.get(i).getEncoded();return out;
 }
 public static void main(String[] args)throws Exception{
  File old=new File(args[0]),apk=new File(args[1]);String oldPkg=args[2],oldVersion=args[3],newPkg=args[5],newVersion=args[6];long oldCode=Long.parseLong(args[4]),newCode=Long.parseLong(args[7]);
  String sha=UpdateIntegrity.hex(UpdateIntegrity.digest().digest(java.nio.file.Files.readAllBytes(apk.toPath()))),repo=ReleasePolicy.CURRENT,base="https://github.com/"+repo+"/releases/";
  JSONObject row=new JSONObject().put("name",apk.getName()).put("browser_download_url",base+"download/v"+newVersion+"/"+apk.getName()).put("state","uploaded").put("size",apk.length()).put("digest","sha256:"+sha);
  JSONObject release=new JSONObject().put("tag_name","v"+newVersion).put("html_url",base+"tag/v"+newVersion).put("draft",false).put("prerelease",false).put("assets",new JSONArray().put(row));
  ReleasePolicy.Asset offer=ReleaseMonitor.bestAsset(new JSONArray().put(release),repo);require(offer!=null&&offer.verified(),"original updater rejects asset metadata");
  UpdateIntegrity.hash(apk,offer,()->true);byte[][] oldSigners=verifiedSigners(old),newSigners=verifiedSigners(apk);
  require(UpdateIntegrity.identity(oldPkg,oldVersion,oldCode,oldSigners,newPkg,newVersion,newCode,newSigners,offer),"exact old updater rejects update identity");
  require(!UpdateIntegrity.identity(oldPkg,oldVersion,oldCode,oldSigners,newPkg,newVersion,oldCode,newSigners,offer),"wrong version code accepted");
  require(!UpdateIntegrity.identity(oldPkg,oldVersion,oldCode,oldSigners,"app.flaryo.rust.preview",newVersion,newCode,newSigners,offer),"wrong app accepted");
  System.out.println("PASS exact 1.0.1a updater accepted v1.0.2 GitHub-shaped asset metadata, APK bytes/SHA256, verified same signer, exact package, higher versionCode; denied stale build and different package.");
 }
}

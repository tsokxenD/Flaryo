package app.emberlane.proxy;
import java.io.*;
import java.security.*;
import java.util.*;
import java.util.function.BooleanSupplier;
/** Byte and identity gates shared between the installer and the JVM regression tests. */
final class UpdateIntegrity {
 static final class Invalid extends IOException {Invalid(String text){super(text);}}
 static MessageDigest digest() {try{return MessageDigest.getInstance("SHA-256");}catch(NoSuchAlgorithmException e){throw new AssertionError(e);}}
 static String hex(byte[] b){StringBuilder s=new StringBuilder();for(byte v:b){s.append("0123456789abcdef".charAt((v>>4)&15));s.append("0123456789abcdef".charAt(v&15));}return s.toString();}
 static void hash(File file,ReleasePolicy.Asset a,BooleanSupplier live)throws IOException{
  if(!a.verified()||!file.isFile()||file.length()!=a.size)throw new Invalid("size");
  MessageDigest d=digest();long n=0;try(InputStream in=new FileInputStream(file)){
   byte[] b=new byte[65536];int k;while((k=in.read(b))!=-1){if(!live.getAsBoolean())throw new InterruptedIOException();n+=k;if(n>a.size)throw new Invalid("size");d.update(b,0,k);}
  }
  if(n!=a.size||!a.sha.equals(hex(d.digest())))throw new Invalid("sha256");
 }
 static boolean identity(String installedPackage,String installedVersion,long installedCode,byte[][] installedSigners,String incomingPackage,String incomingVersion,long incomingCode,byte[][] incomingSigners,ReleasePolicy.Asset a){
  return a!=null&&a.verified()&&installedPackage!=null&&installedPackage.equals(incomingPackage)&&a.version.equals(incomingVersion)
    &&ReleasePolicy.stable(installedVersion)&&ReleasePolicy.compare(incomingVersion,installedVersion)>0&&incomingCode>installedCode
    &&sameSigner(installedSigners,incomingSigners);
 }
 static boolean sameSigner(byte[][] a,byte[][] b){
  if(a==null||b==null||a.length==0||a.length!=b.length)return false;
  Set<String> x=new HashSet<>(),y=new HashSet<>();
  for(byte[] sig:a){if(sig==null||sig.length==0)return false;x.add(hex(digest().digest(sig)));}
  for(byte[] sig:b){if(sig==null||sig.length==0)return false;y.add(hex(digest().digest(sig)));}
  return x.size()==a.length&&y.size()==b.length&&x.equals(y);
 }
}

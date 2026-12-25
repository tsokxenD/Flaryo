package app.emberlane.proxy;
public final class OldSuffixTest{
 public static void main(String[] args){
  if(ReleasePolicy.stable("1.0.1a"))throw new AssertionError("Unexpected suffix support in published old Android app");
  System.out.println("PASS exact official 1.0.1 policy ignores v1.0.1a (manual APK required once).");
 }
}

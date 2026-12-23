package app.emberlane.proxy;
import java.util.*;import java.io.*;
public class LogicTest{
 static void yes(boolean b){if(!b)throw new AssertionError();} static Set<String> s(String... x){return new LinkedHashSet<>(Arrays.asList(x));}
 public static void main(String[] a)throws Exception{
  ActiveSession snap=ActiveSession.off();yes(snap.elapsed(880)==-1);
  snap=snap.next("connecting","pending",3456);yes(snap.elapsed(6543)==-1);
  snap=snap.next("up","connected",7000);yes(snap.elapsed(7000)==0);yes(snap.elapsed(8000)==1000);yes(snap.elapsed(6999)==-1);
  snap=snap.next("up","connected",9000);yes(snap.elapsed(26458000)==26451000);
  snap=snap.next("blocked","lost",26458001);yes(snap.elapsed(26458002)==-1);
  snap=snap.next("up","recovered",26500000);yes(snap.elapsed(26500750)==750);
  for(String away:new String[]{"stopping","failed","off","connecting","permission","blocked"}){
      snap=snap.next(away,away,26600000);yes(snap.elapsed(26700000)==-1);
  }
  System.out.println("PASS native connected duration: confirmed up only, monotonic, hidden on loss, resets after recovery");
  yes("first_hop".equals(ConnectProgress.phase(2)));yes("directory".equals(ConnectProgress.phase(40)));yes("circuit".equals(ConnectProgress.phase(95)));
  yes(ConnectProgress.grace(54000,110000,50000,50,true)==4000);yes(ConnectProgress.grace(54000,110000,34000,80,true)==0);
  yes(ConnectProgress.grace(54000,110000,53800,2,true)==0);yes(ConnectProgress.grace(72001,110000,72000,90,true)==0);
  yes(ConnectProgress.grace(54000,110000,53000,95,false)==0);
  System.out.println("PASS observed bootstrap stage labels and bounded fallback grace while progress is real");
  final List<String> v=new ArrayList<>();RouteApply.apply(false,"self",s("one","gone","self"),id->{throw new AssertionError();},id->{if(id.equals("gone"))return false;v.add(id);return true;});yes(v.equals(Arrays.asList("self","one")));
  v.clear();RouteApply.apply(true,"self",s("gone","one","self"),id->{if(id.equals("gone"))return false;v.add(id);return true;},id->{throw new AssertionError();});yes(v.equals(Arrays.asList("one")));
  for(Set<String> zero:Arrays.asList(s(),s("self"),s("gone","self"))){boolean failed=false;try{RouteApply.apply(true,"self",zero,id->false,id->{throw new AssertionError();});}catch(IOException e){failed=true;}yes(failed);}
  yes(Regions.CHOICES.equals(Arrays.asList("de","nl","fi","ca")));for(String k:Regions.CHOICES){yes(k.equals(Regions.normalize(k)));yes(Regions.confirmed(k,k.toUpperCase(Locale.ROOT),200));yes(!Regions.confirmed(k,"?",200));}
  for(String gone:new String[]{"us","gb","fr","ch","se","pl","jp","","old",null})yes("auto".equals(Regions.normalize(gone)));
  yes(!Regions.confirmed("de","us",70));yes(!Regions.confirmed("de","de",0));yes(!Regions.confirmed("fr","fr",35));yes(Regions.fresh(600000,1)&&!Regions.fresh(600001,1)&&!Regions.fresh(1,2));
  yes(ProbeStage.progress("NOTICE BOOTSTRAP PROGRESS=15 TAG=handshake")==15);yes(ProbeStage.progress("PROGRESS=100")==100);yes(ProbeStage.progress("invalid line")==-1);
  yes(!ProbeStage.explain("R04").equals(ProbeStage.explain("R05")));yes(ProbeStage.BIND_LIMIT<10000&&ProbeStage.BIND_LIMIT<ProbeStage.OVERALL);
  Samples m=new Samples();yes(m.push(1000,200)==200);yes(m.push(5000,800)==500);yes(m.push(10000,201)==201);yes(m.push(175000,1500)==1500);m.clear();yes(m.push(999,100)==100);
  VpnConsent c=new VpnConsent();int r=c.begin("1");c.cancel();int k=c.begin("2");yes(c.finish(r)==null);yes("2".equals(c.finish(k)));yes(!c.pending());
  System.out.println("PASS app allow/deny and uninstalled race; session-isolated rolling median; cancelled/stale VPN consent");
 }
}

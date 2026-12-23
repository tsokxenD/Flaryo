package app.emberlane.proxy;
import java.util.*;
final class Regions {
 static final List<String> CHOICES=Collections.unmodifiableList(Arrays.asList("de","nl","fi","ca"));
 static String normalize(String x){String s=x==null?"":x.toLowerCase(Locale.ROOT);return CHOICES.contains(s)?s:"auto";}
 static boolean confirmed(String requested,String actual,int ms){return CHOICES.contains(requested)&&requested.equalsIgnoreCase(actual)&&ms>0;}
 static final long CHECK_TTL=600000L;
 static boolean fresh(long now,long then){return then>0&&now>=then&&now-then<CHECK_TTL;}
}

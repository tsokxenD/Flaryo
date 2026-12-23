package app.emberlane.proxy;

import java.io.IOException;
import java.net.Socket;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.function.BooleanSupplier;

/** Time the HTTPS identity check, not ICMP or the RTT of unrelated app streams. */
final class TorRouteTelemetry {
    private static final String TAG="emberlane-route-check"; // only local SOCKS, not forwarded
    private static final Pattern HOP=Pattern.compile("^\\$([0-9A-Fa-f]{40})(?:[~=][^ ]+)?$");
    interface Control { String info(String key) throws IOException; }

    static final class Sample {
        final int ms; final String country;
        Sample(int ms,String country){this.ms=ms;this.country=country;}
    }
    static Sample sample(int localPort,int epoch,Control c,BooleanSupplier current){
        String tag=TAG+"-"+epoch;
        if(!current.getAsBoolean())return null;
        long start=System.nanoTime();
        if(!MoatWire.verified(localPort,tag)||!current.getAsBoolean())return null;
        int ms=(int)Math.max(1,(System.nanoTime()-start)/1000000L);
        return new Sample(ms,c==null?"":country(c,epoch));
    }
    static String country(Control c,int epoch){
        try {
            String digest=sampleExit(c.info("circuit-status"),epoch);
            if(digest.isEmpty())return "";
            String routerIp=relayIp(c.info("ns/id/"+digest));
            if(routerIp.isEmpty())return "";
            String cc=c.info("ip-to-country/"+routerIp);
            return cc!=null&&cc.matches("[a-zA-Z]{2}")?cc.toLowerCase(Locale.ROOT):"";
        }catch(Exception ignored){return "";}
    }
    static String sampleExit(String raw,int epoch){
        String marker=" SOCKS_USERNAME="+((char)34)+TAG+"-"+epoch+((char)34)+" ";
        if(raw==null||raw.length()>150000)return "";
        String exit="";
        for(String row:raw.split("\\r?\\n")){
            if(!(" "+row+" ").contains(marker))continue;
            String[] columns=row.split(" +",4);
            if(columns.length<4||!"BUILT".equals(columns[1])||!columns[0].matches("[0-9]+"))continue;
            boolean external=false,internal=false;
            for(String field:columns[3].split(" +")){
                if("PURPOSE=GENERAL".equals(field))external=true;
                if(field.startsWith("BUILD_FLAGS=")&&(field.contains("IS_INTERNAL")||field.contains("ONEHOP_TUNNEL")))internal=true;
            }
            if(!external||internal)continue;
            String[] hops=columns[2].split(",");
            if(hops.length<3)continue;
            Matcher last=HOP.matcher(hops[hops.length-1]);
            if(!last.matches())continue;
            String candidate=last.group(1).toUpperCase(Locale.ROOT);
            if(!exit.isEmpty()&&!exit.equals(candidate))return ""; // old + new circuits both open
            exit=candidate;
        }
        return exit;
    }
    static String relayIp(String line){
        if(line==null||line.length()>20000)return "";
        for(String row:line.split("\\r?\\n")){
            if(!row.startsWith("r "))continue;
            String[] parts=row.split(" +");
            if(parts.length>=9&&parts[6].matches("(?:[0-9]{1,3}\\.){3}[0-9]{1,3}"))return parts[6];
            // In microdescriptor status format the descriptor-digest column is omitted.
            if(parts.length>=8&&parts[5].matches("(?:[0-9]{1,3}\\.){3}[0-9]{1,3}"))return parts[5];
        }
        return "";
    }
}

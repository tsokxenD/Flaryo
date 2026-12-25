package app.emberlane.proxy;

import java.io.IOException;
import java.util.Locale;
import java.util.function.BooleanSupplier;

/** Time the HTTPS identity check, not ICMP or the RTT of unrelated app streams. */
final class TorRouteTelemetry {
    private static final String TAG="emberlane-route-check"; // only local SOCKS, not forwarded
    static final long LIVE_TTL=120000L; // matches desktop live-sample expiry
    interface Control { String info(String key) throws IOException; }

    static final class Sample {
        final int ms; final String country;
        Sample(int ms,String country){this.ms=ms;this.country=country;}
    }
    static Sample sample(int localPort,int epoch,Control c,BooleanSupplier current){
        String tag=TAG+"-"+epoch;
        if(!current.getAsBoolean())return null;
        try{
            MoatWire.Reading r=MoatWire.measured(localPort,tag);
            if(!current.getAsBoolean())return null;
            String cc="";
            if(c!=null&&!r.ip.isEmpty()){
                try {String value=c.info("ip-to-country/"+r.ip);
                    if(value!=null&&value.matches("[a-zA-Z]{2}"))cc=value.toLowerCase(Locale.ROOT);
                }catch(IOException ignored){}
            }
            return current.getAsBoolean()?new Sample(r.headersMs,cc):null;
        }catch(Exception e){return null;}
    }
}

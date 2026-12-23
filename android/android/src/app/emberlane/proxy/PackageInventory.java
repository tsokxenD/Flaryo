package app.emberlane.proxy;

import java.util.*;
import java.util.regex.Pattern;

/** Pure, profile-local inventory policy. App labels/icons never leave the device. */
final class PackageInventory {
    private static final Pattern ID=Pattern.compile("(?:[a-zA-Z][a-zA-Z_0-9]*\\.)+[a-zA-Z][a-zA-Z_0-9]*");
    static boolean validId(String id) {return id!=null&&id.length()<200&&ID.matcher(id).matches();}
    static boolean visible(String id,String own,boolean installed){
        return installed&&!Objects.equals(id,own)&&validId(id);
    }
    static String kind(boolean system,boolean game){return game?"game":system?"system":"app";}
    static Map<Integer,Integer> uidSizes(Collection<Integer> uids){
        final Map<Integer,Integer> counts=new HashMap<>();
        for(Integer uid:uids)if(uid!=null&&uid>=0)counts.put(uid,counts.getOrDefault(uid,0)+1);
        return counts;
    }
}

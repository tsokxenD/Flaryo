package app.emberlane.proxy;
import java.io.IOException;import java.util.*;
/** This is the actual branch used by VpnService.Builder. Empty Android allowlists mean 'all'. */
final class RouteApply {
 interface Rule {boolean add(String pkg) throws Exception;}
 static void apply(boolean allow,String owner,Set<String> candidates,Rule allowed,Rule excluded)throws Exception{
  int valid=0;if(!allow&&!excluded.add(owner))throw new IOException("owner");
  for(String id:candidates){if(id.equals(owner))continue;if((allow?allowed:excluded).add(id))valid++;}
  if(allow&&valid==0)throw new IOException("empty allowlist");
 }
}

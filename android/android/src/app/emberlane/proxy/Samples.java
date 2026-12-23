package app.emberlane.proxy;
import java.util.*;
/** Median of up to 3 successful HTTPS checks in the last 150 seconds; monotonic clock. */
final class Samples {
 static final long TTL=150000;private final ArrayDeque<long[]> a=new ArrayDeque<>();
 synchronized void clear(){a.clear();}
 synchronized int push(long t,int ms){if(ms<1)throw new IllegalArgumentException("sample");while(!a.isEmpty()&&(t<a.peekFirst()[0]||t-a.peekFirst()[0]>=TTL))a.removeFirst();if(a.size()==3)a.removeFirst();a.addLast(new long[]{t,ms});int[] n=new int[a.size()];int i=0;for(long[] v:a)n[i++]=(int)v[1];Arrays.sort(n);return (int)(((long)n[(n.length-1)/2]+n[n.length/2])/2);}
}

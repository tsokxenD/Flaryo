package app.emberlane.proxy;

/**
 * One process-memory-only authorization transaction. Results belong exclusively
 * to the originating request: a late Android callback cannot authorize a retry.
 * No URL, profile or authorization is serialized to disk.
 */
final class VpnConsent {
    private static final int FIRST=0x2000, LAST=0xfffe;
    private int next=FIRST, active=-1;
    private String profile;
    synchronized void restored(int n){if(ours(n)&&!pending())next=Math.max(next,n+1);}
    synchronized boolean pending(){ return active!=-1; }
    static boolean ours(int n){return n>=FIRST && n<=LAST;}
    synchronized int begin(String packed) {
        if(pending()||packed==null)throw new IllegalStateException("Уже ожидаем решение Android.");
        if(next>LAST)throw new IllegalStateException("Перезапусти приложение, чтобы продолжить.");
        active=next++;profile=packed;return active;
    }
    synchronized String finish(int request) {
        if(active==-1||active!=request)return null;
        String value=profile; cancel();return value;
    }
    synchronized void cancel(){profile=null;active=-1;}
}

package app.emberlane.proxy;

/** Display coarse *observed* stages only; percentages originate in tor-control.
 * Percent is a bootstrap phase identifier, not a prediction of time remaining. */
final class ConnectProgress {
    static String phase(int pct) {
        if (pct < 1) return "engine";
        if (pct < 15) return "first_hop";
        if (pct < 75) return "directory";
        return "circuit";
    }
    // A productive first route gets a short bounded grace; do not throw away 95% at 54s.
    // The final 38s remain available for a real fallback, total deadline is never extended.
    static long grace(long now,long absoluteEnd,long lastAdvance,int pct,boolean firstWithBackup) {
        long delta=now-lastAdvance;
        if(!firstWithBackup||pct<15||delta<0||delta>=8000L)return 0L;
        return Math.max(0L,Math.min(8000L-delta,absoluteEnd-now-38000L));
    }
    // Bounded lightweight poll of locally started TUN thread, only if not already running.
    static final long[] LOCAL_RECHECK_MS={10,20,35,55,80,100};
}

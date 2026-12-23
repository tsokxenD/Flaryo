package app.emberlane.proxy;

/** Single immutable service snapshot, shared with the WebView bridge.
 * All times are Android elapsedRealtime; no wall-clock or saved preference
 * is used. An Activity can be recreated without restarting the session.
 */
final class ActiveSession {
    final String state, message;
    private final long connectedSince;
    final long stateSince;
    private ActiveSession(String state, String message, long connectedSince, long stateSince) {
        this.state = state; this.message = message; this.connectedSince = connectedSince; this.stateSince = stateSince;
    }
    static ActiveSession off() { return new ActiveSession("off", "Выключено", -1L, -1L); }
    ActiveSession next(String newState, String newMessage, long elapsedNow) {
        long start = "up".equals(newState)
            ? ("up".equals(state) ? connectedSince : elapsedNow) : -1L;
        return new ActiveSession(newState, newMessage, start, newState.equals(state) ? stateSince : elapsedNow);
    }
    long elapsed(long elapsedNow) {
        return connectedSince >= 0L && elapsedNow >= connectedSince ? elapsedNow - connectedSince : -1L;
    }
}

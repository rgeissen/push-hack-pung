package live.pung.android

/**
 * Which of the app's windows is the one in front. Android may put a second window in the place of the first (seen on a Pixel
 * after an update, 2026-12-22): the new one starts, and only then the old one stops. What the old one ends then (the
 * sound, the Rack's reading) is the new one's: only the window in front may end it.
 */
class Front {
    private var window: Any? = null
    val there: Boolean @Synchronized get() = window != null
    @Synchronized fun came(w: Any) { window = w }
    /** true where [w] was the one in front, and nothing is now */
    @Synchronized fun went(w: Any): Boolean = (window === w).also { if (it) window = null }
}

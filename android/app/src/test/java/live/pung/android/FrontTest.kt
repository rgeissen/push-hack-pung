package live.pung.android

import org.junit.Assert.*
import org.junit.Test

class FrontTest {
    @Test fun aWindowThatStopsAfterTheNextOneStartedEndsNothing() {
        val f = Front(); val old = Any(); val new = Any()
        f.came(old); f.came(new)
        assertFalse("the old window's late stop", f.went(old)); assertTrue(f.there)
        assertTrue("the window in front is left", f.went(new)); assertFalse(f.there)
    }
    @Test fun aWindowLeftAndOpenedAgain() {
        val f = Front(); val w = Any()
        f.came(w); assertTrue(f.went(w)); assertFalse("stopped twice", f.went(w))
        f.came(w); assertTrue(f.there); assertTrue(f.went(w))
    }
}

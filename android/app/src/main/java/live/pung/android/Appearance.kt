// Appearance: System, Light or Dark, one choice for the whole app (ios/shared/Rack/Appearance.swift), and with it how the
// instruments' faceplates go in the light: light with it, which is how it begins, or as their makers drew them
// (src/striplight.go). The choice is put on the activity's own configuration (MainActivity), so what is drawn here and the
// page in the web views follow at once.
package live.pung.android

import android.content.Context
import android.content.SharedPreferences
import android.content.res.Configuration
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Contrast
import androidx.compose.material.icons.outlined.DarkMode
import androidx.compose.material.icons.outlined.LightMode
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.vector.ImageVector

/** what the player chose, kept on this device */
fun Context.prefs(): SharedPreferences = applicationContext.getSharedPreferences("pung", Context.MODE_PRIVATE)

enum class Appearance(val title: String, val icon: ImageVector) {
    System("System", Icons.Outlined.Contrast), Light("Light", Icons.Outlined.LightMode), Dark("Dark", Icons.Outlined.DarkMode);

    /** the context with this appearance (System: as the device has it) */
    fun on(c: Context): Context {
        if (this == System) return c
        val cfg = Configuration(c.resources.configuration)
        cfg.uiMode = (cfg.uiMode and Configuration.UI_MODE_NIGHT_MASK.inv()) or if (this == Dark) Configuration.UI_MODE_NIGHT_YES else Configuration.UI_MODE_NIGHT_NO
        return c.createConfigurationContext(cfg)
    }

    companion object {
        fun of(c: Context): Appearance = c.prefs().getString("appearance", null)?.let { n -> entries.firstOrNull { it.name == n } } ?: System
        fun keep(c: Context, a: Appearance) = c.prefs().edit().putString("appearance", a.name).apply()
    }
}

object Faceplates {
    var light by mutableStateOf(true); private set
    fun read(c: Context) { light = c.prefs().getBoolean("faceplates.light", true) }
    fun set(c: Context, on: Boolean) { light = on; c.prefs().edit().putBoolean("faceplates.light", on).apply() }
}

// An instrument's picture, as Pung draws it on this device (src/screendraw.go, served at /screens/<id>/): its panel, or its
// first page. Read once and kept while the process lives, the least used let go first.
package live.pung.android.rack

import android.graphics.BitmapFactory
import android.util.LruCache
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.produceState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import live.pung.android.Faceplates
import live.pung.android.Pung
import org.json.JSONObject

/** how a picture stands on the page: dark; on a light page (what Pung draws light, a maker's panel as it was made); there with the faceplates light too */
enum class PictureLight { Dark, Page, All }

object RackPictures {
    private var index: JSONObject? = null
    private val lock = Mutex()
    // (1920 by 320 is 2.4 MB: about thirty in memory, more than any list shows at once)
    private val kept = object : LruCache<String, ImageBitmap>(72 shl 20) { override fun sizeOf(k: String, v: ImageBitmap) = v.width * v.height * 4 }

    private fun key(module: String, light: PictureLight) = "$module ${light.name}"
    fun now(module: String, light: PictureLight): ImageBitmap? = kept.get(key(module, light))

    suspend fun image(module: String, light: PictureLight): ImageBitmap? = now(module, light) ?: withContext(Dispatchers.IO) {
        val idx = lock.withLock { index ?: Pung.call("GET", "/screens/index.json").takeIf { it.ok }?.json?.also { index = it } } ?: return@withContext null
        val e = idx.optJSONObject(module) ?: return@withContext null
        val file = e.optString("panel").ifEmpty { e.optJSONArray("pages")?.optJSONObject(0)?.optString("file") ?: "" }
        if (file.isEmpty()) return@withContext null
        val r = Pung.call("GET", "/screens/$module/" + when (light) { PictureLight.Dark -> file; PictureLight.Page -> file.removeSuffix(".png") + "-original.png"; PictureLight.All -> file.removeSuffix(".png") + "-light.png" })
        if (!r.ok) return@withContext null
        BitmapFactory.decodeByteArray(r.body, 0, r.body.size)?.asImageBitmap()?.also { kept.put(key(module, light), it) }
    }
}

/** an instrument's picture in a list or a card (its ground until it is there) */
@Composable
fun RackPicture(module: String, modifier: Modifier = Modifier) {
    val l = look
    val light = if (l.dark) PictureLight.Dark else if (Faceplates.light) PictureLight.All else PictureLight.Page
    val image by produceState(RackPictures.now(module, light), module, light) { value = RackPictures.now(module, light) ?: RackPictures.image(module, light) }
    Canvas(modifier.aspectRatio(6f).clip(RoundedCornerShape(5.dp)).clearAndSetSemantics { }) {
        drawRect(if (light == PictureLight.Dark) l.screen else l.raise)
        image?.let { drawImage(it, dstSize = IntSize(size.width.toInt(), size.height.toInt()), filterQuality = FilterQuality.High) }
    }
}

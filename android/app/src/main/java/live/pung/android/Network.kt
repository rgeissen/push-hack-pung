// The network the device is on, said to Pung (src/netifs_apk.go): Android lets no app ask for its interfaces, and Pung
// needs its own address to be found by the player's other Pungs.
package live.pung.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import org.json.JSONArray
import org.json.JSONObject

object NetworkFacts {
    fun start(app: Context) {
        val cm = app.getSystemService(ConnectivityManager::class.java) ?: return
        runCatching {
            cm.registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
                override fun onLinkPropertiesChanged(n: Network, p: LinkProperties) = Pung.saysNetwork(say(p))
                override fun onLost(n: Network) = Pung.saysNetwork("{}")
            })
        }
    }

    fun say(p: LinkProperties): String = JSONObject()
        .put("addresses", JSONArray(p.linkAddresses.map { "${it.address.hostAddress?.substringBefore('%')}/${it.prefixLength}" }))
        .put("gateway", p.routes.firstOrNull { it.isDefaultRoute && it.gateway is java.net.Inet4Address }?.gateway?.hostAddress ?: "")
        .toString()
}

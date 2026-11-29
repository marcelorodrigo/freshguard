package app.freshguard.shell

import android.content.Context
import androidx.core.content.edit

/**
 * Remembers the server address across launches.
 *
 * Deliberately dumb: anything stored here already went through
 * [ServerAddress.parse], so this only has to remember a string.
 */
class ServerAddressStore(context: Context) {

    private val preferences =
        context.getSharedPreferences(FILE, Context.MODE_PRIVATE)

    fun load(): String? = preferences.getString(KEY, null)?.takeIf { it.isNotBlank() }

    fun save(url: String) {
        preferences.edit { putString(KEY, url) }
    }

    private companion object {
        const val FILE = "freshguard"
        const val KEY = "server_url"
    }
}

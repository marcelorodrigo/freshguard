package app.freshguard.shell

import android.webkit.CookieManager
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.TimeUnit

/**
 * The probe's one request, made the way the WebView would make it: no redirect
 * following, the WebView's cookies attached, and a deadline short enough that a
 * wrong address does not look like a hung app.
 *
 * Nothing here is clever: the classification lives in [ServerProbe], which is
 * pure and tested on the JVM.
 */
class HttpProbeTransport : ProbeTransport {

    override fun get(url: String): ProbeResponse {
        val connection = URL(url).openConnection() as HttpURLConnection
        try {
            connection.instanceFollowRedirects = false
            connection.connectTimeout = TIMEOUT_MS
            connection.readTimeout = TIMEOUT_MS
            connection.requestMethod = "GET"
            connection.setRequestProperty("Accept", "application/json")
            // A wall the user already passed answers with this cookie, so the
            // probe does not turn a signed-in session into a login wall.
            CookieManager.getInstance().getCookie(url)?.let {
                connection.setRequestProperty("Cookie", it)
            }

            val status = connection.responseCode
            val stream = if (status in 200..299) connection.inputStream else connection.errorStream
            val body = stream?.bufferedReader()?.use { it.readText() }.orEmpty()

            return ProbeResponse(
                status = status,
                location = connection.getHeaderField("Location"),
                body = body,
                contentType = connection.contentType.orEmpty(),
            )
        } finally {
            connection.disconnect()
        }
    }

    private companion object {
        /** Ten seconds for connect and again for the read, as the ticket asks. */
        val TIMEOUT_MS = TimeUnit.SECONDS.toMillis(10).toInt()
    }
}

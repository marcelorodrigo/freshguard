package app.freshguard.shell

import android.webkit.CookieManager
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.SocketTimeoutException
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
            val body = readBounded(stream)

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

    /**
     * Reads at most [MAX_BYTES] and gives up after [BUDGET_MS] in total.
     *
     * A read timeout only bounds the wait for the *next* bytes, so a server that
     * keeps dribbling would hold the shell's single worker forever. A health
     * answer is around 120 bytes; anything past the cap is not one, and the
     * classifier then reads it as "not a FreshGuard server".
     */
    private fun readBounded(stream: InputStream?): String {
        if (stream == null) return ""

        val body = ByteArrayOutputStream()
        val buffer = ByteArray(8192)
        val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(BUDGET_MS)

        stream.use { input ->
            while (body.size() < MAX_BYTES) {
                if (System.nanoTime() > deadline) {
                    throw SocketTimeoutException("probe read exceeded its budget")
                }
                val read = input.read(buffer, 0, minOf(buffer.size, MAX_BYTES - body.size()))
                if (read < 0) break
                body.write(buffer, 0, read)
            }
        }

        return body.toString("UTF-8")
    }

    private companion object {
        /** Ten seconds for connect and again for the read, as the ticket asks. */
        val TIMEOUT_MS = TimeUnit.SECONDS.toMillis(10).toInt()

        /** The whole read, however slowly the bytes arrive. */
        val BUDGET_MS = TimeUnit.SECONDS.toMillis(10)

        /** Far more than a health envelope, far less than a memory problem. */
        const val MAX_BYTES = 64 * 1024
    }
}

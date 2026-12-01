package app.freshguard.shell

import java.io.File
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL

/** The two HTTP reads the updater makes, seamed so tests never touch a network. */
fun interface UpdateTransport {
    /** Opens `url` for reading and throws [IOException] when it cannot. */
    fun open(url: String): InputStream
}

/**
 * Fetches the published manifest and the APK it names.
 *
 * The GitHub release page is not an API call: the manifest lives on a fixed tag
 * whose one file is replaced on every publish, so there is no token, no rate
 * limit and no `releases/latest` that a server release could shadow.
 */
class UpdateSource(
    private val manifestUrl: String,
    private val transport: UpdateTransport = HttpUpdateTransport(),
) {

    /** The manifest, or null when it is missing, unparsable or the request failed. */
    fun manifest(minuteKey: Long): UpdateManifest? = try {
        transport.open(cacheBusted(minuteKey)).use { stream ->
            UpdateManifest.parse(stream.bufferedReader().readText())
        }
    } catch (e: IOException) {
        null
    }

    /**
     * Downloads the APK to `target`, reporting whole percentages.
     *
     * Written to a `.part` sibling first: a cancelled download must never leave
     * a file the installer could pick up.
     */
    fun download(
        manifest: UpdateManifest,
        target: File,
        onProgress: (Int) -> Unit,
    ): File? {
        val partial = File(target.parentFile, target.name + ".part")
        return try {
            transport.open(manifest.url).use { stream ->
                partial.parentFile?.mkdirs()
                partial.outputStream().use { output ->
                    copy(stream, output, manifest.size, onProgress)
                }
            }
            if (!partial.renameTo(target)) {
                partial.delete()
                return null
            }
            target
        } catch (e: IOException) {
            partial.delete()
            null
        }
    }

    private fun copy(
        from: InputStream,
        to: java.io.OutputStream,
        expected: Long,
        onProgress: (Int) -> Unit,
    ) {
        val buffer = ByteArray(DEFAULT_BUFFER_SIZE)
        var written = 0L
        var reported = -1
        while (true) {
            val read = from.read(buffer)
            if (read < 0) break
            to.write(buffer, 0, read)
            written += read
            if (expected > 0) {
                val percent = ((written * 100) / expected).toInt().coerceIn(0, 100)
                if (percent != reported) {
                    reported = percent
                    onProgress(percent)
                }
            }
        }
        if (expected > 0 && written != expected) {
            throw IOException("short download: $written of $expected bytes")
        }
    }

    /** A per-minute key defeats a cache without asking for a fresh TCP connection. */
    private fun cacheBusted(minuteKey: Long): String {
        val separator = if (manifestUrl.contains('?')) '&' else '?'
        return "$manifestUrl${separator}t=$minuteKey"
    }
}

/**
 * The real transport: `HttpURLConnection`, redirects followed because a release
 * asset is served from another host, and `Cache-Control: no-cache` so an
 * intermediary never answers with last week's manifest.
 */
class HttpUpdateTransport : UpdateTransport {

    override fun open(url: String): InputStream {
        val connection = URL(url).openConnection() as HttpURLConnection
        connection.instanceFollowRedirects = true
        connection.connectTimeout = TIMEOUT_MS
        connection.readTimeout = TIMEOUT_MS
        connection.setRequestProperty("Cache-Control", "no-cache")
        connection.setRequestProperty("User-Agent", "FreshGuard-Android")

        if (connection.responseCode !in 200..299) {
            connection.disconnect()
            throw IOException("GET $url answered ${connection.responseCode}")
        }
        return connection.inputStream
    }

    private companion object {
        const val TIMEOUT_MS = 30_000
    }
}

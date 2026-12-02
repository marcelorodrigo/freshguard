package app.freshguard.shell

import java.net.URI
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * `WebOrigin.normalize` feeds `addWebMessageListener`, which throws on a rule it
 * cannot parse — so a wrong answer here is not a wrong origin, it is a dead
 * WebView.
 *
 * Examples alone did not catch that (`http://[fd00::1]/` used to normalise to
 * `http://[[fd00:`), so the table below is checked as a property: whatever the
 * shape, the result must parse as a URI whose scheme, host and port are the ones
 * asked for.
 */
class WebOriginTest {

    private data class Shape(
        val raw: String,
        val scheme: String,
        val host: String,
        val port: Int,
    )

    private val shapes = listOf(
        Shape("http://192.168.1.10:8080/", "http", "192.168.1.10", 8080),
        Shape("http://192.168.1.10:8080", "http", "192.168.1.10", 8080),
        Shape("https://stock.example.com/", "https", "stock.example.com", 443),
        Shape("https://stock.example.com:443/", "https", "stock.example.com", 443),
        Shape("https://stock.example.com:8443/freshguard/?q=1#top", "https", "stock.example.com", 8443),
        Shape("http://localhost:5174/", "http", "localhost", 5174),
        Shape("http://NAS.lan:8080/", "http", "nas.lan", 8080),
        Shape("http://[fd00::1]/", "http", "fd00::1", 80),
        Shape("http://[fd00::1]:80/", "http", "fd00::1", 80),
        Shape("https://[fd00::1]:443/", "https", "fd00::1", 443),
        Shape("http://[fd00::1]:8080/", "http", "fd00::1", 8080),
        Shape("https://[::1]:8443/deep/path", "https", "::1", 8443),
    )

    @Test
    fun `every shape round-trips through java net URI`() {
        for (shape in shapes) {
            val origin = WebOrigin.normalize(shape.raw)
            assertNotNull("${shape.raw} normalised to nothing", origin)
            if (origin == null) continue

            val uri = runCatching { URI(origin) }.getOrNull()
            assertNotNull("${shape.raw} -> $origin is not a URI", uri)
            if (uri == null) continue

            assertEquals("${shape.raw} scheme", shape.scheme, uri.scheme)
            // java.net.URI hands an IPv6 literal back with its brackets on.
            assertEquals("${shape.raw} host", shape.host, uri.host.removeSurrounding("[", "]"))
            assertEquals("${shape.raw} port", shape.port, effectivePort(uri))
            assertTrue("${shape.raw} kept a bracket in $origin", !origin.contains("[["))
            val afterScheme = origin.substringAfter("://")
            assertTrue("${shape.raw} kept a path in $origin", !afterScheme.contains('/'))
            assertEquals("${shape.raw} is not stable", origin, WebOrigin.normalize(origin))
        }
    }

    @Test
    fun `the default port is dropped and a real one is kept`() {
        assertEquals("https://stock.example.com", WebOrigin.normalize("https://stock.example.com:443/"))
        assertEquals("http://stock.example.com:8080", WebOrigin.normalize("http://stock.example.com:8080/"))
    }

    @Test
    fun `an unclosed bracket is not an origin`() {
        assertNull(WebOrigin.normalize("http://[fd00::1/"))
    }

    @Test
    fun `an unbracketed IPv6 literal is not an authority`() {
        assertNull(WebOrigin.normalize("http://fd00::1/"))
    }

    @Test
    fun `a port that is not a number is refused`() {
        assertNull(WebOrigin.normalize("https://stock.example.com:abc/"))
        assertNull(WebOrigin.normalize("https://stock.example.com:0/"))
    }

    @Test
    fun `a scheme other than http and https is refused`() {
        assertNull(WebOrigin.normalize("file:///etc/passwd"))
        assertNull(WebOrigin.normalize("javascript://alert(1)"))
    }

    @Test
    fun `nothing usable normalises to nothing`() {
        assertNull(WebOrigin.normalize(""))
        assertNull(WebOrigin.normalize("   "))
        assertNull(WebOrigin.normalize(null))
        assertNull(WebOrigin.normalize("stock.example.com"))
    }

    private fun effectivePort(uri: URI): Int = when {
        uri.port > 0 -> uri.port
        uri.scheme.equals("https", ignoreCase = true) -> 443
        else -> 80
    }
}

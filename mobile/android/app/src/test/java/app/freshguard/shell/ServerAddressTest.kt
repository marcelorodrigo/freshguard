package app.freshguard.shell

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerAddressTest {

    @Test
    fun `blank input is reported as empty`() {
        assertEquals(
            ServerAddress.Invalid(ServerAddress.Reason.EMPTY),
            ServerAddress.parse("   "),
        )
    }

    @Test
    fun `a bare LAN address is served over plain http`() {
        assertEquals(
            ServerAddress.Valid("http://192.168.1.10:8080/"),
            ServerAddress.parse("192.168.1.10:8080"),
        )
    }

    @Test
    fun `a single-label hostname is a LAN host`() {
        assertEquals(
            ServerAddress.Valid("http://freshguard/"),
            ServerAddress.parse("freshguard"),
        )
    }

    @Test
    fun `a public host whose name starts with fc is still served over https`() {
        assertEquals(
            ServerAddress.Valid("https://fcp.example.com/"),
            ServerAddress.parse("fcp.example.com"),
        )
    }

    @Test
    fun `a bare public host is served over https`() {
        assertEquals(
            ServerAddress.Valid("https://freshguard.example.com/"),
            ServerAddress.parse("freshguard.example.com"),
        )
    }

    @Test
    fun `an explicit address keeps its path and drops the query and fragment`() {
        assertEquals(
            ServerAddress.Valid("https://freshguard.example.com/freshguard/"),
            ServerAddress.parse("  HTTPS://FreshGuard.example.com/freshguard?next=/items#top  "),
        )
    }

    @Test
    fun `a transport other than http or https is rejected`() {
        assertEquals(
            ServerAddress.Invalid(ServerAddress.Reason.UNSUPPORTED_SCHEME),
            ServerAddress.parse("ftp://files.example.com"),
        )
    }

    @Test
    fun `an IPv6 loopback address keeps its brackets and plain http`() {
        assertEquals(
            ServerAddress.Valid("http://[::1]:8080/"),
            ServerAddress.parse("[::1]:8080"),
        )
    }

    @Test
    fun `an expanded IPv6 loopback address is still plain http`() {
        assertEquals(
            ServerAddress.Valid("http://[0:0:0:0:0:0:0:1]:8080/"),
            ServerAddress.parse("[0:0:0:0:0:0:0:1]:8080"),
        )
    }

    @Test
    fun `a private IPv4 range is plain http`() {
        listOf(
            "10.0.0.5" to "http://10.0.0.5/",
            "172.16.4.2" to "http://172.16.4.2/",
            "169.254.1.1" to "http://169.254.1.1/",
            "127.0.0.1" to "http://127.0.0.1/",
        ).forEach { (input, expected) ->
            assertEquals("input: $input", ServerAddress.Valid(expected), ServerAddress.parse(input))
        }
    }

    @Test
    fun `a public host whose name starts with private digits is served over https`() {
        assertEquals(
            ServerAddress.Valid("https://10.example.com/"),
            ServerAddress.parse("10.example.com"),
        )
    }

    @Test
    fun `an address without a usable host and port is malformed`() {
        listOf(
            "http://",
            "http:///freshguard",
            "http://10.0.0.5:abc",
            "10.0.0.5:0",
            "10.0.0.5:70000",
        ).forEach { input ->
            assertEquals(
                "input: $input",
                ServerAddress.Invalid(ServerAddress.Reason.MALFORMED),
                ServerAddress.parse(input),
            )
        }
    }
}

class ServerAddressLocalTest {

    private fun address(host: String, literal: Boolean = host.first().isDigit() || host.startsWith("[")) =
        if (literal) host else "https://$host/"

    @Test
    fun `a private literal is local without asking the resolver`() {
        var asked = false
        val resolve: (String) -> List<java.net.InetAddress> = { asked = true; emptyList() }

        assertTrue(ServerAddress.isLocal("http://192.168.1.10:8080/", resolve))
        assertTrue(ServerAddress.isLocal("http://10.0.0.5/", resolve))
        assertTrue(ServerAddress.isLocal("http://[fd00::1]:8080/", resolve))
        assertTrue(ServerAddress.isLocal("http://localhost:8080/", resolve))
        assertTrue(ServerAddress.isLocal("http://nas.local/", resolve))
        assertFalse("the resolver was not needed", asked)
    }

    @Test
    fun `a public hostname that resolves into the LAN is local`() {
        val lan = listOf(java.net.InetAddress.getByName("192.168.1.10"))

        assertTrue(ServerAddress.isLocal("https://stock.example.com/") { lan })
    }

    @Test
    fun `a public hostname that resolves outside is not local`() {
        val public = listOf(java.net.InetAddress.getByName("93.184.216.34"))

        assertFalse(ServerAddress.isLocal("https://stock.example.com/") { public })
    }

    @Test
    fun `a hostname that does not resolve is not local`() {
        assertFalse(ServerAddress.isLocal("https://nowhere.example/") { emptyList() })
    }

    @Test
    fun `the resolver sees the bare host`() {
        var seen = ""
        ServerAddress.isLocal("https://Stock.Example.com/freshguard/") { host ->
            seen = host
            emptyList()
        }

        assertEquals("stock.example.com", seen)
    }
}

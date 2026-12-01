package app.freshguard.shell

import java.io.IOException
import java.net.ConnectException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.security.cert.CertificateException
import javax.net.ssl.SSLHandshakeException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerProbeTest {

    private class FakeTransport(
        private val answer: (String) -> ProbeResponse,
    ) : ProbeTransport {
        val requested = mutableListOf<String>()

        override fun get(url: String): ProbeResponse {
            requested += url
            return answer(url)
        }
    }

    private fun probe(answer: (String) -> ProbeResponse): ServerProbe =
        ServerProbe(FakeTransport(answer))

    private fun healthBody(version: String = "0.1.0", setupRequired: Boolean = true): String =
        """{"status":"ok","version":"$version","setup_required":$setupRequired,"time":"2026-01-24T08:27:26Z"}"""

    @Test
    fun `an answering FreshGuard server is ok`() {
        val transport = FakeTransport {
            ProbeResponse(200, null, healthBody(), "application/json; charset=utf-8")
        }

        val result = ServerProbe(transport).probe("http://192.168.1.10:8080/")

        assertEquals(ProbeResult.Ok(version = "0.1.0", setupRequired = true), result)
        assertEquals(listOf("http://192.168.1.10:8080/api/v1/health"), transport.requested)
    }

    @Test
    fun `a server with accounts answers setup_required false`() {
        val result = probe { ProbeResponse(200, null, healthBody(setupRequired = false)) }
            .probe("https://stock.example.com/")

        assertEquals(ProbeResult.Ok(version = "0.1.0", setupRequired = false), result)
    }

    @Test
    fun `a server under a base path is probed inside it`() {
        val transport = FakeTransport { ProbeResponse(200, null, healthBody()) }

        ServerProbe(transport).probe("https://example.com/freshguard/")

        assertEquals(listOf("https://example.com/freshguard/api/v1/health"), transport.requested)
    }

    @Test
    fun `a 200 that is not the envelope is not FreshGuard`() {
        val result = probe { ProbeResponse(200, null, "<!doctype html><h1>hello</h1>", "text/html") }
            .probe("http://192.168.1.10:8080/")

        assertEquals(ProbeResult.NotFreshGuard, result)
    }

    @Test
    fun `a 200 with a foreign status field is not FreshGuard`() {
        val result = probe { ProbeResponse(200, null, """{"status":"degraded","version":"1"}""") }
            .probe("http://192.168.1.10:8080/")

        assertEquals(ProbeResult.NotFreshGuard, result)
    }

    @Test
    fun `a 200 without a version is not FreshGuard`() {
        val result = probe { ProbeResponse(200, null, """{"status":"ok","version":""}""") }
            .probe("http://192.168.1.10:8080/")

        assertEquals(ProbeResult.NotFreshGuard, result)
    }

    @Test
    fun `an unreachable host is a network failure`() {
        val result = probe { throw UnknownHostException("nas.lan") }
            .probe("http://nas.lan:8080/")

        assertEquals(ProbeResult.NoNetwork, result)
    }

    @Test
    fun `a refused connection is a network failure`() {
        val result = probe { throw ConnectException("ECONNREFUSED") }
            .probe("http://192.168.1.10:8080/")

        assertEquals(ProbeResult.NoNetwork, result)
    }

    @Test
    fun `a timeout is a network failure even when wrapped`() {
        val result = probe { throw IOException("read failed", SocketTimeoutException("timeout")) }
            .probe("http://192.168.1.10:8080/")

        assertEquals(ProbeResult.NoNetwork, result)
    }

    @Test
    fun `a bad certificate is untrusted and never bypassed`() {
        val result = probe { throw SSLHandshakeException("expired") }
            .probe("https://stock.example.com/")

        assertEquals(ProbeResult.Untrusted, result)
    }

    @Test
    fun `a certificate failure wrapped in a connect retry is untrusted`() {
        val wrapped = IOException("connect failed", CertificateException("untrusted chain"))

        assertEquals(ProbeResult.Untrusted, probe { throw wrapped }.probe("https://stock.example.com/"))
    }

    @Test
    fun `an html 401 is a login wall`() {
        val result = probe {
            ProbeResponse(401, null, "<html><body>Sign in</body></html>", "text/html")
        }.probe("https://stock.example.com/")

        assertEquals(ProbeResult.LoginWall, result)
    }

    @Test
    fun `a same-origin redirect to a form is a login wall`() {
        val result = probe { ProbeResponse(302, "/login", "") }
            .probe("https://stock.example.com/")

        assertEquals(ProbeResult.LoginWall, result)
    }

    @Test
    fun `a redirect off the origin is not FreshGuard`() {
        val result = probe { ProbeResponse(301, "https://elsewhere.example/x", "") }
            .probe("https://stock.example.com/")

        assertEquals(ProbeResult.NotFreshGuard, result)
    }

    @Test
    fun `a redirect with no location is not FreshGuard`() {
        val result = probe { ProbeResponse(302, null, "") }
            .probe("https://stock.example.com/")

        assertEquals(ProbeResult.NotFreshGuard, result)
    }

    @Test
    fun `a proxy rewriting the path is followed once`() {
        val transport = FakeTransport { url ->
            when (url) {
                "https://stock.example.com/api/v1/health" ->
                    ProbeResponse(307, "https://stock.example.com/freshguard/api/v1/health", "")
                else -> ProbeResponse(200, null, healthBody())
            }
        }

        val result = ServerProbe(transport).probe("https://stock.example.com/")

        assertEquals(ProbeResult.Ok(version = "0.1.0", setupRequired = true), result)
        assertEquals(
            listOf(
                "https://stock.example.com/api/v1/health",
                "https://stock.example.com/freshguard/api/v1/health",
            ),
            transport.requested,
        )
    }

    @Test
    fun `a redirect loop ends as a login wall instead of spinning`() {
        val result = probe { ProbeResponse(307, "/api/v1/health", "") }
            .probe("https://stock.example.com/")

        assertEquals(ProbeResult.LoginWall, result)
    }

    @Test
    fun `a 404 is not FreshGuard`() {
        val result = probe { ProbeResponse(404, null, """{"error":{"code":"not_found"}}""") }
            .probe("http://192.168.1.10:8080/")

        assertEquals(ProbeResult.NotFreshGuard, result)
    }

    @Test
    fun `a json 401 is not FreshGuard, because health never asks for a session`() {
        val result = probe {
            ProbeResponse(401, null, """{"error":{"code":"unauthorized"}}""", "application/json")
        }.probe("http://192.168.1.10:8080/")

        assertTrue(result == ProbeResult.NotFreshGuard)
    }
}

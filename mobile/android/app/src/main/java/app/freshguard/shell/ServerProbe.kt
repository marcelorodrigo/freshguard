package app.freshguard.shell

import java.io.IOException
import java.net.ConnectException
import java.net.NoRouteToHostException
import java.net.SocketTimeoutException
import java.net.URI
import java.net.UnknownHostException
import java.security.cert.CertificateException
import javax.net.ssl.SSLException
import org.json.JSONObject

/**
 * What a candidate server turned out to be.
 *
 * A wrong address, a server that is not FreshGuard, a certificate the phone
 * does not trust and a login wall all load as "a blank page" if the shell just
 * navigates to them, so the shell asks first and turns each answer into its own
 * screen.
 */
sealed interface ProbeResult {

    /** The address answers `GET /api/v1/health` with this app's envelope. */
    data class Ok(val version: String, val setupRequired: Boolean) : ProbeResult

    /** DNS, connect, or a timeout: the phone cannot reach that address. */
    data object NoNetwork : ProbeResult

    /** TLS failed: an expired, self-signed or otherwise untrusted certificate. */
    data object Untrusted : ProbeResult

    /** Something answered, and it is not a FreshGuard server. */
    data object NotFreshGuard : ProbeResult

    /** A session is required before the health endpoint will answer. */
    data object LoginWall : ProbeResult
}

/** One HTTP answer, reduced to the parts the probe reads. */
data class ProbeResponse(
    val status: Int,
    val location: String?,
    val body: String,
    val contentType: String = "",
)

/** The single network call the probe makes; a stub replaces it in tests. */
fun interface ProbeTransport {
    /** Throws [IOException] when the request fails; nothing else escapes. */
    fun get(url: String): ProbeResponse
}

/**
 * Decides whether an address is a FreshGuard server before the WebView loads it.
 *
 * The probe is deliberately one request: the shell is a host for someone else's
 * SPA, so anything it checks here is something the SPA would otherwise show as
 * a mystery.
 */
class ServerProbe(
    private val transport: ProbeTransport,
    private val healthPath: String = HEALTH_PATH,
) {

    fun probe(baseUrl: String): ProbeResult {
        val base = runCatching { URI(baseUrl) }.getOrNull() ?: return ProbeResult.NotFreshGuard
        return probe(healthUrl(baseUrl), base, hops = 0)
    }

    private fun healthUrl(baseUrl: String): String = baseUrl.trimEnd('/') + healthPath

    private fun probe(url: String, base: URI, hops: Int): ProbeResult {
        val response = try {
            transport.get(url)
        } catch (e: IOException) {
            return failureFor(e)
        }

        if (response.status in 300..399) return redirect(url, base, response.location, hops)

        return when {
            response.status == 200 -> ok(response.body)
            response.status == 401 || response.status == 403 ->
                if (isHTML(response)) ProbeResult.LoginWall else ProbeResult.NotFreshGuard
            else -> ProbeResult.NotFreshGuard
        }
    }

    /**
     * A redirect is never followed blindly: the shell has to know which of the
     * three shapes it got. A hop that still lands on a health path is followed
     * once — an http-to-https upgrade or a reverse proxy rewriting the prefix
     * is the same household server. A hop to another path on the same origin is
     * a wall in front of the app, and a hop off the origin is a stranger's site
     * or a captive portal.
     */
    private fun redirect(url: String, base: URI, location: String?, hops: Int): ProbeResult {
        val target = resolve(url, location) ?: return ProbeResult.NotFreshGuard
        if (!sameOrigin(base, target)) return ProbeResult.NotFreshGuard

        if (!target.path.orEmpty().endsWith(healthPath)) return ProbeResult.LoginWall
        if (hops >= MAX_HOPS) return ProbeResult.LoginWall

        return probe(target.toString(), base, hops + 1)
    }

    private fun ok(body: String): ProbeResult {
        val parsed = runCatching { JSONObject(body) }.getOrNull()
            ?: return ProbeResult.NotFreshGuard
        if (parsed.optString("status") != "ok") return ProbeResult.NotFreshGuard

        val version = parsed.optString("version")
        if (version.isBlank()) return ProbeResult.NotFreshGuard

        return ProbeResult.Ok(version = version, setupRequired = parsed.optBoolean("setup_required"))
    }

    /** A wall in front of the API answers HTML, not the JSON envelope. */
    private fun isHTML(response: ProbeResponse): Boolean {
        if (response.contentType.contains("html", ignoreCase = true)) return true
        return response.body.trimStart().startsWith("<")
    }

    /**
     * TLS failures can arrive wrapped in a connect retry, so the whole cause
     * chain is inspected before a certificate problem is called a network one.
     */
    private fun failureFor(failure: IOException): ProbeResult {
        var current: Throwable? = failure
        while (current != null) {
            when (current) {
                is SSLException, is CertificateException -> return ProbeResult.Untrusted
                // Named so the intent survives a refactor: these three are the
                // network shapes the shell shows a retry for.
                is UnknownHostException, is ConnectException, is SocketTimeoutException,
                is NoRouteToHostException,
                -> return ProbeResult.NoNetwork
            }
            current = current.cause
        }
        return ProbeResult.NoNetwork
    }

    private fun resolve(baseUrl: String, location: String?): URI? {
        if (location.isNullOrBlank()) return null
        return runCatching { URI(baseUrl).resolve(location.trim()) }.getOrNull()
    }

    private fun sameOrigin(left: URI, right: URI): Boolean {
        val leftPort = if (left.port > 0) left.port else defaultPort(left.scheme)
        val rightPort = if (right.port > 0) right.port else defaultPort(right.scheme)
        return left.scheme.equals(right.scheme, ignoreCase = true) &&
            left.host.equals(right.host, ignoreCase = true) &&
            leftPort == rightPort
    }

    private fun defaultPort(scheme: String?): Int =
        if (scheme.equals("https", ignoreCase = true)) 443 else 80

    private companion object {
        const val HEALTH_PATH = "/api/v1/health"

        /** One deliberate hop is enough for a path-rewriting proxy. */
        const val MAX_HOPS = 1
    }
}

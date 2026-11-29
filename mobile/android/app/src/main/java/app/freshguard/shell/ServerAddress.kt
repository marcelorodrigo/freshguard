package app.freshguard.shell

import java.net.URI
import java.net.URISyntaxException

/**
 * The address of the household's FreshGuard server.
 *
 * Parents get this wrong in predictable ways — no scheme, a trailing slash, a
 * copied browser URL with a query string — so the parsing and inferring lives
 * here, away from the activity, where it can be tested without an emulator.
 */
sealed interface ServerAddress {

    /** A base URL the WebView can load, always with a trailing slash. */
    data class Valid(val url: String) : ServerAddress

    data class Invalid(val reason: Reason) : ServerAddress

    enum class Reason {
        /** Nothing was typed. */
        EMPTY,

        /** Typed something, but it is not an address. */
        MALFORMED,

        /** Right shape, wrong transport: only http and https are served. */
        UNSUPPORTED_SCHEME,
    }

    companion object {
        private val SCHEME = Regex("^([a-zA-Z][a-zA-Z0-9+.\\-]*)://")

        private const val MAX_PORT = 65535

        fun parse(raw: String): ServerAddress {
            val trimmed = raw.trim()
            if (trimmed.isEmpty()) return Invalid(Reason.EMPTY)
            val explicit = SCHEME.find(trimmed)
            if (explicit == null) return normalize(inferredScheme(trimmed), trimmed)
            val scheme = explicit.groupValues[1].lowercase()
            if (scheme != "http" && scheme != "https") return Invalid(Reason.UNSUPPORTED_SCHEME)
            return normalize(scheme, trimmed.substring(explicit.range.last + 1))
        }

        /**
         * A household server is usually plain http on the LAN and https when it
         * is reachable from outside, so the scheme is inferred from the host
         * instead of forcing the user to remember which one they meant.
         */
        private fun inferredScheme(target: String): String =
            if (isPrivate(hostOf(target))) "http" else "https"

        private fun hostOf(target: String): String = try {
            bareHost(URI("http://$target").host.orEmpty())
        } catch (e: URISyntaxException) {
            ""
        }

        /** `URI` hands IPv6 hosts back wrapped in brackets; the rest does not want them. */
        private fun bareHost(host: String): String =
            host.removeSurrounding("[", "]").lowercase()

        private val PRIVATE_SUFFIXES = listOf(".lan", ".local", ".home", ".home.arpa", ".internal")

        private fun isPrivate(host: String): Boolean {
            val candidate = bareHost(host)
            if (candidate == "localhost" || candidate == "::1") return true
            // A single label cannot resolve outside the local network.
            if (!candidate.contains('.') && !candidate.contains(':')) return true
            if (PRIVATE_SUFFIXES.any { candidate.endsWith(it) }) return true
            if (candidate.contains(':')) {
                // IPv6 unique-local (fc00::/7) and link-local (fe80::/10) are LAN
                // only; the check is scoped to IPv6 so a host called fcp.example
                // is not mistaken for one.
                if (candidate.startsWith("fc") || candidate.startsWith("fd")) return true
                if (candidate.startsWith("fe80:")) return true
            }
            if (candidate.startsWith("127.") || candidate.startsWith("10.")) return true
            if (candidate.startsWith("192.168.") || candidate.startsWith("169.254.")) return true
            if (!candidate.startsWith("172.")) return false
            val second = candidate.substringAfter('.').substringBefore('.').toIntOrNull()
            return second != null && second in 16..31
        }

        private fun normalize(scheme: String, remainder: String): ServerAddress {
            val uri = try {
                URI("$scheme://$remainder")
            } catch (e: URISyntaxException) {
                return Invalid(Reason.MALFORMED)
            }
            val host = bareHost(uri.host ?: return Invalid(Reason.MALFORMED))
            if (uri.port == 0 || uri.port > MAX_PORT) return Invalid(Reason.MALFORMED)
            val authority = if (host.contains(':')) "[$host]" else host
            val port = if (uri.port > 0) ":${uri.port}" else ""
            return Valid("$scheme://$authority$port${basePath(uri.rawPath)}")
        }

        /** A base URL ends in a slash so relative links from the SPA resolve. */
        private fun basePath(rawPath: String?): String {
            val path = rawPath.orEmpty()
            if (path.isEmpty()) return "/"
            return if (path.endsWith("/")) path else "$path/"
        }
    }
}

package app.freshguard.shell

import java.net.InetAddress
import java.net.URI
import java.net.URISyntaxException
import java.net.UnknownHostException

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

        private val IPV6_LITERAL = Regex("^[0-9a-fA-F:.]+$")

        private val IPV4_LITERAL = Regex("^\\d{1,3}(\\.\\d{1,3}){3}$")

        /**
         * Loopback by value, so `::1`, `0:0:0:0:0:0:0:1` and `::ffff:127.0.0.1`
         * all agree. The literal guard keeps a hostname off the resolver.
         */
        private fun isLoopback(candidate: String): Boolean {
            if (candidate == "localhost") return true
            if (!candidate.contains(':') || !IPV6_LITERAL.matches(candidate)) return false
            return try {
                InetAddress.getByName(candidate).isLoopbackAddress
            } catch (e: UnknownHostException) {
                false
            }
        }

        /** The four octets of an IPv4 literal, or null when it is not one. */
        private fun ipv4Octets(candidate: String): List<Int>? {
            if (!IPV4_LITERAL.matches(candidate)) return null
            val octets = candidate.split('.').map { it.toIntOrNull() ?: return null }
            return if (octets.all { it in 0..255 }) octets else null
        }

        private fun isPrivate(host: String): Boolean {
            val candidate = bareHost(host)
            if (isLoopback(candidate)) return true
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
            // Only a real dotted-quad can be in a private range: 10.example.com
            // is a public host that merely starts with the same digits.
            val octets = ipv4Octets(candidate) ?: return false
            return when {
                octets[0] == 127 -> true
                octets[0] == 10 -> true
                octets[0] == 192 && octets[1] == 168 -> true
                octets[0] == 169 && octets[1] == 254 -> true
                octets[0] == 172 && octets[1] in 16..31 -> true
                else -> false
            }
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

        /**
         * Whether a parsed address points inside the local network — the case
         * Android 17 wants `ACCESS_LOCAL_NETWORK` for before it will route it.
         *
         * The permission follows the address the packet goes to, not the
         * spelling of the host, so `https://stock.example.com` that resolves to
         * `192.168.1.10` counts. Literals and LAN suffixes answer without the
         * resolver; anything else is looked up. Unknown hosts answer false: the
         * probe reports the failure, and a grant would not have helped.
         */
        fun isLocal(
            url: String,
            resolve: (String) -> List<InetAddress> = ::lookup,
        ): Boolean {
            val host = hostNameOf(url) ?: return false
            if (isPrivate(host)) return true
            return resolve(host).any {
                it.isLoopbackAddress || it.isSiteLocalAddress || it.isLinkLocalAddress
            }
        }

        /** Host of a parsed base URL, without brackets and lowercased. */
        private fun hostNameOf(url: String): String? = try {
            URI(url).host?.let { bareHost(it) }
        } catch (e: URISyntaxException) {
            null
        }

        private fun lookup(host: String): List<InetAddress> = try {
            InetAddress.getAllByName(host).toList()
        } catch (e: UnknownHostException) {
            emptyList()
        }

        /** A base URL ends in a slash so relative links from the SPA resolve. */
        private fun basePath(rawPath: String?): String {
            val path = rawPath.orEmpty()
            if (path.isEmpty()) return "/"
            return if (path.endsWith("/")) path else "$path/"
        }
    }
}

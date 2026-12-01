package app.freshguard.shell

import org.json.JSONArray
import org.json.JSONObject

/**
 * One capability the page may call.
 *
 * A capability validates its own arguments and answers the value the page
 * receives. Answering is a callback because a capability may have to wait for
 * the user: a notification permission prompt cannot be answered synchronously.
 * Refusing a call is a [BridgeError] with a rule token, never prose — the SPA
 * localizes, the shell stays locale-free apart from its own screens.
 */
fun interface BridgeCapability {
    fun call(args: Any?, answer: (String) -> Unit)
}

/** A call the bridge refuses, identified by a token the page can switch on. */
class BridgeError(val code: String) : RuntimeException(code)

/**
 * The wire contract between the server's SPA and the shell.
 *
 * Inbound `{id, method, args}`; outbound `{id, result}` or `{id, error}`. A
 * fire-and-forget call carries no `id` and is never answered, but a call with an
 * `id` always is — a promise must not stay pending.
 *
 * This class is deliberately free of `android.webkit` so the contract can be
 * tested on the JVM against the fixtures the web test writes.
 */
class ShellBridge(
    private val appVersion: String,
    private val capabilities: Map<String, BridgeCapability> = emptyMap(),
    private val origin: String? = null,
) {

    /** Capability names in a stable order, so two builds cannot shuffle `has()`. */
    val capabilityNames: List<String> = capabilities.keys.sorted()

    /** The object the document-start script freezes onto `window`. */
    fun shellObject(): JSONObject = JSONObject()
        .put("bridge", BRIDGE_VERSION)
        .put("app", appVersion)
        .put("platform", PLATFORM)
        .put("capabilities", JSONArray(capabilityNames))

    /**
     * Handles one message and answers it through [answer], which runs zero
     * times when there is nothing to answer (a foreign origin, a sub-frame,
     * malformed JSON) or once, later, when a capability waits for the user.
     *
     * The origin and frame are re-checked here even though the platform-side
     * listener filters them too: the listener is a convenience, this is the rule.
     */
    fun handle(
        sourceOrigin: String,
        isMainFrame: Boolean,
        message: String,
        answer: (String) -> Unit,
    ) {
        if (!isMainFrame) return
        if (origin != null && !WebOrigin.same(sourceOrigin, origin)) return

        val parsed = runCatching { JSONObject(message) }.getOrNull() ?: return
        val id = parsed.opt("id") as? String
        val method = parsed.opt("method") as? String

        if (method.isNullOrBlank()) {
            error(id, "invalid_message", answer)
            return
        }

        val capability = capabilities[method]
        if (capability == null) {
            error(id, "unknown_method", answer)
            return
        }

        try {
            capability.call(parsed.opt("args")) { value -> succeed(id, value, answer) }
        } catch (e: BridgeError) {
            error(id, e.code, answer)
        } catch (e: RuntimeException) {
            error(id, "failed", answer)
        }
    }

    private fun succeed(id: String?, result: String, answer: (String) -> Unit) {
        if (id == null) return
        answer(JSONObject().put("id", id).put("result", result).toString())
    }

    private fun error(id: String?, code: String, answer: (String) -> Unit) {
        if (id == null) return
        answer(JSONObject().put("id", id).put("error", code).toString())
    }

    companion object {
        /** The envelope generation the SPA knows how to speak. */
        const val BRIDGE_VERSION = 1

        const val PLATFORM = "android"

        /** The name the listener injects and the page posts into. */
        const val NATIVE_OBJECT = "freshguardNative"
    }
}

/**
 * Origin comparison for the bridge: scheme, host and port, with the default port
 * spelled out so `https://host` and `https://host:443` are one origin.
 */
internal object WebOrigin {

    /** Reduces a server base URL — path, query, trailing slash and all — to its origin. */
    fun normalize(raw: String?): String? {
        val trimmed = raw?.trim().orEmpty()
        if (trimmed.isEmpty()) return null

        val scheme = trimmed.substringBefore("://", "").lowercase()
        if (scheme.isEmpty()) return null
        if (scheme != "http" && scheme != "https") return null

        val remainder = trimmed.substringAfter("://")
        val authority = remainder.substringBefore('/').substringBefore('?').substringBefore('#')
        if (authority.isEmpty()) return null

        // A bracketed IPv6 literal carries colons of its own, so the host ends at
        // `]` and only what follows it may be a port.
        val bracketed = authority.startsWith("[")
        val closing = authority.indexOf(']')
        val host: String
        val portText: String

        if (bracketed) {
            if (closing < 0) return null
            host = authority.substring(1, closing).lowercase()
            portText = authority.substring(closing + 1).removePrefix(":")
        } else {
            // Unbracketed, a second colon means an IPv6 literal, which no
            // authority may carry: `http://fd00::1/` is not a URL.
            if (authority.count { it == ':' } > 1) return null
            host = authority.substringBeforeLast(':', authority).lowercase()
            portText = authority.substringAfterLast(':', "")
        }

        if (host.isEmpty()) return null

        val port = if (portText.isEmpty()) defaultPort(scheme) else portText.toIntOrNull() ?: return null
        if (port <= 0) return null

        val literal = if (host.contains(':')) "[$host]" else host
        return if (port == defaultPort(scheme)) {
            "$scheme://$literal"
        } else {
            "$scheme://$literal:$port"
        }
    }

    fun same(left: String?, right: String?): Boolean {
        val one = normalize(left) ?: return false
        val other = normalize(right) ?: return false
        return one == other
    }

    fun defaultPort(scheme: String): Int = if (scheme == "https") 443 else 80
}

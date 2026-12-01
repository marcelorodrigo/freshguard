package app.freshguard.shell

import android.webkit.WebView
import androidx.webkit.JavaScriptReplyProxy
import androidx.webkit.ScriptHandler
import androidx.webkit.WebMessageCompat
import androidx.webkit.WebViewCompat
import androidx.annotation.RequiresFeature
import androidx.webkit.WebViewFeature

/**
 * Installs `window.freshguardShell` on one WebView, for one origin.
 *
 * Only the saved server's own origin is allowed: the SPA authenticates with a
 * `SameSite=Lax` cookie and an origin check on every write, so a page on any
 * other origin has no session to spend and nothing to gain from the bridge.
 * A login-wall hop or an SSO redirect therefore lands on a page with no bridge,
 * which is exactly how the browser sees this app.
 *
 * When the WebView is too old for either half of the contract, nothing is
 * installed and the app behaves like the plain web app it already is.
 */
class ShellWebViewInstaller(private val log: (String) -> Unit = {}) {

    private var script: ScriptHandler? = null

    /** Returns true when the page will see the bridge. */
    fun install(webView: WebView, baseUrl: String, bridge: ShellBridge): Boolean {
        val origin = WebOrigin.normalize(baseUrl) ?: return false
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) {
            log("bridge: WEB_MESSAGE_LISTENER unsupported")
            return false
        }
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            log("bridge: DOCUMENT_START_SCRIPT unsupported")
            return false
        }

        val rules = setOf(origin)

        listen(webView, rules, bridge)
        script = startScript(webView, rules, bridge)
        return true
    }

    @RequiresFeature(
        name = WebViewFeature.WEB_MESSAGE_LISTENER,
        enforcement = "androidx.webkit.WebViewFeature#isFeatureSupported",
    )
    private fun listen(webView: WebView, rules: Set<String>, bridge: ShellBridge) {
        WebViewCompat.addWebMessageListener(
            webView,
            ShellBridge.NATIVE_OBJECT,
            rules,
            object : WebViewCompat.WebMessageListener {
                override fun onPostMessage(
                    view: WebView,
                    message: WebMessageCompat,
                    sourceOrigin: android.net.Uri,
                    isMainFrame: Boolean,
                    replyProxy: JavaScriptReplyProxy,
                ) {
                    val data = message.data ?: return
                    bridge.handle(sourceOrigin.toString(), isMainFrame, data) { reply ->
                        post(replyProxy, reply)
                    }
                }
            },
        )
    }

    @RequiresFeature(
        name = WebViewFeature.WEB_MESSAGE_LISTENER,
        enforcement = "androidx.webkit.WebViewFeature#isFeatureSupported",
    )
    private fun post(reply: JavaScriptReplyProxy, message: String) {
        reply.postMessage(message)
    }

    @RequiresFeature(
        name = WebViewFeature.DOCUMENT_START_SCRIPT,
        enforcement = "androidx.webkit.WebViewFeature#isFeatureSupported",
    )
    private fun startScript(
        webView: WebView,
        rules: Set<String>,
        bridge: ShellBridge,
    ): ScriptHandler = WebViewCompat.addDocumentStartJavaScript(
        webView,
        BridgeScript.build(bridge.shellObject()),
        rules,
    )

    /** Removes the document-start script; the listener dies with the WebView. */
    fun remove() {
        script?.remove()
        script = null
    }
}

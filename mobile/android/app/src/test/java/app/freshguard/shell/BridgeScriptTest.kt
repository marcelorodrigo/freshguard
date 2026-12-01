package app.freshguard.shell

import org.json.JSONObject
import org.junit.Assert.assertTrue
import org.junit.Test

class BridgeScriptTest {

    private fun script(): String = BridgeScript.build(
        JSONObject()
            .put("bridge", 1)
            .put("app", "1.2.3")
            .put("platform", "android")
            .put("capabilities", listOf("notifications")),
    )

    @Test
    fun `the script freezes a shell with the injected values`() {
        val js = script()

        assertTrue(js.contains("\"app\":\"1.2.3\""))
        assertTrue(js.contains("\"platform\":\"android\""))
        assertTrue(js.contains("\"bridge\":1"))
        assertTrue(js.contains("[\"notifications\"]"))
        assertTrue(js.contains("Object.freeze(shell)"))
        assertTrue(js.contains("Object.defineProperty(window, 'freshguardShell'"))
    }

    @Test
    fun `the script never overwrites an existing shell`() {
        assertTrue(script().contains("if (window.freshguardShell) { return; }"))
    }

    @Test
    fun `the script resolves and rejects from the native reply`() {
        val js = script()

        assertTrue(js.contains("waiter.resolve(payload.result)"))
        assertTrue(js.contains("waiter.reject(new Error(payload.error))"))
    }

    @Test
    fun `the script posts the envelope with an id and a method`() {
        val js = script()

        assertTrue(js.contains("message = { id: id, method: String(method) }"))
        assertTrue(js.contains("channel.postMessage(JSON.stringify(message))"))
    }

    @Test
    fun `the script attaches lazily so a late listener does not fail the first call`() {
        val js = script()

        assertTrue(js.contains("function attach()"))
        assertTrue(js.contains("document.addEventListener('DOMContentLoaded', attach)"))
    }
}

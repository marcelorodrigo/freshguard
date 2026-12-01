package app.freshguard.shell

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ShellBridgeTest {

    private fun replies(bridge: ShellBridge, origin: String, frame: Boolean, message: String): List<String> {
        val answered = mutableListOf<String>()
        bridge.handle(origin, frame, message) { answered += it }
        return answered
    }

    @Test
    fun `every wire fixture answers what the web test says it must`() {
        val fixture = ShellFixtures.load()
        val bridge = ShellBridge(
            appVersion = fixture.shell.getString("app"),
            origin = fixture.origin,
        )

        for (item in fixture.cases) {
            val answered = replies(bridge, fixture.origin, frame = true, message = item.message)
            val expected = item.reply

            when {
                expected == null -> assertEquals("${item.name}: replies", emptyList<String>(), answered)
                else -> {
                    assertEquals("${item.name}: one reply", 1, answered.size)
                    assertEquals(
                        "${item.name}: reply",
                        canonical(JSONObject(expected)),
                        canonical(JSONObject(answered.single())),
                    )
                }
            }
        }
    }

    @Test
    fun `the shell object carries the fixture's bridge, app, platform and capabilities`() {
        val fixture = ShellFixtures.load()
        val shell = ShellBridge(appVersion = fixture.shell.getString("app")).shellObject()

        assertEquals(fixture.shell.getInt("bridge"), shell.getInt("bridge"))
        assertEquals(fixture.shell.getString("app"), shell.getString("app"))
        assertEquals(fixture.shell.getString("platform"), shell.getString("platform"))
        assertEquals(
            fixture.shell.getJSONArray("capabilities").toList(),
            shell.getJSONArray("capabilities").toList(),
        )
    }

    @Test
    fun `a message from another origin is ignored`() {
        val bridge = ShellBridge(appVersion = "1.0", origin = "https://stock.example.com")

        assertEquals(
            emptyList<String>(),
            replies(bridge, "https://evil.example", true, """{"id":"a1","method":"nope"}"""),
        )
    }

    @Test
    fun `a message from a sub-frame is ignored`() {
        val bridge = ShellBridge(appVersion = "1.0", origin = "https://stock.example.com")

        assertEquals(
            emptyList<String>(),
            replies(bridge, "https://stock.example.com", false, """{"id":"a1","method":"nope"}"""),
        )
    }

    @Test
    fun `the same origin is compared by scheme host and port`() {
        val bridge = ShellBridge(appVersion = "1.0", origin = "https://stock.example.com/")

        val answered = replies(bridge, "https://STOCK.example.com", true, """{"id":"a1","method":"nope"}""")

        assertEquals("unknown_method", JSONObject(answered.single()).getString("error"))
    }

    @Test
    fun `a capability answers and a refusal carries its own token`() {
        val bridge = ShellBridge(
            appVersion = "1.0",
            capabilities = mapOf(
                "echo" to BridgeCapability { args, answer -> answer("echo:$args") },
                "refuse" to BridgeCapability { _, _ -> throw BridgeError("denied") },
                "explode" to BridgeCapability { _, _ -> throw IllegalStateException("boom") },
            ),
        )

        fun call(method: String): JSONObject {
            val answered = replies(
                bridge,
                "https://stock.example.com",
                true,
                """{"id":"c1","method":"$method","args":"x"}""",
            )
            return JSONObject(answered.single())
        }

        assertEquals("echo:x", call("echo").getString("result"))
        assertEquals("denied", call("refuse").getString("error"))
        assertEquals("failed", call("explode").getString("error"))
    }

    @Test
    fun `a slow capability answers after it is done, exactly once`() {
        var later: ((String) -> Unit)? = null
        val bridge = ShellBridge(
            appVersion = "1.0",
            capabilities = mapOf("slow" to BridgeCapability { _, answer -> later = answer }),
        )
        val answered = mutableListOf<String>()

        bridge.handle("https://stock.example.com", true, """{"id":"s1","method":"slow"}""") { answered += it }
        assertEquals("nothing while the capability waits", emptyList<String>(), answered)

        later?.invoke("granted")

        val reply = JSONObject(answered.single())
        assertEquals("s1", reply.getString("id"))
        assertEquals("granted", reply.getString("result"))
    }

    @Test
    fun `a fire-and-forget call is executed but never answered`() {
        var called: Any? = null
        val bridge = ShellBridge(
            appVersion = "1.0",
            capabilities = mapOf("notify" to BridgeCapability { args, answer -> called = args; answer("ok") }),
        )

        val answered = replies(
            bridge,
            "https://stock.example.com",
            true,
            """{"method":"notify","args":{"day":"2026-02-01"}}""",
        )

        assertEquals(emptyList<String>(), answered)
        assertEquals("""{"day":"2026-02-01"}""", called.toString())
    }

    @Test
    fun `capabilities are listed in a stable order`() {
        val bridge = ShellBridge(
            appVersion = "1.0",
            capabilities = mapOf(
                "notifications" to BridgeCapability { _, answer -> answer("granted") },
                "camera" to BridgeCapability { _, answer -> answer("granted") },
            ),
        )

        assertEquals(listOf("camera", "notifications"), bridge.capabilityNames)
        assertEquals(
            JSONArray(listOf("camera", "notifications")).toString(),
            bridge.shellObject().getJSONArray("capabilities").toString(),
        )
    }
}

private fun JSONArray.toList(): List<String> = (0 until length()).map { getString(it) }

/** Key order is not part of the contract, so neither side's serializer is. */
private fun canonical(value: Any?): String = when (value) {
    is JSONObject -> value.keys().asSequence().sorted().joinToString(",", "{", "}") { key ->
        "${JSONObject.quote(key)}:${canonical(value.get(key))}"
    }
    is JSONArray -> (0 until value.length()).joinToString(",", "[", "]") { canonical(value.get(it)) }
    is String -> JSONObject.quote(value)
    else -> value.toString()
}

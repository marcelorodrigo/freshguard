package app.freshguard.shell

import org.json.JSONObject

/**
 * Reads the fixtures `web/src/shell.test.ts` writes, so neither side authors its
 * own idea of the envelope.
 */
object ShellFixtures {

    data class Case(val name: String, val message: String, val reply: String?)

    data class Fixture(
        val shell: JSONObject,
        val origin: String,
        val cases: List<Case>,
    )

    fun load(resource: String = "shell/bridge.json"): Fixture {
        val stream = ShellFixtures::class.java.classLoader!!.getResourceAsStream(resource)
            ?: error(
                "missing fixture $resource — regenerate it with " +
                    "`cd web && UPDATE_SHELL_FIXTURES=1 pnpm vitest run src/shell.test.ts`",
            )

        val document = JSONObject(stream.bufferedReader().use { it.readText() })
        val cases = document.getJSONArray("cases")

        return Fixture(
            shell = document.getJSONObject("shell"),
            origin = document.getString("origin"),
            cases = (0 until cases.length()).map { index ->
                val item = cases.getJSONObject(index)
                Case(
                    name = item.getString("name"),
                    message = item.getString("message"),
                    reply = if (item.isNull("reply")) null else item.getString("reply"),
                )
            },
        )
    }
}

package app.freshguard.shell

import android.content.Context
import androidx.core.content.edit
import org.json.JSONArray
import org.json.JSONObject

/**
 * Remembers the last schedule and the alarms it produced.
 *
 * The alarms have to survive a reboot, and a reboot loses everything the SPA
 * computed, so the schedule is kept as JSON rather than re-derived: after
 * `BOOT_COMPLETED` the shell re-arms exactly what was handed to it.
 */
class ReminderStore(context: Context) : ScheduleStore {

    private val preferences = context.getSharedPreferences(FILE, Context.MODE_PRIVATE)

    override fun schedule(): NotificationSchedule =
        NotificationSchedule.parse(preferences.getString(KEY_SCHEDULE, null))

    override fun identities(): List<String> {
        val raw = preferences.getString(KEY_IDENTITIES, null) ?: return emptyList()
        val array = runCatching { JSONArray(raw) }.getOrNull() ?: return emptyList()
        return (0 until array.length()).mapNotNull { array.optString(it).takeIf(String::isNotBlank) }
    }

    override fun save(schedule: NotificationSchedule, identities: List<String>) {
        preferences.edit {
            putString(KEY_SCHEDULE, serialize(schedule))
            putString(KEY_IDENTITIES, JSONArray(identities).toString())
        }
    }

    private fun serialize(schedule: NotificationSchedule): String {
        val days = JSONArray()
        for (day in schedule.days) {
            val entries = JSONArray()
            for (entry in day.entries) {
                entries.put(
                    JSONObject()
                        .put("item", entry.item)
                        .put("location", entry.location)
                        .put("quantity", entry.quantity),
                )
            }
            days.put(JSONObject().put("date", day.date.toString()).put("entries", entries))
        }
        return JSONObject().put("days", days).toString()
    }

    private companion object {
        const val FILE = "freshguard_reminders"
        const val KEY_SCHEDULE = "schedule"
        const val KEY_IDENTITIES = "identities"
    }
}

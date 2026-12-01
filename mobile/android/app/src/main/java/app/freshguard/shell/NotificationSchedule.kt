package app.freshguard.shell

import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime
import org.json.JSONObject

/** One batch in a day's digest, as the SPA names it. */
data class ReminderEntry(val item: String, val location: String, val quantity: Int)

/** One day's digest. A day with no entries is a day with nothing to say. */
data class ReminderDay(val date: LocalDate, val entries: List<ReminderEntry>)

/**
 * The schedule the SPA hands over: one digest per day, for the days it found
 * expiries in.
 *
 * Parsing is tolerant on purpose. The schedule is a convenience, not a
 * credential: an unknown field, a missing quantity or an unreadable date drops
 * that row instead of failing the whole handover, because a phone that refuses
 * to remind at all is worse than one that reminds about six of seven batches.
 */
class NotificationSchedule(val days: List<ReminderDay>) {

    val isEmpty: Boolean get() = days.none { it.entries.isNotEmpty() }

    /** Entries for [date], or none. */
    fun entriesOn(date: LocalDate): List<ReminderEntry> =
        days.firstOrNull { it.date == date }?.entries.orEmpty()

    companion object {

        val EMPTY = NotificationSchedule(emptyList())

        /** Accepts the bridge's `args` object or the same JSON as text. */
        fun parse(raw: Any?): NotificationSchedule {
            val document = when (raw) {
                is JSONObject -> raw
                is String -> runCatching { JSONObject(raw) }.getOrNull()
                else -> null
            } ?: return EMPTY

            val array = document.optJSONArray("days") ?: return EMPTY

            val days = (0 until array.length()).mapNotNull { index ->
                val day = array.optJSONObject(index) ?: return@mapNotNull null
                val date = runCatching { LocalDate.parse(day.optString("date")) }.getOrNull()
                    ?: return@mapNotNull null

                val rows = day.optJSONArray("entries") ?: return@mapNotNull null
                val entries = (0 until rows.length()).mapNotNull { row ->
                    val entry = rows.optJSONObject(row) ?: return@mapNotNull null
                    val item = entry.optString("item").trim()
                    val location = entry.optString("location").trim()
                    if (item.isEmpty() || location.isEmpty()) return@mapNotNull null
                    ReminderEntry(item, location, entry.optInt("quantity", 1).coerceAtLeast(1))
                }

                ReminderDay(date, entries)
            }

            return NotificationSchedule(days)
        }
    }
}

/** One alarm to set: when, and what its digest says. */
data class PlannedAlarm(
    val date: LocalDate,
    val triggerAtMillis: Long,
    val entries: List<ReminderEntry>,
) {
    /** A stable identity, so re-arming replaces instead of duplicating. */
    val identity: String get() = "$SCHEME$date"

    companion object {
        private const val SCHEME = "freshguard://reminder/"

        /** The day an alarm identity names, or null when it is not one of ours. */
        fun dateOf(identity: String): LocalDate? {
            if (!identity.startsWith(SCHEME)) return null
            return runCatching { LocalDate.parse(identity.removePrefix(SCHEME)) }.getOrNull()
        }
    }
}

/**
 * Turns a schedule into alarms: one per day, at 09:00 local, for days that have
 * something to say and have not already passed.
 *
 * Inexact by design — the digest is about food, not about seconds — so no
 * exact-alarm permission is asked for and nothing detours through settings.
 */
object ReminderPlanner {

    /** The hour the digest arrives, local time. */
    const val HOUR = 9

    fun plan(
        schedule: NotificationSchedule,
        now: ZonedDateTime,
        zone: ZoneId = now.zone,
    ): List<PlannedAlarm> = schedule.days
        .filter { it.entries.isNotEmpty() }
        .mapNotNull { day ->
            val at = day.date.atTime(HOUR, 0).atZone(zone)
            if (!at.isAfter(now)) return@mapNotNull null
            PlannedAlarm(day.date, at.toInstant().toEpochMilli(), day.entries)
        }
        .sortedBy { it.triggerAtMillis }
}

/**
 * Replaces the phone's alarms wholesale: nothing is merged and nothing is
 * diffed, so a day that no longer has expiring stock stops reminding.
 */
class ReminderScheduler(
    private val alarms: AlarmBackend,
    private val clock: () -> ZonedDateTime,
    private val zone: ZoneId = ZoneId.systemDefault(),
) {

    /** Cancels [previous], plans [schedule], and returns the identities now set. */
    fun replace(schedule: NotificationSchedule, previous: List<String>): List<String> {
        previous.forEach(alarms::cancel)

        val plan = ReminderPlanner.plan(schedule, clock(), zone)
        plan.forEach { alarms.set(it.identity, it.triggerAtMillis) }
        return plan.map { it.identity }
    }
}

/** Where the last schedule and its alarms live; [ReminderStore] is the phone's copy. */
interface ScheduleStore {
    fun schedule(): NotificationSchedule
    fun identities(): List<String>
    fun save(schedule: NotificationSchedule, identities: List<String>)
}

/** The two `AlarmManager` operations the scheduler needs, seamed for tests. */
interface AlarmBackend {
    fun set(identity: String, triggerAtMillis: Long)
    fun cancel(identity: String)
}

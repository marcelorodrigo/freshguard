package app.freshguard.shell

import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

private class RecordingAlarms : AlarmBackend {
    val set = mutableListOf<Pair<String, Long>>()
    val cancelled = mutableListOf<String>()

    override fun set(identity: String, triggerAtMillis: Long) {
        set += identity to triggerAtMillis
    }

    override fun cancel(identity: String) {
        cancelled += identity
    }
}

private class MemoryStore(
    var schedule: NotificationSchedule = NotificationSchedule.EMPTY,
    var identities: List<String> = emptyList(),
) : ScheduleStore {
    var saves = 0

    override fun schedule(): NotificationSchedule = schedule
    override fun identities(): List<String> = identities

    override fun save(schedule: NotificationSchedule, identities: List<String>) {
        this.schedule = schedule
        this.identities = identities
        saves++
    }
}

private class FixedPermission(private var granted: Boolean) : NotificationPermission {
    var requests = 0

    override fun granted(): Boolean = granted

    override fun request(answer: (Boolean) -> Unit) {
        requests++
        answer(granted)
    }
}

class ReminderSchedulerTest {

    private val now: ZonedDateTime =
        ZonedDateTime.of(2026, 1, 24, 8, 0, 0, 0, ZoneId.of("UTC"))

    private fun scheduleFor(vararg dates: String): NotificationSchedule = NotificationSchedule.parse(
        dates.joinToString(",", """{"days":[""", "]}") { date ->
            """{"date":"$date","entries":[{"item":"Milk","location":"Fridge","quantity":1}]}"""
        },
    )

    @Test
    fun `replacing cancels what was set and sets the new plan`() {
        val alarms = RecordingAlarms()
        val scheduler = ReminderScheduler(alarms, { now }, now.zone)

        val identities = scheduler.replace(
            scheduleFor("2026-01-25", "2026-01-26"),
            previous = listOf("freshguard://reminder/2026-01-23"),
        )

        assertEquals(listOf("freshguard://reminder/2026-01-23"), alarms.cancelled)
        assertEquals(
            listOf("freshguard://reminder/2026-01-25", "freshguard://reminder/2026-01-26"),
            identities,
        )
        assertEquals(identities, alarms.set.map { it.first })
    }

    @Test
    fun `a new schedule never merges with the old one`() {
        val alarms = RecordingAlarms()
        val scheduler = ReminderScheduler(alarms, { now }, now.zone)

        scheduler.replace(scheduleFor("2026-01-25"), previous = listOf("freshguard://reminder/2026-01-25"))
        scheduler.replace(NotificationSchedule.EMPTY, previous = listOf("freshguard://reminder/2026-01-25"))

        assertEquals(emptyList<Pair<String, Long>>(), alarms.set.takeLast(0))
        assertEquals(2, alarms.cancelled.size)
        assertEquals(0, alarms.set.count { it.first == "freshguard://reminder/2026-01-25" && it.second == 0L })
    }
}

class ReminderCenterTest {

    private val now: ZonedDateTime =
        ZonedDateTime.of(2026, 1, 24, 8, 0, 0, 0, ZoneId.of("UTC"))

    private fun center(store: MemoryStore, alarms: RecordingAlarms) = ReminderCenter(
        store = store,
        scheduler = ReminderScheduler(alarms, { now }, now.zone),
        postDigest = { _, _ -> },
    )

    private fun schedule(vararg dates: String): NotificationSchedule = NotificationSchedule.parse(
        dates.joinToString(",", """{"days":[""", "]}") { date ->
            """{"date":"$date","entries":[{"item":"Milk","location":"Fridge","quantity":1}]}"""
        },
    )

    @Test
    fun `the schedule and the alarms it produced are stored together`() {
        val store = MemoryStore()
        val alarms = RecordingAlarms()

        center(store, alarms).replace(schedule("2026-01-25", "2026-01-26"))

        assertEquals(1, store.saves)
        assertEquals(
            listOf("freshguard://reminder/2026-01-25", "freshguard://reminder/2026-01-26"),
            store.identities,
        )
        assertEquals(2, alarms.set.size)
    }

    @Test
    fun `re-arming rebuilds the same alarms from the stored schedule`() {
        val store = MemoryStore(
            schedule = schedule("2026-01-25"),
            identities = listOf("freshguard://reminder/2026-01-25"),
        )
        val alarms = RecordingAlarms()

        center(store, alarms).rearm()

        assertEquals(listOf("freshguard://reminder/2026-01-25"), alarms.cancelled)
        assertEquals(listOf("freshguard://reminder/2026-01-25"), alarms.set.map { it.first })
    }

    @Test
    fun `an empty schedule cancels everything and sets nothing`() {
        val store = MemoryStore(identities = listOf("freshguard://reminder/2026-01-25"))
        val alarms = RecordingAlarms()

        center(store, alarms).rearm()

        assertEquals(1, alarms.cancelled.size)
        assertEquals(emptyList<Pair<String, Long>>(), alarms.set)
        assertTrue(store.identities.isEmpty())
    }
}

class NotificationsCapabilityTest {

    private val now: ZonedDateTime =
        ZonedDateTime.of(2026, 1, 24, 8, 0, 0, 0, ZoneId.of("UTC"))

    private fun capability(
        store: MemoryStore,
        alarms: RecordingAlarms,
        permission: FixedPermission,
    ): NotificationsCapability = NotificationsCapability(
        center = ReminderCenter(
            store = store,
            scheduler = ReminderScheduler(alarms, { now }, now.zone),
            postDigest = { _, _ -> },
        ),
        store = store,
        permission = permission,
    )

    private val payload = """{"days":[{"date":"2026-01-25",
        "entries":[{"item":"Milk","location":"Fridge","quantity":2}]}]}"""

    private fun answerFrom(capability: NotificationsCapability, args: Any?): String {
        var answer = ""
        capability.call(args) { answer = it }
        return answer
    }

    @Test
    fun `a granted permission schedules and answers granted`() {
        val store = MemoryStore()
        val alarms = RecordingAlarms()
        val permission = FixedPermission(granted = true)

        val answer = answerFrom(capability(store, alarms, permission), payload)

        assertEquals("granted", answer)
        assertEquals(0, permission.requests)
        assertEquals(1, alarms.set.size)
        assertEquals(1, store.saves)
    }

    @Test
    fun `a denied permission answers denied and schedules nothing`() {
        val store = MemoryStore()
        val alarms = RecordingAlarms()
        val permission = FixedPermission(granted = false)

        val answer = answerFrom(capability(store, alarms, permission), payload)

        assertEquals("denied", answer)
        assertEquals(1, permission.requests)
        assertEquals(0, alarms.set.size)
    }

    @Test
    fun `an empty schedule never asks for the permission`() {
        val store = MemoryStore()
        val alarms = RecordingAlarms()
        val permission = FixedPermission(granted = false)

        val answer = answerFrom(
            capability(store, alarms, permission),
            """{"days":[{"date":"2026-01-25","entries":[]}]}""",
        )

        assertEquals("denied", answer)
        assertEquals(0, permission.requests)
        assertEquals(0, alarms.set.size)
    }

    @Test
    fun `the args may be the same schedule as text`() {
        val alarms = RecordingAlarms()

        val answer = answerFrom(capability(MemoryStore(), alarms, FixedPermission(true)), payload)

        assertEquals("granted", answer)
        assertEquals(1, alarms.set.size)
    }

    @Test
    fun `a garbage payload clears the alarms instead of throwing`() {
        val store = MemoryStore(identities = listOf("freshguard://reminder/2026-01-25"))
        val alarms = RecordingAlarms()

        val answer = answerFrom(capability(store, alarms, FixedPermission(true)), "not json")

        assertEquals("granted", answer)
        assertEquals(1, alarms.cancelled.size)
        assertFalse(alarms.set.isNotEmpty())
        assertEquals(LocalDate.parse("2026-01-25"), PlannedAlarm.dateOf("freshguard://reminder/2026-01-25"))
    }
}

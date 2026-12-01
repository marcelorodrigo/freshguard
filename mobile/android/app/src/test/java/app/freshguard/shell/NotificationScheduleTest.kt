package app.freshguard.shell

import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class NotificationScheduleTest {

    private fun schedule(days: String): NotificationSchedule =
        NotificationSchedule.parse("""{"days":[$days]}""")

    private val fixedNow: ZonedDateTime =
        ZonedDateTime.of(2026, 1, 24, 8, 0, 0, 0, ZoneId.of("America/Sao_Paulo"))

    @Test
    fun `a schedule is parsed into days and entries`() {
        val parsed = schedule(
            """{"date":"2026-01-25","entries":[{"item":"Whole milk","location":"Fridge","quantity":2}]}""",
        )

        assertEquals(1, parsed.days.size)
        val day = parsed.days.single()
        assertEquals(LocalDate.parse("2026-01-25"), day.date)
        assertEquals(ReminderEntry("Whole milk", "Fridge", 2), day.entries.single())
    }

    @Test
    fun `an unreadable schedule is empty rather than fatal`() {
        assertEquals(0, NotificationSchedule.parse("not json").days.size)
        assertEquals(0, NotificationSchedule.parse("""{"nope":[]}""").days.size)
        assertEquals(0, NotificationSchedule.parse(null).days.size)
        assertEquals(0, NotificationSchedule.parse(42).days.size)
    }

    @Test
    fun `unknown fields are ignored`() {
        val parsed = schedule(
            """{"date":"2026-01-25","new":"field",
                "entries":[{"item":"Milk","location":"Fridge","quantity":1,"tags":["x"]}]}""",
        )

        assertEquals("Milk", parsed.days.single().entries.single().item)
    }

    @Test
    fun `a row without an item or a location is dropped`() {
        val parsed = schedule(
            """{"date":"2026-01-25","entries":[
                {"item":"Milk","location":"Fridge"},
                {"item":"","location":"Fridge"},
                {"item":"Bread","location":"  "},
                {"location":"Fridge"}]}""",
        )

        assertEquals(1, parsed.days.single().entries.size)
    }

    @Test
    fun `a day with a broken date is dropped`() {
        val parsed = schedule(
            """{"date":"25/01/2026","entries":[{"item":"Milk","location":"Fridge"}]}""",
        )

        assertTrue(parsed.isEmpty)
    }

    @Test
    fun `a missing quantity reads as one`() {
        val parsed = schedule(
            """{"date":"2026-01-25","entries":[{"item":"Milk","location":"Fridge"}]}""",
        )

        assertEquals(1, parsed.days.single().entries.single().quantity)
    }

    @Test
    fun `an empty schedule schedules no alarms at all`() {
        val empty = schedule("""{"date":"2026-01-25","entries":[]}""")

        assertTrue(empty.isEmpty)
        assertEquals(emptyList<PlannedAlarm>(), ReminderPlanner.plan(empty, fixedNow))
    }

    @Test
    fun `seven days of empty data means zero alarms`() {
        val days = (25..31).joinToString(",") { day ->
            """{"date":"2026-01-$day","entries":[]}"""
        }

        assertEquals(emptyList<PlannedAlarm>(), ReminderPlanner.plan(schedule(days), fixedNow))
    }

    @Test
    fun `each day with stock gets one digest at nine local time`() {
        val plan = ReminderPlanner.plan(
            schedule(
                """{"date":"2026-01-25","entries":[{"item":"Milk","location":"Fridge"}]},""" +
                    """{"date":"2026-01-26","entries":[{"item":"Bread","location":"Pantry"}]}""",
            ),
            fixedNow,
        )

        assertEquals(2, plan.size)
        val first = plan.first()
        assertEquals(LocalDate.parse("2026-01-25"), first.date)
        assertEquals(
            ZonedDateTime.of(2026, 1, 25, 9, 0, 0, 0, fixedNow.zone).toInstant().toEpochMilli(),
            first.triggerAtMillis,
        )
        assertEquals("freshguard://reminder/2026-01-25", first.identity)
    }

    @Test
    fun `a day whose nine o'clock has passed is not scheduled again`() {
        val afternoon = fixedNow.withHour(15)

        val plan = ReminderPlanner.plan(
            schedule("""{"date":"2026-01-24","entries":[{"item":"Milk","location":"Fridge"}]}"""),
            afternoon,
        )

        assertEquals(emptyList<PlannedAlarm>(), plan)
    }

    @Test
    fun `days in the past are dropped`() {
        val plan = ReminderPlanner.plan(
            schedule("""{"date":"2026-01-20","entries":[{"item":"Milk","location":"Fridge"}]}"""),
            fixedNow,
        )

        assertEquals(emptyList<PlannedAlarm>(), plan)
    }

    @Test
    fun `an identity names its day and nothing else`() {
        assertEquals(
            LocalDate.parse("2026-02-01"),
            PlannedAlarm.dateOf("freshguard://reminder/2026-02-01"),
        )
        assertNull(PlannedAlarm.dateOf("freshguard://reminder/not-a-date"))
        assertNull(PlannedAlarm.dateOf("https://example.com"))
    }
}

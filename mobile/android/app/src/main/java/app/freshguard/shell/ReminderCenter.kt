package app.freshguard.shell

import android.app.AlarmManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.core.net.toUri
import java.time.LocalDate
import java.time.ZonedDateTime

/**
 * Puts the plan on `AlarmManager`.
 *
 * `setAndAllowWhileIdle` is inexact on purpose: the digest may arrive up to an
 * hour late, and in exchange the app asks for no exact-alarm permission and
 * sends nobody through a settings screen. A reminder about yogurt does not need
 * second precision.
 */
class AlarmManagerBackend(context: Context) : AlarmBackend {

    private val app = context.applicationContext
    private val alarms = app.getSystemService(AlarmManager::class.java)

    override fun set(identity: String, triggerAtMillis: Long) {
        val pending = pendingIntent(identity, PendingIntent.FLAG_UPDATE_CURRENT) ?: return
        alarms.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, triggerAtMillis, pending)
    }

    override fun cancel(identity: String) {
        val pending = pendingIntent(identity, PendingIntent.FLAG_NO_CREATE) ?: return
        alarms.cancel(pending)
        pending.cancel()
    }

    private fun pendingIntent(identity: String, extraFlags: Int): PendingIntent? {
        val broadcast = Intent(app, ReminderReceiver::class.java)
            .setAction(ReminderReceiver.ACTION_REMINDER)
            // The Uri is what makes two days two alarms instead of one.
            .setData(identity.toUri())

        val flags = PendingIntent.FLAG_IMMUTABLE or extraFlags
        return PendingIntent.getBroadcast(app, 0, broadcast, flags)
    }
}

/**
 * Owns the three moving parts of a reminder: the stored schedule, the alarms and
 * the notification that fires.
 *
 * One place, because "the SPA handed over a new schedule" and "the phone
 * rebooted" must produce the same alarms.
 */
class ReminderCenter(
    private val store: ScheduleStore,
    private val scheduler: ReminderScheduler,
    private val postDigest: (LocalDate, List<ReminderEntry>) -> Unit,
) {

    /** Replaces the schedule wholesale and returns the alarms now set. */
    fun replace(schedule: NotificationSchedule): List<String> {
        val identities = scheduler.replace(schedule, store.identities())
        store.save(schedule, identities)
        return identities
    }

    /**
     * Rebuilds the alarms from the stored schedule: after a reboot, after the
     * app is replaced, and whenever the app resumes (which is how a permission
     * change, which cannot be observed directly, is picked up).
     */
    fun rearm(): List<String> = replace(store.schedule())

    /** Posts the digest for a day from the stored schedule; the alarm carries no payload. */
    fun postStored(date: LocalDate) = postDigest(date, store.schedule().entriesOn(date))

    /** Forgets every alarm, which is what a denied permission or an empty schedule means. */
    fun clear(): List<String> = replace(NotificationSchedule.EMPTY)

    companion object {
        fun forContext(context: Context, clock: () -> ZonedDateTime = { ZonedDateTime.now() }): ReminderCenter =
            ReminderCenter(
                store = ReminderStore(context),
                scheduler = ReminderScheduler(AlarmManagerBackend(context), clock),
                postDigest = ReminderNotifications(context.applicationContext)::post,
            )
    }
}

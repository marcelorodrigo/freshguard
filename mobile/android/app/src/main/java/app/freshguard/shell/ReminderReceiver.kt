package app.freshguard.shell

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * Fires one digest, then forgets it: the schedule says what today's line is, so
 * the alarm needs no payload beyond its own day.
 */
class ReminderReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        val identity = intent.dataString ?: return
        val date = PlannedAlarm.dateOf(identity) ?: return

        val center = ReminderCenter.forContext(context)
        center.post(date, ReminderStore(context).schedule().entriesOn(date))
    }

    companion object {
        const val ACTION_REMINDER = "app.freshguard.shell.REMINDER"
    }
}

/**
 * Puts the alarms back after the phone forgets them.
 *
 * Nothing survives a reboot, and a package replace clears the alarms the old
 * install set, so both events re-arm from the schedule the SPA last handed over.
 */
class BootReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        val event = intent.action ?: return
        if (event != Intent.ACTION_BOOT_COMPLETED && event != Intent.ACTION_MY_PACKAGE_REPLACED) return

        ReminderCenter.forContext(context).rearm()
    }
}

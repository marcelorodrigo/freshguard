package app.freshguard.shell

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.pm.PackageManager
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.net.toUri
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

/**
 * The digest itself: one notification per day, listing the batches that expire
 * that day with their location.
 *
 * Tapping it opens the items list sorted by earliest expiration, which the SPA
 * already supports as a URL.
 */
class ReminderNotifications(private val context: Context) {

    fun post(date: LocalDate, entries: List<ReminderEntry>) {
        if (entries.isEmpty()) return

        ensureChannel()

        val title = context.getString(
            R.string.notification_digest_title,
            date.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM)),
        )

        val style = NotificationCompat.InboxStyle()
        entries.take(MAX_LINES).forEach { entry ->
            style.addLine("${entry.item} ×${entry.quantity} — ${entry.location}")
        }
        if (entries.size > MAX_LINES) {
            style.setSummaryText(
                context.resources.getQuantityString(
                    R.plurals.notification_digest_more,
                    entries.size - MAX_LINES,
                    entries.size - MAX_LINES,
                ),
            )
        }

        val notification = NotificationCompat.Builder(context, CHANNEL)
            .setSmallIcon(android.R.drawable.ic_dialog_info)
            .setContentTitle(title)
            .setStyle(style)
            .setAutoCancel(true)
            .setContentIntent(openItems())
            .setCategory(NotificationCompat.CATEGORY_REMINDER)
            .build()

        // Posting without POST_NOTIFICATIONS throws from API 33, and a user who
        // switched the app's notifications off expects nothing either.
        if (notificationsGated() &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            return
        }

        val manager = NotificationManagerCompat.from(context)
        if (!manager.areNotificationsEnabled()) return
        manager.notify(date.toEpochDay().toInt(), notification)
    }

    private fun ensureChannel() {
        val manager = context.getSystemService(NotificationManager::class.java)
        if (manager.getNotificationChannel(CHANNEL) != null) return

        manager.createNotificationChannel(
            NotificationChannel(
                CHANNEL,
                context.getString(R.string.notification_channel_name),
                NotificationManager.IMPORTANCE_DEFAULT,
            ).apply {
                description = context.getString(R.string.notification_channel_description)
            },
        )
    }

    private fun openItems(): PendingIntent {
        val intent = Intent(context, MainActivity::class.java)
            .setData("freshguard://open/$ITEMS_PATH".toUri())
            .putExtra(MainActivity.EXTRA_PATH, ITEMS_PATH)
            .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)

        return PendingIntent.getActivity(context, REQUEST_CODE, intent, PendingIntent.FLAG_IMMUTABLE)
    }

    private companion object {
        const val CHANNEL = "expiring"
        const val MAX_LINES = 5
        const val REQUEST_CODE = 4711

        /** The list the SPA sorts by expiry; the shell only has to open it. */
        const val ITEMS_PATH = "items?sort=earliest_expiration&dir=asc"
    }
}

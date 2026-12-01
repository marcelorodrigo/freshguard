package app.freshguard.shell

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.content.ContextCompat

/**
 * Whether this Android version gatekeeps notifications, and whether it has
 * granted ours. One place, because three callers ask the same question.
 */
internal object NotificationAccess {

    /** API 33 gatekeeps `POST_NOTIFICATIONS`; everything older grants it at install. */
    fun gated(): Boolean = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU

    fun granted(context: Context): Boolean {
        if (!gated()) return true
        return ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) ==
            PackageManager.PERMISSION_GRANTED
    }
}

/**
 * Asks for `POST_NOTIFICATIONS` lazily: only inside the first non-empty
 * schedule, and only on the Android versions that gate it.
 *
 * The answer reaches the caller, so the SPA can say "notifications are off for
 * this app" instead of quietly doing nothing.
 */
interface NotificationPermission {
    fun granted(): Boolean
    fun request(answer: (Boolean) -> Unit)
}

/**
 * The `notifications` capability.
 *
 * The schedule is replaced wholesale on every call — never merged, never
 * diffed — so a batch that was eaten yesterday stops being reminded today.
 */
class NotificationsCapability(
    private val center: ReminderCenter,
    private val permission: NotificationPermission,
) : BridgeCapability {

    override fun call(args: Any?, answer: (String) -> Unit) {
        val schedule = NotificationSchedule.parse(args)

        if (permission.granted()) {
            center.replace(schedule)
            answer(GRANTED)
            return
        }

        // Nothing to remind about is not a reason to ask for anything.
        if (schedule.isEmpty) {
            center.clear()
            answer(DENIED)
            return
        }

        permission.request { granted ->
            if (granted) {
                center.replace(schedule)
                answer(GRANTED)
            } else {
                answer(DENIED)
            }
        }
    }

    companion object {
        const val NAME = "notifications"

        const val GRANTED = "granted"
        const val DENIED = "denied"
    }
}

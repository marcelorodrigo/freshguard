package app.freshguard.shell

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
    private val store: ScheduleStore,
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
            store.save(NotificationSchedule.EMPTY, emptyList())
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

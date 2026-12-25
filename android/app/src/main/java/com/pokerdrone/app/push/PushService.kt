package com.pokerdrone.app.push

import android.Manifest
import android.app.PendingIntent
import android.content.Intent
import android.content.pm.PackageManager
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import com.pokerdrone.app.MainActivity
import com.pokerdrone.app.R
import kotlinx.coroutines.runBlocking
import kotlin.random.Random

/** Receives FCM pushes and raises local notifications for findings/approvals. */
class PushService : FirebaseMessagingService() {

    override fun onNewToken(token: String) {
        // Re-register whenever the token rotates.
        runBlocking { PushManager.registerWithBackend(applicationContext, token) }
    }

    override fun onMessageReceived(message: RemoteMessage) {
        PushManager.ensureChannel(applicationContext)

        val title = message.notification?.title ?: message.data["title"] ?: "PokerDrone"
        val body = message.notification?.body ?: message.data["body"] ?: "New activity"

        if (ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS)
            != PackageManager.PERMISSION_GRANTED
        ) return

        val intent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
            message.data["task_id"]?.let { putExtra("task_id", it) }
        }
        val pending = PendingIntent.getActivity(
            this, 0, intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val notif = NotificationCompat.Builder(this, PushManager.CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(body))
            .setAutoCancel(true)
            .setContentIntent(pending)
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .build()

        NotificationManagerCompat.from(this).notify(Random.nextInt(), notif)
    }
}

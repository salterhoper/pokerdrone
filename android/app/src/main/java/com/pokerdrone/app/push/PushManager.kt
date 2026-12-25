package com.pokerdrone.app.push

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.util.Log
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.messaging.FirebaseMessaging
import com.pokerdrone.app.data.ApiClient
import com.pokerdrone.app.data.PushConfig
import com.pokerdrone.app.data.TokenStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

/**
 * PushManager wires Firebase Cloud Messaging without the google-services plugin:
 * the default FirebaseApp is initialised from options the operator enters in
 * Settings, then the registration token is sent to the backend. If push is not
 * configured every call is a safe no-op and the app still works over SSE.
 */
object PushManager {
    const val CHANNEL_ID = "pokerdrone_alerts"
    private const val TAG = "PushManager"

    /** Creates the notification channel used for findings/approval alerts. */
    fun ensureChannel(context: Context) {
        val mgr = context.getSystemService(NotificationManager::class.java) ?: return
        val channel = NotificationChannel(
            CHANNEL_ID, "PokerDrone alerts", NotificationManager.IMPORTANCE_HIGH
        ).apply { description = "Findings and approval requests from your engagements" }
        mgr.createNotificationChannel(channel)
    }

    /** Initialises the default FirebaseApp from the supplied options. Returns true
     *  if a default app is available afterwards. Safe to call repeatedly. */
    fun initFirebase(context: Context, cfg: PushConfig): Boolean {
        if (!cfg.isComplete) return false
        if (FirebaseApp.getApps(context).isNotEmpty()) return true
        return try {
            val opts = FirebaseOptions.Builder()
                .setApplicationId(cfg.appId)
                .setApiKey(cfg.apiKey)
                .setProjectId(cfg.projectId)
                .setGcmSenderId(cfg.senderId)
                .build()
            FirebaseApp.initializeApp(context, opts)
            true
        } catch (e: Exception) {
            Log.w(TAG, "Firebase init failed: ${e.message}")
            false
        }
    }

    /** Fetches the current FCM token and registers it with the backend. */
    fun registerToken(context: Context, scope: CoroutineScope) {
        if (FirebaseApp.getApps(context).isEmpty()) return
        FirebaseMessaging.getInstance().token.addOnCompleteListener { task ->
            if (!task.isSuccessful) {
                Log.w(TAG, "fetch token failed: ${task.exception?.message}")
                return@addOnCompleteListener
            }
            val token = task.result ?: return@addOnCompleteListener
            scope.launch(Dispatchers.IO) { registerWithBackend(context, token) }
        }
    }

    /** Builds a one-off ApiClient from persisted state and registers [token]. */
    suspend fun registerWithBackend(context: Context, token: String) {
        val store = TokenStore(context)
        val base = store.serverUrl.first()
        val jwt = store.token.first()
        if (base.isEmpty() || jwt.isEmpty()) return
        val api = ApiClient().apply { baseUrl = base; this.token = jwt }
        runCatching { api.registerDevice(token) }
            .onFailure { Log.w(TAG, "register device failed: ${it.message}") }
    }
}

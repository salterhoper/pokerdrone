package com.pokerdrone.app

import android.app.Application
import com.pokerdrone.app.data.TokenStore
import com.pokerdrone.app.push.PushManager
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking

/** Application entry point: sets up the notification channel and, if the operator
 *  has configured Firebase options, initialises FCM at launch. */
class PokerDroneApp : Application() {
    override fun onCreate() {
        super.onCreate()
        PushManager.ensureChannel(this)
        runCatching {
            val cfg = runBlocking { TokenStore(this@PokerDroneApp).pushConfig.first() }
            PushManager.initFirebase(this, cfg)
        }
    }
}

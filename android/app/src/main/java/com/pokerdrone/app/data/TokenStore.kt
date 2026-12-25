package com.pokerdrone.app.data

import android.content.Context
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map

private val Context.dataStore by preferencesDataStore(name = "pocket_prefs")

/** Persists the backend URL, auth token, username, and push config across launches. */
class TokenStore(private val context: Context) {
    private val keyServer = stringPreferencesKey("server_url")
    private val keyToken = stringPreferencesKey("token")
    private val keyUser = stringPreferencesKey("username")

    private val keyPushProject = stringPreferencesKey("push_project")
    private val keyPushApp = stringPreferencesKey("push_app")
    private val keyPushApiKey = stringPreferencesKey("push_apikey")
    private val keyPushSender = stringPreferencesKey("push_sender")

    private val keyTorEnabled = booleanPreferencesKey("tor_enabled")
    private val keyTorHost = stringPreferencesKey("tor_host")
    private val keyTorPort = intPreferencesKey("tor_port")

    val serverUrl: Flow<String> = context.dataStore.data.map { it[keyServer] ?: "" }
    val token: Flow<String> = context.dataStore.data.map { it[keyToken] ?: "" }
    val username: Flow<String> = context.dataStore.data.map { it[keyUser] ?: "" }

    val pushConfig: Flow<PushConfig> = context.dataStore.data.map {
        PushConfig(
            projectId = it[keyPushProject] ?: "",
            appId = it[keyPushApp] ?: "",
            apiKey = it[keyPushApiKey] ?: "",
            senderId = it[keyPushSender] ?: "",
        )
    }

    suspend fun setServer(url: String) {
        context.dataStore.edit { it[keyServer] = url.trim().trimEnd('/') }
    }

    suspend fun setAuth(token: String, username: String) {
        context.dataStore.edit {
            it[keyToken] = token
            it[keyUser] = username
        }
    }

    val torConfig: Flow<TorConfig> = context.dataStore.data.map {
        TorConfig(
            enabled = it[keyTorEnabled] ?: true,
            host = it[keyTorHost] ?: "127.0.0.1",
            port = it[keyTorPort] ?: 9050,
        )
    }

    suspend fun setTorConfig(c: TorConfig) {
        context.dataStore.edit {
            it[keyTorEnabled] = c.enabled
            it[keyTorHost] = c.host.trim().ifEmpty { "127.0.0.1" }
            it[keyTorPort] = c.port
        }
    }

    suspend fun setPushConfig(c: PushConfig) {
        context.dataStore.edit {
            it[keyPushProject] = c.projectId.trim()
            it[keyPushApp] = c.appId.trim()
            it[keyPushApiKey] = c.apiKey.trim()
            it[keyPushSender] = c.senderId.trim()
        }
    }

    suspend fun clearAuth() {
        context.dataStore.edit {
            it.remove(keyToken)
            it.remove(keyUser)
        }
    }
}

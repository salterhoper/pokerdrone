package com.pocketautopilot.app.vm

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.pocketautopilot.app.data.ApiClient
import com.pocketautopilot.app.data.AgentsSettings
import com.pocketautopilot.app.data.CreateTaskRequest
import com.pocketautopilot.app.data.LLMSettings
import com.pocketautopilot.app.data.ScopeRule
import com.pocketautopilot.app.data.Task
import com.pocketautopilot.app.data.TokenStore
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

/** Top-level app state: connection, auth, task list, and settings. */
class AppViewModel(app: Application) : AndroidViewModel(app) {
    val api = ApiClient()
    private val store = TokenStore(app)

    val serverUrl = MutableStateFlow("")
    val authed = MutableStateFlow(false)
    val username = MutableStateFlow("")
    val setupComplete = MutableStateFlow<Boolean?>(null) // null until health checked
    val loading = MutableStateFlow(false)
    val error = MutableStateFlow<String?>(null)
    val ready = MutableStateFlow(false) // restored persisted state yet?

    val tasks = MutableStateFlow<List<Task>>(emptyList())

    init {
        viewModelScope.launch {
            val url = store.serverUrl.first()
            val tok = store.token.first()
            val user = store.username.first()
            if (url.isNotEmpty()) {
                serverUrl.value = url
                api.baseUrl = url
            }
            if (tok.isNotEmpty()) {
                api.token = tok
                username.value = user
                authed.value = true
            }
            ready.value = true
        }
    }

    private suspend fun <T> guard(block: suspend () -> T): T? = try {
        error.value = null
        loading.value = true
        block()
    } catch (e: Exception) {
        error.value = e.message ?: "error"
        null
    } finally {
        loading.value = false
    }

    fun connect(url: String, onDone: (Boolean) -> Unit) {
        viewModelScope.launch {
            val clean = url.trim().trimEnd('/')
            api.baseUrl = clean
            val h = guard { api.health() }
            if (h != null) {
                store.setServer(clean)
                serverUrl.value = clean
                setupComplete.value = h.setupComplete
                onDone(true)
            } else onDone(false)
        }
    }

    fun login(user: String, pass: String, onDone: (Boolean) -> Unit) {
        viewModelScope.launch {
            val r = guard { api.login(user, pass) } ?: return@launch onDone(false)
            api.token = r.token
            store.setAuth(r.token, r.username)
            username.value = r.username
            authed.value = true
            onDone(true)
        }
    }

    fun setup(user: String, pass: String, onDone: (Boolean) -> Unit) {
        viewModelScope.launch {
            val r = guard { api.setup(user, pass) } ?: return@launch onDone(false)
            api.token = r.token
            store.setAuth(r.token, r.username)
            username.value = r.username
            authed.value = true
            onDone(true)
        }
    }

    fun logout() {
        viewModelScope.launch {
            store.clearAuth()
            api.token = ""
            authed.value = false
            tasks.value = emptyList()
        }
    }

    fun refreshTasks() {
        viewModelScope.launch { guard { api.listTasks() }?.let { tasks.value = it } }
    }

    fun createTask(goal: String, scope: List<ScopeRule>, onDone: (Task?) -> Unit) {
        viewModelScope.launch {
            val t = guard { api.createTask(CreateTaskRequest(goal = goal, authorized = true, scope = scope)) }
            if (t != null) refreshTasks()
            onDone(t)
        }
    }

    // Settings
    val llm = MutableStateFlow(LLMSettings())
    val agents = MutableStateFlow(AgentsSettings())

    fun loadSettings() {
        viewModelScope.launch {
            guard { api.getLLM() }?.let { llm.value = it }
            guard { api.getAgents() }?.let { agents.value = it }
        }
    }

    fun saveLLM(s: LLMSettings, onDone: () -> Unit) {
        viewModelScope.launch { guard { api.setLLM(s) }?.let { llm.value = it }; onDone() }
    }

    fun saveAgents(workers: Int, onDone: () -> Unit) {
        viewModelScope.launch { guard { api.setAgents(workers) }?.let { agents.value = it }; onDone() }
    }
}

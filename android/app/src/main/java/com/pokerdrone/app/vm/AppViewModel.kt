package com.pokerdrone.app.vm

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.pokerdrone.app.data.Agent
import com.pokerdrone.app.data.ApiClient
import com.pokerdrone.app.data.AgentsSettings
import com.pokerdrone.app.data.CreateTaskRequest
import com.pokerdrone.app.data.LLMSettings
import com.pokerdrone.app.data.McpServer
import com.pokerdrone.app.data.PushConfig
import com.pokerdrone.app.data.ScopeRule
import com.pokerdrone.app.data.Skill
import com.pokerdrone.app.data.Task
import com.pokerdrone.app.data.TaskSettings
import com.pokerdrone.app.data.TokenStore
import com.pokerdrone.app.data.TorConfig
import com.pokerdrone.app.push.PushManager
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

    val tor = MutableStateFlow(TorConfig())

    init {
        viewModelScope.launch {
            // Apply Tor routing before any network call so the ISP never sees
            // direct traffic once the user has enabled it.
            val t = store.torConfig.first()
            tor.value = t
            api.setProxy(t.enabled, t.host, t.port)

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

    fun createTask(
        goal: String,
        scope: List<ScopeRule>,
        autonomous: Boolean,
        settings: TaskSettings,
        onDone: (Task?) -> Unit,
    ) {
        viewModelScope.launch {
            val t = guard {
                api.createTask(
                    CreateTaskRequest(
                        goal = goal, authorized = true,
                        autonomous = autonomous, settings = settings, scope = scope,
                    )
                )
            }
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

    // ---- agent roster ----
    val agentList = MutableStateFlow<List<Agent>>(emptyList())

    fun loadAgents() {
        viewModelScope.launch { guard { api.listAgents() }?.let { agentList.value = it } }
    }

    fun saveAgent(a: Agent, onDone: () -> Unit = {}) {
        viewModelScope.launch {
            guard { if (a.id.isEmpty()) api.createAgent(a) else api.updateAgent(a) }
            loadAgents(); onDone()
        }
    }

    fun deleteAgent(id: String) {
        viewModelScope.launch { guard { api.deleteAgent(id) }; loadAgents() }
    }

    // ---- MCP servers ----
    val mcpList = MutableStateFlow<List<McpServer>>(emptyList())

    fun loadMcp() {
        viewModelScope.launch { guard { api.listMcp() }?.let { mcpList.value = it } }
    }

    fun saveMcp(m: McpServer, onDone: () -> Unit = {}) {
        viewModelScope.launch {
            guard { if (m.id.isEmpty()) api.createMcp(m) else api.updateMcp(m) }
            loadMcp(); onDone()
        }
    }

    fun deleteMcp(id: String) {
        viewModelScope.launch { guard { api.deleteMcp(id) }; loadMcp() }
    }

    // ---- skills ----
    val skillList = MutableStateFlow<List<Skill>>(emptyList())

    fun loadSkills() {
        viewModelScope.launch { guard { api.listSkills() }?.let { skillList.value = it } }
    }

    fun saveSkill(s: Skill, onDone: () -> Unit = {}) {
        viewModelScope.launch {
            guard { if (s.id.isEmpty()) api.createSkill(s) else api.updateSkill(s) }
            loadSkills(); onDone()
        }
    }

    fun deleteSkill(id: String) {
        viewModelScope.launch { guard { api.deleteSkill(id) }; loadSkills() }
    }

    // ---- push config (Firebase) ----
    val pushConfig = MutableStateFlow(PushConfig())

    fun loadPushConfig() {
        viewModelScope.launch { pushConfig.value = store.pushConfig.first() }
    }

    fun savePushConfig(cfg: PushConfig, onDone: () -> Unit = {}) {
        viewModelScope.launch {
            store.setPushConfig(cfg)
            pushConfig.value = cfg
            val app = getApplication<Application>()
            if (PushManager.initFirebase(app, cfg)) {
                PushManager.registerToken(app, viewModelScope)
            }
            onDone()
        }
    }

    // ---- Tor / privacy ----
    fun loadTor() {
        viewModelScope.launch { tor.value = store.torConfig.first() }
    }

    fun saveTor(cfg: TorConfig, onDone: () -> Unit = {}) {
        viewModelScope.launch {
            store.setTorConfig(cfg)
            tor.value = cfg
            api.setProxy(cfg.enabled, cfg.host, cfg.port)
            onDone()
        }
    }

    /** Called after login / permission grant to push the FCM token to the backend. */
    fun registerPush() {
        val app = getApplication<Application>()
        viewModelScope.launch {
            val cfg = store.pushConfig.first()
            if (PushManager.initFirebase(app, cfg)) {
                PushManager.registerToken(app, viewModelScope)
            }
        }
    }
}

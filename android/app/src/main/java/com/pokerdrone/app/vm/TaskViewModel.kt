package com.pokerdrone.app.vm

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import com.pokerdrone.app.data.ApiClient
import com.pokerdrone.app.data.Approval
import com.pokerdrone.app.data.Asset
import com.pokerdrone.app.data.Node
import com.pokerdrone.app.data.ScopeRule
import com.pokerdrone.app.data.Task
import com.pokerdrone.app.data.TaskSettings
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch

/** State for one task's detail screen, kept live via SSE. */
class TaskViewModel(private val api: ApiClient, val taskId: String) : ViewModel() {

    val task = MutableStateFlow<Task?>(null)
    val scope = MutableStateFlow<List<ScopeRule>>(emptyList())
    val findings = MutableStateFlow<List<Node>>(emptyList())
    val assets = MutableStateFlow<List<Asset>>(emptyList())
    val approvals = MutableStateFlow<List<Approval>>(emptyList())
    val log = MutableStateFlow<List<String>>(emptyList())
    val connected = MutableStateFlow(false)

    init {
        refreshAll()
        collectEvents()
    }

    fun refreshAll() {
        viewModelScope.launch { runCatching { task.value = api.getTask(taskId) } }
        viewModelScope.launch { runCatching { scope.value = api.scope(taskId) } }
        refreshFindings()
        refreshAssets()
        refreshApprovals()
    }

    private fun refreshFindings() =
        viewModelScope.launch { runCatching { findings.value = api.findings(taskId) } }

    private fun refreshAssets() =
        viewModelScope.launch { runCatching { assets.value = api.assets(taskId) } }

    private fun refreshApprovals() =
        viewModelScope.launch { runCatching { approvals.value = api.approvals(taskId, "pending") } }

    private fun collectEvents() {
        viewModelScope.launch {
            api.events(taskId).collect { ev ->
                connected.value = true
                val ts = ev.time.takeIf { it.isNotEmpty() }?.substringAfter('T')?.substringBefore('.') ?: ""
                log.value = (log.value + "[$ts] ${ev.type}: ${ev.message}").takeLast(500)
                when (ev.type) {
                    "finding" -> refreshFindings()
                    "asset" -> refreshAssets()
                    "approval" -> { refreshApprovals() }
                    "status" -> viewModelScope.launch { runCatching { task.value = api.getTask(taskId) } }
                }
            }
            connected.value = false
        }
    }

    fun approve(id: String) = viewModelScope.launch {
        runCatching { api.approve(id) }; refreshApprovals()
    }

    fun deny(id: String) = viewModelScope.launch {
        runCatching { api.deny(id) }; refreshApprovals()
    }

    fun pause() = viewModelScope.launch { runCatching { api.pause(taskId) } }
    fun resume() = viewModelScope.launch { runCatching { api.resume(taskId) } }

    fun saveSettings(autonomous: Boolean, settings: TaskSettings, onDone: () -> Unit = {}) =
        viewModelScope.launch {
            runCatching { task.value = api.updateTaskSettings(taskId, autonomous, settings) }
            onDone()
        }

    class Factory(private val api: ApiClient, private val taskId: String) : ViewModelProvider.Factory {
        @Suppress("UNCHECKED_CAST")
        override fun <T : ViewModel> create(modelClass: Class<T>): T = TaskViewModel(api, taskId) as T
    }
}

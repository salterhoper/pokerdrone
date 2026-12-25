package com.pokerdrone.app.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject

@Serializable
data class AuthResponse(val token: String, val username: String)

@Serializable
data class TaskSettings(
    val workers: Int = 0,
    @SerialName("max_rounds") val maxRounds: Int = 0,
    val model: String = "",
    val skills: List<String> = emptyList(),
    @SerialName("mcp_servers") val mcpServers: List<String> = emptyList(),
)

@Serializable
data class Task(
    val id: String,
    @SerialName("project_id") val projectId: String = "",
    val goal: String,
    val status: String,
    val authorized: Boolean = false,
    val autonomous: Boolean = false,
    val settings: TaskSettings = TaskSettings(),
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = "",
)

@Serializable
data class ScopeRule(
    val id: String = "",
    @SerialName("task_id") val taskId: String = "",
    val kind: String,
    val pattern: String,
)

@Serializable
data class Asset(
    val id: String,
    val type: String,
    val value: String,
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class Node(
    val id: String,
    @SerialName("task_id") val taskId: String = "",
    val type: String,
    val status: String = "",
    val title: String = "",
    val content: JsonObject? = null,
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class Approval(
    val id: String,
    @SerialName("task_id") val taskId: String = "",
    val tool: String = "",
    val command: String = "",
    val reason: String = "",
    val status: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class WorkerStep(
    val id: String,
    val tool: String = "",
    val input: String = "",
    val output: String = "",
    @SerialName("step_no") val stepNo: Int = 0,
)

@Serializable
data class LLMSettings(
    val provider: String = "",
    val model: String = "",
    @SerialName("base_url") val baseUrl: String = "",
    @SerialName("api_key") val apiKey: String = "",
    val headers: Map<String, String>? = null,
)

@Serializable
data class AgentsSettings(val workers: Int = 3)

/** A configurable per-role agent override. */
@Serializable
data class Agent(
    val id: String = "",
    val role: String = "worker",
    val name: String = "",
    val model: String = "",
    @SerialName("system_prompt") val systemPrompt: String = "",
    val enabled: Boolean = true,
    @SerialName("created_at") val createdAt: String = "",
)

/** A configured MCP server. */
@Serializable
data class McpServer(
    val id: String = "",
    val name: String = "",
    val transport: String = "http",
    val url: String = "",
    val command: String = "",
    val args: List<String> = emptyList(),
    val headers: Map<String, String> = emptyMap(),
    val enabled: Boolean = true,
    @SerialName("created_at") val createdAt: String = "",
)

/** A reusable skill. */
@Serializable
data class Skill(
    val id: String = "",
    val name: String = "",
    val description: String = "",
    val trigger: String = "",
    val content: String = "",
    val enabled: Boolean = true,
    @SerialName("created_at") val createdAt: String = "",
)

/** A live event received over SSE. */
@Serializable
data class TaskEvent(
    @SerialName("task_id") val taskId: String = "",
    val type: String = "log",
    val message: String = "",
    val time: String = "",
)

/** Request body for creating a task. */
@Serializable
data class CreateTaskRequest(
    val goal: String,
    val authorized: Boolean,
    val autonomous: Boolean = false,
    val settings: TaskSettings = TaskSettings(),
    val scope: List<ScopeRule>,
)

/** Request body for updating a task's autonomous flag and settings. */
@Serializable
data class PutTaskSettings(
    val autonomous: Boolean,
    val settings: TaskSettings,
)

@Serializable
data class HealthResponse(
    val status: String = "",
    @SerialName("setup_complete") val setupComplete: Boolean = false,
)

/** Tor/SOCKS routing config. When enabled, all traffic goes through Orbot. */
data class TorConfig(
    val enabled: Boolean = true,
    val host: String = "127.0.0.1",
    val port: Int = 9050,
)

/** Firebase options the operator supplies so push works against their project. */
data class PushConfig(
    val projectId: String = "",
    val appId: String = "",
    val apiKey: String = "",
    val senderId: String = "",
) {
    val isComplete: Boolean
        get() = projectId.isNotBlank() && appId.isNotBlank() && apiKey.isNotBlank() && senderId.isNotBlank()
}

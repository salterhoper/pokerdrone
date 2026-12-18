package com.pocketautopilot.app.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject

@Serializable
data class AuthResponse(val token: String, val username: String)

@Serializable
data class Task(
    val id: String,
    @SerialName("project_id") val projectId: String = "",
    val goal: String,
    val status: String,
    val authorized: Boolean = false,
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
    val scope: List<ScopeRule>,
)

@Serializable
data class HealthResponse(
    val status: String = "",
    @SerialName("setup_complete") val setupComplete: Boolean = false,
)

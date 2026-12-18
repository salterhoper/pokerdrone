package com.pocketautopilot.app.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.util.concurrent.TimeUnit

class ApiException(message: String) : Exception(message)

/**
 * Thin HTTP client for the Pocket Autopilot backend. The base URL and token are
 * mutable so the user can connect to any server and log in at runtime.
 */
class ApiClient {
    @Volatile var baseUrl: String = ""
    @Volatile var token: String = ""

    private val json = Json { ignoreUnknownKeys = true; isLenient = true; encodeDefaults = true }
    private val jsonMedia = "application/json".toMediaType()

    private val http = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .build()

    // Separate client for SSE: no read timeout so the stream stays open.
    private val sseHttp = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS)
        .build()

    private fun url(path: String) = baseUrl.trimEnd('/') + path

    private fun builder(path: String): Request.Builder {
        val b = Request.Builder().url(url(path))
        if (token.isNotEmpty()) b.header("Authorization", "Bearer $token")
        return b
    }

    private suspend fun execute(req: Request): String = withContext(Dispatchers.IO) {
        http.newCall(req).execute().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                val msg = runCatching {
                    json.parseToJsonElement(body).let { (it as? JsonObject)?.get("error")?.jsonPrimitive?.content }
                }.getOrNull() ?: "HTTP ${resp.code}"
                throw ApiException(msg)
            }
            body
        }
    }

    private suspend fun get(path: String) = execute(builder(path).get().build())
    private suspend fun post(path: String, body: String = "{}") =
        execute(builder(path).post(body.toRequestBody(jsonMedia)).build())
    private suspend fun put(path: String, body: String) =
        execute(builder(path).put(body.toRequestBody(jsonMedia)).build())

    // ---- endpoints ----

    suspend fun health(): HealthResponse = json.decodeFromString(get("/api/health"))

    suspend fun setup(username: String, password: String): AuthResponse =
        json.decodeFromString(post("/setup", creds(username, password)))

    suspend fun login(username: String, password: String): AuthResponse =
        json.decodeFromString(post("/api/login", creds(username, password)))

    private fun creds(u: String, p: String) =
        json.encodeToString(mapOf("username" to u, "password" to p))

    suspend fun listTasks(): List<Task> = decodeList(get("/api/tasks"))
    suspend fun getTask(id: String): Task = json.decodeFromString(get("/api/tasks/$id"))

    suspend fun createTask(req: CreateTaskRequest): Task =
        json.decodeFromString(post("/api/tasks", json.encodeToString(req)))

    suspend fun pause(id: String) = post("/api/tasks/$id/pause")
    suspend fun resume(id: String) = post("/api/tasks/$id/resume")

    suspend fun findings(id: String): List<Node> = decodeList(get("/api/tasks/$id/findings"))
    suspend fun assets(id: String): List<Asset> = decodeList(get("/api/tasks/$id/assets"))
    suspend fun steps(id: String): List<WorkerStep> = decodeList(get("/api/tasks/$id/steps"))
    suspend fun scope(id: String): List<ScopeRule> = decodeList(get("/api/tasks/$id/scope"))
    suspend fun addScope(id: String, kind: String, pattern: String): ScopeRule =
        json.decodeFromString(post("/api/tasks/$id/scope", json.encodeToString(mapOf("kind" to kind, "pattern" to pattern))))

    suspend fun approvals(id: String, status: String = ""): List<Approval> {
        val q = if (status.isNotEmpty()) "?status=$status" else ""
        return decodeList(get("/api/tasks/$id/approvals$q"))
    }

    suspend fun approve(approvalId: String) = post("/api/approvals/$approvalId/approve")
    suspend fun deny(approvalId: String) = post("/api/approvals/$approvalId/deny")

    suspend fun getLLM(): LLMSettings = json.decodeFromString(get("/api/config/llm"))
    suspend fun setLLM(s: LLMSettings): LLMSettings =
        json.decodeFromString(put("/api/config/llm", json.encodeToString(s)))

    suspend fun getAgents(): AgentsSettings = json.decodeFromString(get("/api/config/agents"))
    suspend fun setAgents(workers: Int): AgentsSettings =
        json.decodeFromString(put("/api/config/agents", json.encodeToString(mapOf("workers" to workers))))

    private inline fun <reified T> decodeList(body: String): List<T> =
        if (body.isBlank() || body == "null") emptyList() else json.decodeFromString(body)

    /** Streams task events over SSE. Cancelling the collector closes the connection. */
    fun events(taskId: String): Flow<TaskEvent> = callbackFlow {
        val req = Request.Builder()
            .url(url("/api/tasks/$taskId/events?token=$token"))
            .build()
        val call = sseHttp.newCall(req)
        val job = launch(Dispatchers.IO) {
            try {
                call.execute().use { resp ->
                    val src = resp.body?.source() ?: return@use
                    val data = StringBuilder()
                    while (!src.exhausted()) {
                        val line = src.readUtf8Line() ?: break
                        when {
                            line.startsWith("data:") -> data.append(line.removePrefix("data:").trim())
                            line.isEmpty() -> {
                                val payload = data.toString()
                                data.setLength(0)
                                if (payload.isNotEmpty() && payload != "{}") {
                                    runCatching { json.decodeFromString<TaskEvent>(payload) }
                                        .getOrNull()?.let { trySend(it) }
                                }
                            }
                        }
                    }
                }
            } catch (_: Exception) {
                // connection closed or cancelled
            }
            close()
        }
        awaitClose {
            call.cancel()
            job.cancel()
        }
    }
}

package com.pokerdrone.app.data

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
import java.net.InetSocketAddress
import java.net.Proxy
import java.util.concurrent.TimeUnit

class ApiException(message: String) : Exception(message)

/**
 * Thin HTTP client for the PokerDrone backend. The base URL and token are
 * mutable so the user can connect to any server and log in at runtime.
 *
 * When Tor is enabled, every request (including the SSE stream) is routed
 * through a local SOCKS5 proxy (Orbot, 127.0.0.1:9050 by default). OkHttp
 * defers DNS resolution to the SOCKS proxy, so .onion hidden-service addresses
 * resolve over Tor and the ISP only ever sees Tor traffic.
 */
class ApiClient {
    @Volatile var baseUrl: String = ""
    @Volatile var token: String = ""

    private val json = Json { ignoreUnknownKeys = true; isLenient = true; encodeDefaults = true }
    private val jsonMedia = "application/json".toMediaType()

    @Volatile private var http: OkHttpClient = buildClient(readTimeoutMs = 30_000, proxy = null)
    @Volatile private var sseHttp: OkHttpClient = buildClient(readTimeoutMs = 0, proxy = null)

    private fun buildClient(readTimeoutMs: Long, proxy: Proxy?): OkHttpClient =
        OkHttpClient.Builder()
            .connectTimeout(30, TimeUnit.SECONDS)
            .readTimeout(readTimeoutMs, TimeUnit.MILLISECONDS)
            .apply { if (proxy != null) proxy(proxy) }
            .build()

    /** Routes all traffic through a SOCKS5 proxy (Tor/Orbot) or disables it. */
    fun setProxy(enabled: Boolean, host: String, port: Int) {
        val proxy = if (enabled && host.isNotBlank() && port > 0)
            Proxy(Proxy.Type.SOCKS, InetSocketAddress(host, port)) else null
        http = buildClient(readTimeoutMs = 60_000, proxy = proxy)
        sseHttp = buildClient(readTimeoutMs = 0, proxy = proxy)
    }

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
    private suspend fun delete(path: String) = execute(builder(path).delete().build())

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

    // ---- task settings ----
    suspend fun updateTaskSettings(id: String, autonomous: Boolean, settings: TaskSettings): Task =
        json.decodeFromString(put("/api/tasks/$id/settings",
            json.encodeToString(PutTaskSettings(autonomous, settings))))

    // ---- agents roster ----
    suspend fun listAgents(): List<Agent> = decodeList(get("/api/agents"))
    suspend fun createAgent(a: Agent): Agent = json.decodeFromString(post("/api/agents", json.encodeToString(a)))
    suspend fun updateAgent(a: Agent): Agent = json.decodeFromString(put("/api/agents/${a.id}", json.encodeToString(a)))
    suspend fun deleteAgent(id: String) = delete("/api/agents/$id")

    // ---- mcp servers ----
    suspend fun listMcp(): List<McpServer> = decodeList(get("/api/mcp"))
    suspend fun createMcp(m: McpServer): McpServer = json.decodeFromString(post("/api/mcp", json.encodeToString(m)))
    suspend fun updateMcp(m: McpServer): McpServer = json.decodeFromString(put("/api/mcp/${m.id}", json.encodeToString(m)))
    suspend fun deleteMcp(id: String) = delete("/api/mcp/$id")

    // ---- skills ----
    suspend fun listSkills(): List<Skill> = decodeList(get("/api/skills"))
    suspend fun createSkill(s: Skill): Skill = json.decodeFromString(post("/api/skills", json.encodeToString(s)))
    suspend fun updateSkill(s: Skill): Skill = json.decodeFromString(put("/api/skills/${s.id}", json.encodeToString(s)))
    suspend fun deleteSkill(id: String) = delete("/api/skills/$id")

    // ---- device push registration ----
    suspend fun registerDevice(token: String, platform: String = "android") =
        post("/api/devices", json.encodeToString(mapOf("token" to token, "platform" to platform)))
    suspend fun unregisterDevice(token: String) = delete("/api/devices/$token")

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

package com.pokerdrone.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.layout.Row
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.pokerdrone.app.data.LLMSettings
import com.pokerdrone.app.data.PushConfig
import com.pokerdrone.app.data.TorConfig
import com.pokerdrone.app.vm.AppViewModel

/** Settings tab: LLM provider, engine, push (Firebase), and logout. */
@Composable
fun SettingsSection(vm: AppViewModel, modifier: Modifier = Modifier, onLoggedOut: () -> Unit) {
    val llm by vm.llm.collectAsState()
    val agents by vm.agents.collectAsState()
    val push by vm.pushConfig.collectAsState()
    val torCfg by vm.tor.collectAsState()
    val error by vm.error.collectAsState()
    val context = LocalContext.current
    LaunchedEffect(Unit) { vm.loadSettings(); vm.loadPushConfig(); vm.loadTor() }

    var torEnabled by remember(torCfg.enabled) { mutableStateOf(torCfg.enabled) }
    var torHost by remember(torCfg.host) { mutableStateOf(torCfg.host) }
    var torPort by remember(torCfg.port) { mutableStateOf(torCfg.port.toString()) }

    var provider by remember(llm.provider) { mutableStateOf(llm.provider.ifEmpty { "anthropic" }) }
    var model by remember(llm.model) { mutableStateOf(llm.model) }
    var baseUrl by remember(llm.baseUrl) { mutableStateOf(llm.baseUrl) }
    var apiKey by remember { mutableStateOf("") }
    var headersText by remember(llm.headers) { mutableStateOf(headerLines(llm.headers)) }
    var workers by remember(agents.workers) { mutableStateOf(agents.workers.toString()) }

    var projectId by remember(push.projectId) { mutableStateOf(push.projectId) }
    var appId by remember(push.appId) { mutableStateOf(push.appId) }
    var pushApiKey by remember(push.apiKey) { mutableStateOf(push.apiKey) }
    var senderId by remember(push.senderId) { mutableStateOf(push.senderId) }

    var saved by remember { mutableStateOf<String?>(null) }

    Column(
        modifier.fillMaxSize().padding(16.dp).verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text("Privacy — Tor routing", style = MaterialTheme.typography.titleMedium)
        Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
            Switch(checked = torEnabled, onCheckedChange = { torEnabled = it })
            Column(Modifier.padding(start = 8.dp)) {
                Text("Route all traffic through Tor (Orbot)", fontWeight = FontWeight.Medium)
                Text("Requires the Orbot app running. Point the server URL at your backend's .onion address so your ISP only sees Tor traffic.",
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(torHost, { torHost = it }, label = { Text("SOCKS host") }, singleLine = true, modifier = Modifier.weight(2f))
            OutlinedTextField(torPort, { torPort = it.filter { c -> c.isDigit() } }, label = { Text("Port") }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(
                onClick = { vm.saveTor(TorConfig(torEnabled, torHost.trim(), torPort.toIntOrNull() ?: 9050)) { saved = if (torEnabled) "Tor routing on" else "Tor routing off" } },
                modifier = Modifier.weight(1f),
            ) { Text("Apply") }
            OutlinedButton(onClick = { openOrbot(context) }, modifier = Modifier.weight(1f)) { Text("Open Orbot") }
        }

        HorizontalDivider(Modifier.padding(vertical = 8.dp))

        Text("LLM provider", style = MaterialTheme.typography.titleMedium)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf("anthropic", "openai", "openai-compat", "ollama").forEach { p ->
                FilterChip(selected = provider == p, onClick = { provider = p }, label = { Text(p) })
            }
        }
        OutlinedTextField(model, { model = it }, label = { Text("Model") }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(baseUrl, { baseUrl = it }, label = { Text("Base URL (optional)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(apiKey, { apiKey = it },
            label = { Text(if (provider == "ollama") "API key (not needed)" else "API key") },
            singleLine = true, visualTransformation = PasswordVisualTransformation(), modifier = Modifier.fillMaxWidth())
        OutlinedTextField(headersText, { headersText = it },
            label = { Text("Custom headers — one per line, Name: Value") },
            placeholder = { Text("x-session-id: abc123") }, modifier = Modifier.fillMaxWidth().height(100.dp))
        Text("For bridges/gateways (e.g. OpenCode) that authenticate with a session or bridge-token header.",
            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Button(
            onClick = {
                val headers = parseHeaderLines(headersText)
                vm.saveLLM(LLMSettings(provider, model, baseUrl, apiKey, headers.ifEmpty { null })) { saved = "LLM settings saved" }
            },
            modifier = Modifier.fillMaxWidth(),
        ) { Text("Save LLM settings") }

        HorizontalDivider(Modifier.padding(vertical = 8.dp))

        Text("Engine", style = MaterialTheme.typography.titleMedium)
        OutlinedTextField(workers, { workers = it.filter { c -> c.isDigit() } },
            label = { Text("Default concurrent workers per task") }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
        Button(
            onClick = { workers.toIntOrNull()?.let { w -> vm.saveAgents(w) { saved = "Worker count saved" } } },
            modifier = Modifier.fillMaxWidth(),
        ) { Text("Save engine settings") }

        HorizontalDivider(Modifier.padding(vertical = 8.dp))

        Text("Push notifications (Firebase)", style = MaterialTheme.typography.titleMedium)
        Text("Enter your Firebase project's Android app options so findings and approval requests arrive as push. The backend must be configured with the matching service-account credentials.",
            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        OutlinedTextField(projectId, { projectId = it }, label = { Text("Project ID") }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(appId, { appId = it }, label = { Text("App ID (mobilesdk_app_id)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(pushApiKey, { pushApiKey = it }, label = { Text("API key") }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(senderId, { senderId = it }, label = { Text("Sender ID (project number)") }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
        Button(
            onClick = {
                vm.savePushConfig(PushConfig(projectId.trim(), appId.trim(), pushApiKey.trim(), senderId.trim())) {
                    saved = "Push configured; registering device"
                }
            },
            modifier = Modifier.fillMaxWidth(),
        ) { Text("Save & enable push") }

        HorizontalDivider(Modifier.padding(vertical = 8.dp))
        OutlinedButton(onClick = { vm.logout(); onLoggedOut() }, modifier = Modifier.fillMaxWidth()) { Text("Log out") }

        saved?.let { Text(it, color = MaterialTheme.colorScheme.primary) }
        error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
    }
}

/** Launches Orbot if installed, otherwise opens its store page. */
private fun openOrbot(context: android.content.Context) {
    val pkg = "org.torproject.android"
    val launch = context.packageManager.getLaunchIntentForPackage(pkg)
    val intent = launch ?: Intent(Intent.ACTION_VIEW, Uri.parse("https://play.google.com/store/apps/details?id=$pkg"))
    intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    runCatching { context.startActivity(intent) }
}

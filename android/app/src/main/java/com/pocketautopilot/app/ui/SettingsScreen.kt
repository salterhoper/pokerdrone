package com.pocketautopilot.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material3.Button
import androidx.compose.material3.Divider
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.text.KeyboardOptions
import com.pocketautopilot.app.data.LLMSettings
import com.pocketautopilot.app.vm.AppViewModel

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(vm: AppViewModel, onBack: () -> Unit, onLoggedOut: () -> Unit) {
    val llm by vm.llm.collectAsState()
    val agents by vm.agents.collectAsState()
    val error by vm.error.collectAsState()
    LaunchedEffect(Unit) { vm.loadSettings() }

    var provider by remember(llm.provider) { mutableStateOf(llm.provider.ifEmpty { "anthropic" }) }
    var model by remember(llm.model) { mutableStateOf(llm.model) }
    var baseUrl by remember(llm.baseUrl) { mutableStateOf(llm.baseUrl) }
    var apiKey by remember { mutableStateOf("") }
    // Header names are shown (values redacted by the server); re-enter values to change them.
    var headersText by remember(llm.headers) {
        mutableStateOf(llm.headers?.keys?.joinToString("\n") { "$it: " } ?: "")
    }
    var workers by remember(agents.workers) { mutableStateOf(agents.workers.toString()) }
    var saved by remember { mutableStateOf<String?>(null) }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text("Settings") },
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.Default.ArrowBack, "Back") } },
            )
        },
    ) { pad ->
        Column(
            Modifier.fillMaxSize().padding(pad).padding(16.dp).verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text("LLM provider", style = MaterialTheme.typography.titleMedium)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                listOf("anthropic", "openai", "openai-compat", "ollama").forEach { p ->
                    FilterChip(selected = provider == p, onClick = { provider = p }, label = { Text(p) })
                }
            }
            OutlinedTextField(model, { model = it }, label = { Text("Model") },
                singleLine = true, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(baseUrl, { baseUrl = it }, label = { Text("Base URL (optional)") },
                singleLine = true, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(apiKey, { apiKey = it },
                label = { Text(if (provider == "ollama") "API key (not needed)" else "API key") },
                singleLine = true, visualTransformation = PasswordVisualTransformation(),
                modifier = Modifier.fillMaxWidth())
            OutlinedTextField(headersText, { headersText = it },
                label = { Text("Custom headers — one per line, Name: Value") },
                placeholder = { Text("x-session-id: abc123") },
                modifier = Modifier.fillMaxWidth().height(100.dp))
            Text("For bridges/gateways (e.g. OpenCode) that authenticate with a session or bridge-token header.",
                style = MaterialTheme.typography.bodySmall)
            Button(
                onClick = {
                    val headers = parseHeaders(headersText)
                    vm.saveLLM(LLMSettings(provider, model, baseUrl, apiKey, headers.ifEmpty { null })) {
                        saved = "LLM settings saved"
                    }
                },
                modifier = Modifier.fillMaxWidth(),
            ) { Text("Save LLM settings") }

            Divider(Modifier.padding(vertical = 8.dp))

            Text("Engine", style = MaterialTheme.typography.titleMedium)
            OutlinedTextField(workers, { workers = it.filter { c -> c.isDigit() } },
                label = { Text("Concurrent workers per task") }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                modifier = Modifier.fillMaxWidth())
            Button(
                onClick = { workers.toIntOrNull()?.let { w -> vm.saveAgents(w) { saved = "Worker count saved" } } },
                modifier = Modifier.fillMaxWidth(),
            ) { Text("Save engine settings") }

            Divider(Modifier.padding(vertical = 8.dp))
            OutlinedButton(onClick = { vm.logout(); onLoggedOut() }, modifier = Modifier.fillMaxWidth()) {
                Text("Log out")
            }

            saved?.let { Text(it, color = MaterialTheme.colorScheme.primary) }
            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
    }
}

/** Parses "Name: Value" lines into a header map. Entries with an empty value are
 *  dropped so redacted placeholders aren't sent back to the server. */
private fun parseHeaders(text: String): Map<String, String> =
    text.lines().mapNotNull { line ->
        val idx = line.indexOf(':')
        if (idx <= 0) return@mapNotNull null
        val name = line.substring(0, idx).trim()
        val value = line.substring(idx + 1).trim()
        if (name.isEmpty() || value.isEmpty()) null else name to value
    }.toMap()

package com.pokerdrone.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.ExperimentalLayoutApi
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
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.unit.dp
import com.pokerdrone.app.data.ScopeRule
import com.pokerdrone.app.data.TaskSettings
import com.pokerdrone.app.vm.AppViewModel

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun CreateTaskScreen(vm: AppViewModel, onBack: () -> Unit, onCreated: (String) -> Unit) {
    val loading by vm.loading.collectAsState()
    val error by vm.error.collectAsState()
    val skills by vm.skillList.collectAsState()
    val mcp by vm.mcpList.collectAsState()
    LaunchedEffect(Unit) { vm.loadSkills(); vm.loadMcp() }

    var goal by remember { mutableStateOf("") }
    val rules = remember { mutableStateListOf<ScopeRule>() }
    var kind by remember { mutableStateOf("allow") }
    var pattern by remember { mutableStateOf("") }
    var authorized by remember { mutableStateOf(false) }
    var autonomous by remember { mutableStateOf(false) }

    var showAdvanced by remember { mutableStateOf(false) }
    var workers by remember { mutableStateOf("") }
    var maxRounds by remember { mutableStateOf("") }
    var model by remember { mutableStateOf("") }
    val selSkills = remember { mutableStateListOf<String>() }
    val selMcp = remember { mutableStateListOf<String>() }

    val canCreate = goal.isNotBlank() && authorized && rules.any { it.kind == "allow" } && !loading

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text("New engagement") },
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.Default.ArrowBack, "Back") } },
            )
        },
    ) { pad ->
        Column(
            Modifier.fillMaxSize().padding(pad).padding(16.dp).verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            OutlinedTextField(goal, { goal = it }, label = { Text("Goal") }, modifier = Modifier.fillMaxWidth().height(110.dp))

            Text("Scope — at least one allow rule is required", style = MaterialTheme.typography.titleSmall)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                FilterChip(selected = kind == "allow", onClick = { kind = "allow" }, label = { Text("allow") })
                FilterChip(selected = kind == "block", onClick = { kind = "block" }, label = { Text("block") })
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                OutlinedTextField(pattern, { pattern = it }, label = { Text("domain / host / CIDR") }, singleLine = true, modifier = Modifier.weight(1f))
                OutlinedButton(onClick = {
                    if (pattern.isNotBlank()) { rules.add(ScopeRule(kind = kind, pattern = pattern.trim())); pattern = "" }
                }) { Text("Add") }
            }
            rules.forEachIndexed { i, r ->
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text("${r.kind}  ${r.pattern}", Modifier.weight(1f),
                        color = if (r.kind == "block") MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary)
                    IconButton(onClick = { rules.removeAt(i) }) { Icon(Icons.Default.Close, "Remove") }
                }
            }

            HorizontalDivider()

            Row(verticalAlignment = Alignment.CenterVertically) {
                Checkbox(checked = authorized, onCheckedChange = { authorized = it })
                Text("I am authorized to test these targets", style = MaterialTheme.typography.bodyMedium)
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Switch(checked = autonomous, onCheckedChange = { autonomous = it })
                Column(Modifier.padding(start = 8.dp)) {
                    Text("Autonomous mode", fontWeight = FontWeight.Medium)
                    Text("Relax scope & destructive gates — agents run without waiting for approval.",
                        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.tertiary)
                }
            }

            TextButton(onClick = { showAdvanced = !showAdvanced }) {
                Text(if (showAdvanced) "Hide advanced settings" else "Advanced settings")
            }
            if (showAdvanced) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(workers, { workers = it.filter { c -> c.isDigit() } }, label = { Text("Workers") },
                        singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
                    OutlinedTextField(maxRounds, { maxRounds = it.filter { c -> c.isDigit() } }, label = { Text("Max rounds") },
                        singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
                }
                OutlinedTextField(model, { model = it }, label = { Text("Model override (optional)") }, singleLine = true, modifier = Modifier.fillMaxWidth())

                if (skills.isNotEmpty()) {
                    Text("Skills (none selected = all enabled)", style = MaterialTheme.typography.labelMedium)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        skills.filter { it.enabled }.forEach { s ->
                            FilterChip(selected = selSkills.contains(s.name),
                                onClick = { if (!selSkills.remove(s.name)) selSkills.add(s.name) }, label = { Text(s.name) })
                        }
                    }
                }
                if (mcp.isNotEmpty()) {
                    Text("MCP servers (none selected = all enabled)", style = MaterialTheme.typography.labelMedium)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        mcp.filter { it.enabled }.forEach { m ->
                            FilterChip(selected = selMcp.contains(m.name),
                                onClick = { if (!selMcp.remove(m.name)) selMcp.add(m.name) }, label = { Text(m.name) })
                        }
                    }
                }
            }

            Button(
                onClick = {
                    val settings = TaskSettings(
                        workers = workers.toIntOrNull() ?: 0,
                        maxRounds = maxRounds.toIntOrNull() ?: 0,
                        model = model.trim(),
                        skills = selSkills.toList(),
                        mcpServers = selMcp.toList(),
                    )
                    vm.createTask(goal, rules.toList(), autonomous, settings) { t -> if (t != null) onCreated(t.id) }
                },
                enabled = canCreate, modifier = Modifier.fillMaxWidth(),
            ) { Text("Create & start") }

            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
    }
}

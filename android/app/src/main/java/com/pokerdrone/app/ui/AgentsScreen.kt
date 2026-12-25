package com.pokerdrone.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.pokerdrone.app.data.Agent
import com.pokerdrone.app.vm.AppViewModel

/** Agents tab: per-role model / prompt overrides the engine applies. */
@Composable
fun AgentsSection(vm: AppViewModel, modifier: Modifier = Modifier) {
    val agents by vm.agentList.collectAsState()
    LaunchedEffect(Unit) { vm.loadAgents() }

    var editing by remember { mutableStateOf<Agent?>(null) }

    Column(modifier.fillMaxSize().padding(12.dp)) {
        Text("Override a role's model or add extra instructions. The engine runs goals → planner → workers; an enabled override applies to that role.",
            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(10.dp))
        OutlinedButton(onClick = { editing = Agent() }, modifier = Modifier.fillMaxWidth()) { Text("Add agent override") }
        Spacer(Modifier.height(10.dp))

        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            items(agents, key = { it.id }) { a ->
                Card(Modifier.fillMaxWidth()) {
                    Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(a.name.ifBlank { a.role }, style = MaterialTheme.typography.titleSmall)
                            Text("${a.role}${if (a.model.isNotBlank()) " · ${a.model}" else ""}" +
                                if (a.enabled) "" else " · disabled",
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.primary)
                        }
                        IconButton(onClick = { editing = a }) { Icon(Icons.Default.Edit, "Edit") }
                        IconButton(onClick = { vm.deleteAgent(a.id) }) { Icon(Icons.Default.Delete, "Delete") }
                    }
                }
            }
        }
    }

    editing?.let { current ->
        AgentEditor(current, onDismiss = { editing = null }, onSave = { vm.saveAgent(it) { editing = null } })
    }
}

@Composable
private fun AgentEditor(agent: Agent, onDismiss: () -> Unit, onSave: (Agent) -> Unit) {
    var role by remember { mutableStateOf(agent.role.ifBlank { "worker" }) }
    var name by remember { mutableStateOf(agent.name) }
    var model by remember { mutableStateOf(agent.model) }
    var prompt by remember { mutableStateOf(agent.systemPrompt) }
    var enabled by remember { mutableStateOf(agent.enabled) }

    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = {
            Button(
                onClick = { onSave(agent.copy(role = role, name = name.ifBlank { role }, model = model, systemPrompt = prompt, enabled = enabled)) },
                enabled = name.isNotBlank() || model.isNotBlank() || prompt.isNotBlank(),
            ) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
        title = { Text(if (agent.id.isEmpty()) "New agent override" else "Edit agent") },
        text = {
            Column {
                Text("Role", style = MaterialTheme.typography.labelMedium)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf("goals", "planner", "worker").forEach { r ->
                        FilterChip(selected = role == r, onClick = { role = r }, label = { Text(r) })
                    }
                }
                OutlinedTextField(name, { name = it }, label = { Text("Name") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(model, { model = it }, label = { Text("Model override (optional)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(prompt, { prompt = it }, label = { Text("Extra instructions (optional)") }, modifier = Modifier.fillMaxWidth().height(100.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Switch(checked = enabled, onCheckedChange = { enabled = it })
                    Text("Enabled", Modifier.padding(start = 8.dp), fontWeight = FontWeight.Medium)
                }
            }
        },
    )
}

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
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.pokerdrone.app.data.McpServer
import com.pokerdrone.app.data.Skill
import com.pokerdrone.app.vm.AppViewModel

/** Tools tab: configure MCP servers and reusable skills. */
@Composable
fun ToolsSection(vm: AppViewModel, modifier: Modifier = Modifier) {
    var sub by remember { mutableIntStateOf(0) }
    Column(modifier.fillMaxSize()) {
        TabRow(selectedTabIndex = sub) {
            Tab(selected = sub == 0, onClick = { sub = 0 }, text = { Text("MCP servers") })
            Tab(selected = sub == 1, onClick = { sub = 1 }, text = { Text("Skills") })
        }
        if (sub == 0) McpList(vm) else SkillList(vm)
    }
}

// ---- MCP ----

@Composable
private fun McpList(vm: AppViewModel) {
    val servers by vm.mcpList.collectAsState()
    LaunchedEffect(Unit) { vm.loadMcp() }
    var editing by remember { mutableStateOf<McpServer?>(null) }

    Column(Modifier.fillMaxSize().padding(12.dp)) {
        OutlinedButton(onClick = { editing = McpServer() }, modifier = Modifier.fillMaxWidth()) { Text("Add MCP server") }
        Spacer(Modifier.height(10.dp))
        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            items(servers, key = { it.id }) { m ->
                Card(Modifier.fillMaxWidth()) {
                    Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(m.name, style = MaterialTheme.typography.titleSmall)
                            Text("${m.transport} · ${if (m.transport == "stdio") m.command else m.url}" +
                                if (m.enabled) "" else " · disabled",
                                style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
                        }
                        IconButton(onClick = { editing = m }) { Icon(Icons.Default.Edit, "Edit") }
                        IconButton(onClick = { vm.deleteMcp(m.id) }) { Icon(Icons.Default.Delete, "Delete") }
                    }
                }
            }
        }
    }

    editing?.let { cur ->
        McpEditor(cur, onDismiss = { editing = null }, onSave = { vm.saveMcp(it) { editing = null } })
    }
}

@Composable
private fun McpEditor(server: McpServer, onDismiss: () -> Unit, onSave: (McpServer) -> Unit) {
    var name by remember { mutableStateOf(server.name) }
    var transport by remember { mutableStateOf(server.transport.ifBlank { "http" }) }
    var url by remember { mutableStateOf(server.url) }
    var command by remember { mutableStateOf(server.command) }
    var args by remember { mutableStateOf(server.args.joinToString(" ")) }
    var headersText by remember { mutableStateOf(headerLines(server.headers)) }
    var enabled by remember { mutableStateOf(server.enabled) }

    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = {
            Button(
                enabled = name.isNotBlank() && (if (transport == "stdio") command.isNotBlank() else url.isNotBlank()),
                onClick = {
                    onSave(server.copy(
                        name = name.trim(), transport = transport, url = url.trim(), command = command.trim(),
                        args = args.trim().split(" ").filter { it.isNotBlank() },
                        headers = parseHeaderLines(headersText), enabled = enabled,
                    ))
                },
            ) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
        title = { Text(if (server.id.isEmpty()) "New MCP server" else "Edit MCP server") },
        text = {
            Column {
                OutlinedTextField(name, { name = it }, label = { Text("Name") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(selected = transport == "http", onClick = { transport = "http" }, label = { Text("http") })
                    FilterChip(selected = transport == "stdio", onClick = { transport = "stdio" }, label = { Text("stdio") })
                }
                if (transport == "http") {
                    OutlinedTextField(url, { url = it }, label = { Text("URL") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(headersText, { headersText = it },
                        label = { Text("Headers — Name: Value per line") }, modifier = Modifier.fillMaxWidth().height(90.dp))
                } else {
                    OutlinedTextField(command, { command = it }, label = { Text("Command") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(args, { args = it }, label = { Text("Args (space-separated)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Switch(checked = enabled, onCheckedChange = { enabled = it })
                    Text("Enabled", Modifier.padding(start = 8.dp))
                }
            }
        },
    )
}

// ---- Skills ----

@Composable
private fun SkillList(vm: AppViewModel) {
    val skills by vm.skillList.collectAsState()
    LaunchedEffect(Unit) { vm.loadSkills() }
    var editing by remember { mutableStateOf<Skill?>(null) }

    Column(Modifier.fillMaxSize().padding(12.dp)) {
        OutlinedButton(onClick = { editing = Skill() }, modifier = Modifier.fillMaxWidth()) { Text("Add skill") }
        Spacer(Modifier.height(10.dp))
        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            items(skills, key = { it.id }) { s ->
                Card(Modifier.fillMaxWidth()) {
                    Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(s.name, style = MaterialTheme.typography.titleSmall)
                            Text(s.description.ifBlank { "(no description)" } + if (s.enabled) "" else " · disabled",
                                style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
                        }
                        IconButton(onClick = { editing = s }) { Icon(Icons.Default.Edit, "Edit") }
                        IconButton(onClick = { vm.deleteSkill(s.id) }) { Icon(Icons.Default.Delete, "Delete") }
                    }
                }
            }
        }
    }

    editing?.let { cur ->
        SkillEditor(cur, onDismiss = { editing = null }, onSave = { vm.saveSkill(it) { editing = null } })
    }
}

@Composable
private fun SkillEditor(skill: Skill, onDismiss: () -> Unit, onSave: (Skill) -> Unit) {
    var name by remember { mutableStateOf(skill.name) }
    var desc by remember { mutableStateOf(skill.description) }
    var trigger by remember { mutableStateOf(skill.trigger) }
    var content by remember { mutableStateOf(skill.content) }
    var enabled by remember { mutableStateOf(skill.enabled) }

    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = {
            Button(
                enabled = name.isNotBlank() && content.isNotBlank(),
                onClick = { onSave(skill.copy(name = name.trim(), description = desc, trigger = trigger, content = content, enabled = enabled)) },
            ) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
        title = { Text(if (skill.id.isEmpty()) "New skill" else "Edit skill") },
        text = {
            Column {
                OutlinedTextField(name, { name = it }, label = { Text("Name") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(desc, { desc = it }, label = { Text("Description") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(trigger, { trigger = it }, label = { Text("Trigger (when to use)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(content, { content = it }, label = { Text("Instructions") }, modifier = Modifier.fillMaxWidth().height(140.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Switch(checked = enabled, onCheckedChange = { enabled = it })
                    Text("Enabled", Modifier.padding(start = 8.dp))
                }
            }
        },
    )
}

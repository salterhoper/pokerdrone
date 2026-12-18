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
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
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
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.pocketautopilot.app.data.ScopeRule
import com.pocketautopilot.app.vm.AppViewModel

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CreateTaskScreen(vm: AppViewModel, onBack: () -> Unit, onCreated: (String) -> Unit) {
    val loading by vm.loading.collectAsState()
    val error by vm.error.collectAsState()

    var goal by remember { mutableStateOf("") }
    val rules = remember { mutableStateListOf<ScopeRule>() }
    var kind by remember { mutableStateOf("allow") }
    var pattern by remember { mutableStateOf("") }
    var authorized by remember { mutableStateOf(false) }

    val canCreate = goal.isNotBlank() && authorized && rules.any { it.kind == "allow" } && !loading

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text("New task") },
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.Default.ArrowBack, "Back") } },
            )
        },
    ) { pad ->
        Column(
            Modifier.fillMaxSize().padding(pad).padding(16.dp).verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            OutlinedTextField(goal, { goal = it }, label = { Text("Goal") },
                modifier = Modifier.fillMaxWidth().height(120.dp))

            Text("Scope — at least one allow rule is required", style = MaterialTheme.typography.titleSmall)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                FilterChip(selected = kind == "allow", onClick = { kind = "allow" }, label = { Text("allow") })
                FilterChip(selected = kind == "block", onClick = { kind = "block" }, label = { Text("block") })
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                OutlinedTextField(pattern, { pattern = it },
                    label = { Text("domain / host / CIDR") }, singleLine = true,
                    modifier = Modifier.weight(1f))
                OutlinedButton(
                    onClick = { if (pattern.isNotBlank()) { rules.add(ScopeRule(kind = kind, pattern = pattern.trim())); pattern = "" } },
                ) { Text("Add") }
            }
            rules.forEachIndexed { i, r ->
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text("${r.kind}  ${r.pattern}", Modifier.weight(1f),
                        color = if (r.kind == "block") MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary)
                    IconButton(onClick = { rules.removeAt(i) }) { Icon(Icons.Default.Close, "Remove") }
                }
            }

            Row(verticalAlignment = Alignment.CenterVertically) {
                Checkbox(checked = authorized, onCheckedChange = { authorized = it })
                Text("I am authorized to test these targets", style = MaterialTheme.typography.bodyMedium)
            }

            Button(
                onClick = { vm.createTask(goal, rules.toList()) { t -> if (t != null) onCreated(t.id) } },
                enabled = canCreate, modifier = Modifier.fillMaxWidth(),
            ) { Text("Create & start") }

            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        }
    }
}

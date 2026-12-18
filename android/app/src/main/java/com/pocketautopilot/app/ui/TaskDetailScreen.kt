package com.pocketautopilot.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.lifecycle.viewmodel.compose.viewModel
import com.pocketautopilot.app.data.Approval
import com.pocketautopilot.app.data.Node
import com.pocketautopilot.app.vm.AppViewModel
import com.pocketautopilot.app.vm.TaskViewModel
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonPrimitive

private fun JsonObject?.str(key: String): String =
    this?.get(key)?.let { runCatching { it.jsonPrimitive.content }.getOrNull() } ?: ""

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TaskDetailScreen(app: AppViewModel, taskId: String, onBack: () -> Unit) {
    val vm: TaskViewModel = viewModel(
        key = taskId,
        factory = TaskViewModel.Factory(app.api, taskId),
    )
    val task by vm.task.collectAsState()
    val scope by vm.scope.collectAsState()
    val findings by vm.findings.collectAsState()
    val assets by vm.assets.collectAsState()
    val approvals by vm.approvals.collectAsState()
    val log by vm.log.collectAsState()

    var tab by remember { mutableIntStateOf(0) }
    val tabs = listOf("Progress", "Assets", "Findings", "Approvals")

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Column { Text("Task"); task?.let { StatusPill(it.status) } } },
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.Default.ArrowBack, "Back") } },
                actions = {
                    val running = task?.status == "running"
                    IconButton(onClick = { if (running) vm.pause() else vm.resume() }) {
                        Icon(if (running) Icons.Default.Pause else Icons.Default.PlayArrow,
                            if (running) "Pause" else "Resume")
                    }
                },
            )
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            task?.let {
                Text(it.goal, Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
                    style = MaterialTheme.typography.bodyMedium)
            }
            val pendingCount = approvals.size
            TabRow(selectedTabIndex = tab) {
                tabs.forEachIndexed { i, label ->
                    Tab(selected = tab == i, onClick = { tab = i }, text = {
                        Text(if (i == 3 && pendingCount > 0) "$label ($pendingCount)" else label)
                    })
                }
            }
            when (tab) {
                0 -> ProgressTab(scopeText(scope), log)
                1 -> AssetsTab(assets)
                2 -> FindingsTab(findings)
                3 -> ApprovalsTab(approvals, vm::approve, vm::deny)
            }
        }
    }
}

private fun scopeText(scope: List<com.pocketautopilot.app.data.ScopeRule>): String =
    if (scope.isEmpty()) "no scope rules"
    else scope.joinToString("  ") { "${it.kind}:${it.pattern}" }

@Composable
private fun ProgressTab(scope: String, log: List<String>) {
    val listState = rememberLazyListState()
    LaunchedEffect(log.size) { if (log.isNotEmpty()) listState.animateScrollToItem(log.size - 1) }
    Column(Modifier.fillMaxSize()) {
        Card(Modifier.fillMaxWidth().padding(12.dp)) {
            Text("Scope: $scope", Modifier.padding(12.dp), style = MaterialTheme.typography.labelMedium)
        }
        if (log.isEmpty()) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Text("Waiting for live events…", style = MaterialTheme.typography.bodySmall)
            }
        } else {
            LazyColumn(state = listState, modifier = Modifier.fillMaxSize().padding(horizontal = 12.dp)) {
                items(log) { line ->
                    Text(line, style = MaterialTheme.typography.bodySmall, fontFamily = FontFamily.Monospace,
                        modifier = Modifier.padding(vertical = 2.dp))
                }
            }
        }
    }
}

@Composable
private fun AssetsTab(assets: List<com.pocketautopilot.app.data.Asset>) {
    if (assets.isEmpty()) { EmptyTab("No assets discovered yet"); return }
    LazyColumn(Modifier.fillMaxSize().padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        items(assets, key = { it.id }) { a ->
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(12.dp)) {
                    Text(a.type.uppercase(), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.primary)
                    Text(a.value, style = MaterialTheme.typography.bodyMedium)
                }
            }
        }
    }
}

@Composable
private fun FindingsTab(findings: List<Node>) {
    if (findings.isEmpty()) { EmptyTab("No findings yet"); return }
    LazyColumn(Modifier.fillMaxSize().padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        items(findings, key = { it.id }) { f ->
            val severity = f.content.str("severity").ifEmpty { f.status }
            val detail = f.content.str("detail").ifEmpty { f.content.str("summary") }
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(12.dp)) {
                    Text(severity.uppercase(), style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.error)
                    Text(f.title, style = MaterialTheme.typography.titleSmall)
                    if (detail.isNotEmpty()) {
                        Spacer(Modifier.height(4.dp))
                        Text(detail, style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        }
    }
}

@Composable
private fun ApprovalsTab(approvals: List<Approval>, onApprove: (String) -> Unit, onDeny: (String) -> Unit) {
    if (approvals.isEmpty()) { EmptyTab("No pending approvals"); return }
    LazyColumn(Modifier.fillMaxSize().padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        items(approvals, key = { it.id }) { ap ->
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(12.dp)) {
                    Text(ap.reason, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.error)
                    Spacer(Modifier.height(4.dp))
                    Text(ap.command, style = MaterialTheme.typography.bodySmall, fontFamily = FontFamily.Monospace)
                    Spacer(Modifier.height(10.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Button(onClick = { onApprove(ap.id) }) { Text("Approve") }
                        OutlinedButton(onClick = { onDeny(ap.id) }) { Text("Deny") }
                    }
                }
            }
        }
    }
}

@Composable
private fun EmptyTab(msg: String) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Text(msg, style = MaterialTheme.typography.bodyMedium)
    }
}

package com.pokerdrone.app.ui

import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Build
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.SmartToy
import androidx.compose.material.icons.filled.Terminal
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import com.pokerdrone.app.vm.AppViewModel

private data class Section(val label: String, val icon: ImageVector)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(
    vm: AppViewModel,
    onOpenTask: (String) -> Unit,
    onCreate: () -> Unit,
    onLoggedOut: () -> Unit,
) {
    var index by remember { mutableIntStateOf(0) }
    val sections = listOf(
        Section("Tasks", Icons.Default.Terminal),
        Section("Agents", Icons.Default.SmartToy),
        Section("Tools", Icons.Default.Build),
        Section("Settings", Icons.Default.Settings),
    )

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text("PokerDrone · ${sections[index].label}") },
                actions = {
                    if (index == 0) {
                        IconButton(onClick = { vm.refreshTasks() }) { Icon(Icons.Default.Refresh, "Refresh") }
                    }
                },
            )
        },
        bottomBar = {
            NavigationBar {
                sections.forEachIndexed { i, s ->
                    NavigationBarItem(
                        selected = index == i,
                        onClick = { index = i },
                        icon = { Icon(s.icon, s.label) },
                        label = { Text(s.label) },
                    )
                }
            }
        },
        floatingActionButton = {
            if (index == 0) {
                FloatingActionButton(onClick = onCreate) { Icon(Icons.Default.Add, "New task") }
            }
        },
    ) { pad ->
        val mod = Modifier.fillMaxSize().padding(pad)
        when (index) {
            0 -> TasksSection(vm, mod, onOpenTask)
            1 -> AgentsSection(vm, mod)
            2 -> ToolsSection(vm, mod)
            else -> SettingsSection(vm, mod, onLoggedOut)
        }
    }
}

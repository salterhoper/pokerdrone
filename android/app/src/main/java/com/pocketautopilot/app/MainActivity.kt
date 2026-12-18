package com.pocketautopilot.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.viewModels
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import com.pocketautopilot.app.ui.AuthScreen
import com.pocketautopilot.app.ui.ConnectScreen
import com.pocketautopilot.app.ui.CreateTaskScreen
import com.pocketautopilot.app.ui.DashboardScreen
import com.pocketautopilot.app.ui.SettingsScreen
import com.pocketautopilot.app.ui.TaskDetailScreen
import com.pocketautopilot.app.ui.theme.PocketTheme
import com.pocketautopilot.app.vm.AppViewModel

class MainActivity : ComponentActivity() {
    private val vm: AppViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            PocketTheme {
                Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
                    AppNav(vm)
                }
            }
        }
    }
}

private object Routes {
    const val BOOT = "boot"
    const val CONNECT = "connect"
    const val AUTH = "auth"
    const val DASHBOARD = "dashboard"
    const val CREATE = "create"
    const val SETTINGS = "settings"
    const val TASK = "task"
}

@Composable
private fun AppNav(vm: AppViewModel) {
    val nav = rememberNavController()
    val ready by vm.ready.collectAsState()
    val authed by vm.authed.collectAsState()
    val server by vm.serverUrl.collectAsState()

    NavHost(navController = nav, startDestination = Routes.BOOT) {
        composable(Routes.BOOT) {
            LaunchedEffect(ready) {
                if (ready) {
                    val dest = when {
                        authed -> Routes.DASHBOARD
                        server.isNotEmpty() -> Routes.AUTH
                        else -> Routes.CONNECT
                    }
                    nav.navigate(dest) { popUpTo(Routes.BOOT) { inclusive = true } }
                }
            }
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        }

        composable(Routes.CONNECT) {
            ConnectScreen(vm) { nav.navigate(Routes.AUTH) }
        }

        composable(Routes.AUTH) {
            AuthScreen(vm,
                onAuthed = { nav.navigate(Routes.DASHBOARD) { popUpTo(Routes.CONNECT) { inclusive = true } } },
                onBack = { nav.navigate(Routes.CONNECT) { popUpTo(Routes.CONNECT) { inclusive = true } } })
        }

        composable(Routes.DASHBOARD) {
            DashboardScreen(vm,
                onOpenTask = { id -> nav.navigate("${Routes.TASK}/$id") },
                onCreate = { nav.navigate(Routes.CREATE) },
                onSettings = { nav.navigate(Routes.SETTINGS) })
        }

        composable(Routes.CREATE) {
            CreateTaskScreen(vm,
                onBack = { nav.popBackStack() },
                onCreated = { id ->
                    nav.popBackStack()
                    nav.navigate("${Routes.TASK}/$id")
                })
        }

        composable(Routes.SETTINGS) {
            SettingsScreen(vm,
                onBack = { nav.popBackStack() },
                onLoggedOut = { nav.navigate(Routes.CONNECT) { popUpTo(0) } })
        }

        composable("${Routes.TASK}/{id}") { entry ->
            val id = entry.arguments?.getString("id").orEmpty()
            TaskDetailScreen(vm, id, onBack = { nav.popBackStack() })
        }
    }
}

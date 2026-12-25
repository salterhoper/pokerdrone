package com.pokerdrone.app

import android.Manifest
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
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
import com.pokerdrone.app.ui.AuthScreen
import com.pokerdrone.app.ui.ConnectScreen
import com.pokerdrone.app.ui.CreateTaskScreen
import com.pokerdrone.app.ui.HomeScreen
import com.pokerdrone.app.ui.TaskDetailScreen
import com.pokerdrone.app.ui.theme.PokerDroneTheme
import com.pokerdrone.app.vm.AppViewModel

class MainActivity : ComponentActivity() {
    private val vm: AppViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            PokerDroneTheme {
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
    const val HOME = "home"
    const val CREATE = "create"
    const val TASK = "task"
}

@Composable
private fun AppNav(vm: AppViewModel) {
    val nav = rememberNavController()
    val ready by vm.ready.collectAsState()
    val authed by vm.authed.collectAsState()
    val server by vm.serverUrl.collectAsState()

    // Ask for notification permission (Android 13+) then register for push.
    val permLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { vm.registerPush() }

    LaunchedEffect(authed) {
        if (authed) {
            if (Build.VERSION.SDK_INT >= 33) {
                permLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            } else {
                vm.registerPush()
            }
        }
    }

    NavHost(navController = nav, startDestination = Routes.BOOT) {
        composable(Routes.BOOT) {
            LaunchedEffect(ready) {
                if (ready) {
                    val dest = when {
                        authed -> Routes.HOME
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
                onAuthed = { nav.navigate(Routes.HOME) { popUpTo(Routes.CONNECT) { inclusive = true } } },
                onBack = { nav.navigate(Routes.CONNECT) { popUpTo(Routes.CONNECT) { inclusive = true } } })
        }

        composable(Routes.HOME) {
            HomeScreen(vm,
                onOpenTask = { id -> nav.navigate("${Routes.TASK}/$id") },
                onCreate = { nav.navigate(Routes.CREATE) },
                onLoggedOut = { nav.navigate(Routes.CONNECT) { popUpTo(0) } })
        }

        composable(Routes.CREATE) {
            CreateTaskScreen(vm,
                onBack = { nav.popBackStack() },
                onCreated = { id ->
                    nav.popBackStack()
                    nav.navigate("${Routes.TASK}/$id")
                })
        }

        composable("${Routes.TASK}/{id}") { entry ->
            val id = entry.arguments?.getString("id").orEmpty()
            TaskDetailScreen(vm, id, onBack = { nav.popBackStack() })
        }
    }
}

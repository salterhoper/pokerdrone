package com.pokerdrone.app.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

// PokerDrone palette: cyan/teal on deep navy, matching the launcher mark.
private val Cyan = Color(0xFF22D3EE)
private val Teal = Color(0xFF2DD4BF)
private val Navy = Color(0xFF0B1020)
private val Surface = Color(0xFF131A2E)

private val DarkColors = darkColorScheme(
    primary = Cyan,
    onPrimary = Color(0xFF00202B),
    secondary = Teal,
    onSecondary = Color(0xFF00201A),
    tertiary = Color(0xFF8B5CF6),
    background = Navy,
    surface = Surface,
    surfaceVariant = Color(0xFF1C2742),
    onBackground = Color(0xFFE6EDF6),
    onSurface = Color(0xFFE6EDF6),
    onSurfaceVariant = Color(0xFF9FB0CC),
    outline = Color(0xFF2B3A5C),
    error = Color(0xFFFF7A7A),
)

private val LightColors = lightColorScheme(
    primary = Color(0xFF0E7490),
    secondary = Teal,
)

/** The app theme. Defaults to the dark "cyber" scheme used for the console. */
@Composable
fun PokerDroneTheme(content: @Composable () -> Unit) {
    val colors = if (isSystemInDarkTheme()) DarkColors else DarkColors // dark-first console
    MaterialTheme(colorScheme = colors, content = content)
}

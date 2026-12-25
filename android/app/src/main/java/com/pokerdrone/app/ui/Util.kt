package com.pokerdrone.app.ui

/** Parses "Name: Value" lines into a header map. Entries with an empty value are
 *  dropped so redacted placeholders aren't sent back to the server. */
fun parseHeaderLines(text: String): Map<String, String> =
    text.lines().mapNotNull { line ->
        val idx = line.indexOf(':')
        if (idx <= 0) return@mapNotNull null
        val name = line.substring(0, idx).trim()
        val value = line.substring(idx + 1).trim()
        if (name.isEmpty() || value.isEmpty()) null else name to value
    }.toMap()

/** Renders a header map back to editable "Name: " lines (values hidden). */
fun headerLines(headers: Map<String, String>?): String =
    headers?.keys?.joinToString("\n") { "$it: " } ?: ""

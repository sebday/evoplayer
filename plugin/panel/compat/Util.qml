pragma Singleton

import Quickshell
import Quickshell.Hyprland
import QtQuick

QtObject {
    function plain(value, maxLen) {
        var s = String(value == null ? "" : value)
        var max = maxLen || 240
        var out = ""
        for (var i = 0; i < s.length && out.length < max; i++) {
            var code = s.charCodeAt(i)
            if (code < 32 || (code >= 127 && code < 160))
                continue
            var c = s.charAt(i)
            if (c === "<" || c === ">" || c === "&")
                continue
            out += c
        }
        return out
    }

    function fileUrl(path) {
        var value = String(path || "").trim()
        if (!value)
            return ""
        if (value.indexOf("file://") === 0)
            return value
        if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(value))
            return value
        var parts = value.split("/")
        var encoded = []
        for (var i = 0; i < parts.length; i++) {
            if (parts[i] === "" && i === 0)
                encoded.push("")
            else if (parts[i] !== "")
                encoded.push(encodeURIComponent(parts[i]))
        }
        return "file://" + encoded.join("/")
    }

    function evoplayerBinPath(home) {
        var env = Quickshell.env("EVOPLAYER_BIN")
        if (env && String(env).trim() !== "")
            return String(env).trim()
        return String(home || Quickshell.env("HOME") || "") + "/.local/lib/evoplayer/evoplayer"
    }

    function evoplayerCommand(home, args) {
        var cmd = [evoplayerBinPath(home)]
        if (Array.isArray(args)) {
            for (var i = 0; i < args.length; i++)
                cmd.push(String(args[i]))
        } else if (args !== undefined && args !== null && String(args) !== "") {
            cmd.push(String(args))
        }
        return cmd
    }

    function screenForMonitor(monitor) {
        if (!monitor)
            return null
        var screens = Quickshell.screens
        var name = String(monitor.name || "")
        for (var i = 0; i < screens.length; i++) {
            if (screens[i] && String(screens[i].name || "") === name)
                return screens[i]
        }
        for (var j = 0; j < screens.length; j++) {
            var screen = screens[j]
            if (screen && screen.x === monitor.x && screen.y === monitor.y)
                return screen
        }
        return null
    }

    function screenForWorkspace(workspaceId) {
        var wanted = Number(workspaceId)
        if (!isFinite(wanted))
            return null
        var workspaces = Hyprland.workspaces
        var values = workspaces ? workspaces.values : null
        if (values) {
            for (var i = 0; i < values.length; i++) {
                var ws = values[i]
                if (!ws || Number(ws.id) !== wanted)
                    continue
                var found = screenForMonitor(ws.monitor)
                if (found)
                    return found
            }
        }
        var monitors = Hyprland.monitors
        var mons = monitors ? monitors.values : null
        if (!mons)
            return null
        for (var m = 0; m < mons.length; m++) {
            var monitor = mons[m]
            var active = monitor ? monitor.activeWorkspace : null
            if (active && Number(active.id) === wanted)
                return screenForMonitor(monitor)
        }
        return null
    }

    function screenForOutput(outputName, fallbackOutput) {
        var screens = Quickshell.screens
        if (!screens || screens.length === 0)
            return null
        var output = String(outputName || "").trim()
        if (!output)
            output = String(fallbackOutput || "").trim()
        if (output) {
            for (var i = 0; i < screens.length; i++) {
                var screen = screens[i]
                if (screen && String(screen.name) === output)
                    return screen
            }
        }
        return screens[0] || null
    }
}

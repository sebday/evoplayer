pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io
import qs.commons as Shell

Item {
    id: root
    visible: false
    width: 0
    height: 0

    function withOpacity(c, alpha) {
        return Qt.rgba(c.r, c.g, c.b, alpha)
    }

    function mixColors(a, b, t) {
        return Qt.rgba(
            a.r + (b.r - a.r) * t,
            a.g + (b.g - a.g) * t,
            a.b + (b.b - a.b) * t,
            1
        )
    }

    readonly property color foreground: Shell.Theme.foreground
    readonly property color background: Shell.Theme.background
    readonly property color accent: Shell.Theme.accent
    readonly property color urgent: Shell.Theme.urgent
    readonly property color good: Shell.Theme.green
    readonly property color liked: Shell.Theme.red
    readonly property color border: Shell.Theme.accent
    readonly property color muted: Shell.Theme.muted
    readonly property color inactiveBorder: withOpacity(foreground, 0.25)
    readonly property color mantle: Shell.Theme.popups.background
    readonly property int fieldsetCornerRadius: Shell.Theme.cornerRadius
    readonly property color overlaySurface: Shell.Theme.popups.background
    readonly property string paletteKey: foreground + "|" + background + "|" + accent + "|" + good + "|" + liked + "|" + border + "|" + muted

    readonly property int motionFast: 120

    readonly property color fillAccentSubtle: withOpacity(accent, 0.14)
    readonly property color fillUrgentSubtle: withOpacity(urgent, 0.14)

    readonly property color foregroundGhost: withOpacity(foreground, 0.05)
    readonly property color foregroundWash: withOpacity(foreground, 0.06)
    readonly property color foregroundFaint: withOpacity(foreground, 0.08)
    readonly property color foregroundSubtle: withOpacity(foreground, 0.16)
    readonly property color foregroundTrack: withOpacity(foreground, 0.18)
    readonly property color foregroundDivider: withOpacity(foreground, 0.14)
    readonly property color foregroundBorder: withOpacity(foreground, 0.32)

    readonly property string fontFamily: Shell.Theme.font.family
    readonly property int fontPixelSize: Shell.Theme.font.body
    readonly property int fontSizeXs: Math.max(9, fontPixelSize - 2)
    readonly property int fontSizeS: Shell.Theme.font.bodySmall
    readonly property int fontSizeM: Shell.Theme.font.body
    readonly property int fontSizeL: Shell.Theme.font.subtitle
    readonly property int fontSize3xl: Shell.Theme.font.display
}

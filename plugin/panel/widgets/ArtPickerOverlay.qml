import QtQuick
import "../compat"

Column {
    id: root

    required property var view

    spacing: 8

    Cover {
        id: preview
        width: parent.width
        height: width
        corner: 8
        cached: false
        decodeSize: 600
        source: root.view.artSource()

        DropArea {
            anchors.fill: parent
            onDropped: function(dropEvent) {
                var raw = ""
                if (dropEvent.hasUrls && dropEvent.urls && dropEvent.urls.length)
                    raw = String(dropEvent.urls[0])
                else if (dropEvent.text)
                    raw = String(dropEvent.text)
                if (root.view.dropArt(raw))
                    dropEvent.accept(Qt.CopyAction)
            }
        }
    }
}

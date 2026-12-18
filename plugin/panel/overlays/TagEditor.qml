import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import "../compat"
import "../widgets"

Item {
    id: editor

    required property var view
    property bool confirmDelete: false

    function fileName(path) {
        var s = String(path || "")
        var i = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\"))
        return i >= 0 ? s.slice(i + 1) : s
    }

    function heading() {
        if (editor.view.tagAlbumEdit)
            return editor.view.tagScope || editor.view.tagAlbum || "album"
        if (editor.view.tagField)
            return editor.view.tagScope
        if (editor.view.tagMany)
            return editor.view.tagPaths.length + " tracks"
        return editor.view.tagTitle || fileName(editor.view.tagPath)
    }

    function fields() {
        if (editor.view.tagField === "artist" || editor.view.tagField === "album")
            return [fieldOnly, tagsField]
        if (editor.view.tagField)
            return [fieldOnly]
        if (editor.view.tagAlbumEdit)
            return [albumField, labelField, yearField, genreField, tagsField]
        if (editor.view.tagMany)
            return [albumField, yearField]
        return [titleField, artistField, albumField, labelField, yearField, genreField, tagsField]
    }

    function focusIndex(i) {
        var list = fields()
        var n = i
        if (n < 0)
            n = 0
        if (n >= list.length)
            n = list.length - 1
        list[n].grab()
        Qt.callLater(function() { editor.revealField(list[n]) })
    }

    function revealField(item) {
        if (!item)
            return
        var y = item.mapToItem(form, 0, 0).y
        var bottom = y + item.height
        var top = formScroll.contentY
        var viewBottom = top + formScroll.height
        if (y >= top && bottom <= viewBottom)
            return
        var maxY = Math.max(0, formScroll.contentHeight - formScroll.height)
        if (y < top)
            formScroll.contentY = Math.max(0, Math.min(maxY, y))
        else
            formScroll.contentY = Math.max(0, Math.min(maxY, bottom - formScroll.height))
    }

    readonly property bool showArt: view.tagField === "" && !view.tagMany && !view.tagAlbumEdit

    Rectangle {
        anchors.fill: parent
        color: Qt.rgba(0, 0, 0, 0.46)

        MouseArea {
            anchors.fill: parent
            onClicked: editor.view.closeMode()
        }
    }

    Rectangle {
        id: card
        width: Math.min(440, parent.width - 32)
        height: Math.min(parent.height - 40, form.implicitHeight + 36)
        anchors.centerIn: parent
        radius: 14
        clip: true
        color: Theme.overlaySurface
        border.width: 1
        border.color: Theme.foregroundFaint

        MouseArea {
            anchors.fill: parent
        }

        Flickable {
            id: formScroll
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.leftMargin: 18
            anchors.rightMargin: 36
            anchors.topMargin: 16
            anchors.bottomMargin: 16
            contentWidth: width
            contentHeight: form.implicitHeight
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                flickableDirection: Flickable.VerticalFlick

                ScrollBar.vertical: ScrollBar {
                    id: formBar
                    policy: ScrollBar.AsNeeded
                    visible: formScroll.contentHeight > formScroll.height + 1
                    implicitWidth: 7
                    leftPadding: 3
                    rightPadding: 1
                    minimumSize: 0.06
                    contentItem: Rectangle {
                        implicitWidth: 3
                        radius: width / 2
                        color: Theme.muted
                        opacity: formBar.active || formBar.hovered ? 0.9 : 0.35
                    }
                    background: Item {}
                }

            Column {
                id: form
                width: Math.max(0, formScroll.width - 12)
                spacing: 14
                onImplicitHeightChanged: {
                    var list = editor.fields()
                    var i = editor.view.tagFocus
                    if (i >= 0 && i < list.length && list[i].picksOpen)
                        editor.revealField(list[i])
                }

            Item {
                id: head
                visible: editor.showArt
                width: parent.width
                height: visible ? Math.max(artPick.height, metaCol.implicitHeight) : 0

                ArtPickerOverlay {
                    id: artPick
                    width: 132
                    height: 132
                    view: editor.view
                }
            }

            TagField {
                id: titleField
                visible: editor.showArt
                label: "title"
                index: 0
                view: editor.view
                value: editor.view.tagTitle
                onEdited: function(text) { if (editor.view.tagTitle !== text) editor.view.tagTitle = text }
            }
            TagField {
                id: artistField
                visible: editor.showArt
                label: "artist"
                index: 1
                view: editor.view
                value: editor.view.tagArtist
                onEdited: function(text) { if (editor.view.tagArtist !== text) editor.view.tagArtist = text }
            }

            Text {
                width: parent.width
                visible: editor.view.tagField !== "" || editor.view.tagMany || editor.view.tagAlbumEdit
                textFormat: Text.PlainText
                text: editor.heading()
                color: Theme.foreground
                font.family: Theme.fontFamily
                font.bold: true
                font.pixelSize: Theme.fontSizeL
                elide: Text.ElideRight
                wrapMode: Text.Wrap
                maximumLineCount: 2
            }

            TagField {
                id: fieldOnly
                visible: editor.view.tagField !== ""
                label: editor.view.tagField
                index: 0
                view: editor.view
                value: editor.view.tagFieldValue
                onEdited: function(text) { if (editor.view.tagFieldValue !== text) editor.view.tagFieldValue = text }
            }
            TagField {
                id: albumField
                visible: editor.view.tagField === ""
                label: "album"
                index: editor.view.tagAlbumEdit ? 0 : (editor.view.tagMany ? 0 : 2)
                view: editor.view
                value: editor.view.tagAlbum
                onEdited: function(text) { if (editor.view.tagAlbum !== text) editor.view.tagAlbum = text }
            }
            TagField {
                id: labelField
                visible: editor.view.tagField === "" && !editor.view.tagMany
                label: "label"
                index: editor.view.tagAlbumEdit ? 1 : 3
                view: editor.view
                value: editor.view.tagLabel
                onEdited: function(text) { if (editor.view.tagLabel !== text) editor.view.tagLabel = text }
            }
            Item {
                id: metaSlot
                visible: !editor.showArt && metaCol.implicitHeight > 0
                width: parent.width
                height: visible ? metaCol.implicitHeight : 0
            }
            Row {
                width: parent.width
                spacing: 6

                Rectangle {
                    id: openBtn
                    visible: editor.showArt
                    width: visible ? folderText.implicitWidth + 20 : 0
                    height: 32
                    radius: 8
                    color: folderArea.containsMouse ? Theme.foregroundSubtle : Theme.foregroundFaint

                    Text {
                        id: folderText
                        anchors.centerIn: parent
                        textFormat: Text.PlainText
                        text: "Open"
                        color: Theme.foreground
                        font.family: Theme.fontFamily
                        font.pixelSize: Theme.fontSizeS
                    }

                    MouseArea {
                        id: folderArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: editor.view.openTrackFolder()
                    }
                }

                Rectangle {
                    id: deleteBtn
                    visible: editor.showArt
                    width: visible ? deleteText.implicitWidth + 20 : 0
                    height: 32
                    radius: 8
                    color: editor.confirmDelete
                        ? (deleteArea.containsMouse ? Theme.mixColors(Theme.liked, Theme.foreground, 0.18) : Theme.liked)
                        : (deleteArea.containsMouse ? Theme.foregroundSubtle : Theme.fillUrgentSubtle)

                    Text {
                        id: deleteText
                        anchors.centerIn: parent
                        textFormat: Text.PlainText
                        text: editor.confirmDelete ? "Delete?" : "Delete"
                        color: editor.confirmDelete ? Theme.background : Theme.liked
                        font.family: Theme.fontFamily
                        font.bold: editor.confirmDelete
                        font.pixelSize: Theme.fontSizeS
                    }

                    MouseArea {
                        id: deleteArea
                        anchors.fill: parent
                        enabled: !editor.view.tagBusy
                        hoverEnabled: true
                        cursorShape: enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
                        onClicked: {
                            if (!editor.confirmDelete) {
                                editor.confirmDelete = true
                                return
                            }
                            editor.confirmDelete = false
                            editor.view.deleteTrack()
                        }
                    }
                }

                Item {
                    height: 32
                    width: {
                        var gaps = openBtn.visible ? 3 : 1
                        return Math.max(0, parent.width - openBtn.width - deleteBtn.width - saveBtn.width - parent.spacing * gaps)
                    }
                }

                Rectangle {
                    id: saveBtn
                    width: saveText.implicitWidth + 20
                    height: 32
                    radius: 8
                    color: editor.view.tagBusy ? Theme.foregroundFaint : Theme.good

                    Text {
                        id: saveText
                        anchors.centerIn: parent
                        textFormat: Text.PlainText
                        text: editor.view.tagBusy ? "saving" : "Save"
                        color: Theme.background
                        font.family: Theme.fontFamily
                        font.bold: true
                        font.pixelSize: Theme.fontSizeS
                    }

                    MouseArea {
                        anchors.fill: parent
                        enabled: !editor.view.tagBusy
                        cursorShape: Qt.PointingHandCursor
                        onClicked: editor.view.saveTags()
                    }
                }
            }
            }
        }

        Column {
            id: metaCol
            parent: editor.showArt ? head : metaSlot
            x: editor.showArt ? artPick.width + 14 : 0
            y: editor.showArt ? Math.max(0, (artPick.height - implicitHeight) / 2) : 0
            width: editor.showArt ? Math.max(0, head.width - artPick.width - 14) : metaSlot.width
            spacing: 10

            TagField {
                id: yearField
                visible: editor.view.tagField === ""
                pill: true
                label: "year"
                choiceKind: "year"
                index: editor.view.tagAlbumEdit ? 2 : (editor.view.tagMany ? 1 : 4)
                view: editor.view
                value: editor.view.tagYear
                onEdited: function(text) { if (editor.view.tagYear !== text) editor.view.tagYear = text }
            }
            TagField {
                id: genreField
                visible: editor.view.tagField === "" && !editor.view.tagMany
                pill: true
                label: "genre"
                suggest: true
                choiceKind: "genre"
                index: editor.view.tagAlbumEdit ? 3 : 5
                view: editor.view
                value: editor.view.tagGenre
                onEdited: function(text) { if (editor.view.tagGenre !== text) editor.view.tagGenre = text }
            }
            TagField {
                id: tagsField
                visible: editor.view.tagField === "artist" || editor.view.tagField === "album" || (editor.view.tagField === "" && !editor.view.tagMany)
                pill: true
                label: "tag"
                suggest: true
                index: editor.view.tagAlbumEdit ? 4 : ((editor.view.tagField === "artist" || editor.view.tagField === "album") ? 1 : 6)
                view: editor.view
                value: editor.view.tagTags
                onEdited: function(text) { if (editor.view.tagTags !== text) editor.view.tagTags = text }
            }
            Text {
                visible: editor.showArt && text !== ""
                width: parent.width
                textFormat: Text.PlainText
                text: editor.fileName(editor.view.tagPath)
                color: Theme.muted
                font.family: Theme.fontFamily
                font.pixelSize: Theme.fontSizeXs
                elide: Text.ElideMiddle
                wrapMode: Text.NoWrap
            }
        }

        Text {
            anchors.top: parent.top
            anchors.right: parent.right
            anchors.margins: 8
            z: 2
            width: 28
            height: 28
            horizontalAlignment: Text.AlignHCenter
            verticalAlignment: Text.AlignVCenter
            textFormat: Text.PlainText
            text: "×"
            color: closeArea.containsMouse ? Theme.foreground : Theme.muted
            font.family: Theme.fontFamily
            font.pixelSize: Theme.fontSizeL

            MouseArea {
                id: closeArea
                anchors.fill: parent
                anchors.margins: -6
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: editor.view.closeMode()
            }
        }
    }

    component TagField: Column {
        id: field
        property string label: ""
        property int index: 0
        property string value: ""
        property bool suggest: false
        property bool pill: false
        property bool pillOpen: false
        property int pillIndex: -1
        property string choiceKind: "tags"
        property bool syncing: false
        property bool picksOpen: false
        property var view: null
        signal edited(string text)

        function tokens() {
            var parts = String(value || "").split(/[;,]/)
            var out = []
            for (var i = 0; i < parts.length; i++) {
                var name = parts[i].replace(/^\s+|\s+$/g, "")
                if (name)
                    out.push(name)
            }
            return out
        }

        function chosenKeys() {
            var parts = String((pill && choiceKind === "tags") ? tokens().concat(pillOpen ? [input.text] : []).join(";") : input.text).split(/[;,]/)
            var keys = {}
            for (var i = 0; i < parts.length; i++) {
                var name = parts[i].replace(/^\s+|\s+$/g, "")
                if (name)
                    keys[name.toLowerCase()] = true
            }
            return keys
        }

        function suggestChoices() {
            if (!suggest || !view)
                return []
            if (choiceKind === "genre") {
                if (!view.genreChoices)
                    return []
                var current = String(input.text || "").replace(/^\s+|\s+$/g, "").toLowerCase()
                var genres = view.genreChoices()
                var genreOut = []
                for (var g = 0; g < genres.length; g++) {
                    if (String(genres[g] || "").toLowerCase() !== current)
                        genreOut.push(genres[g])
                }
                return genreOut
            }
            if (!view.tagChoices)
                return []
            var have = chosenKeys()
            var all = view.tagChoices()
            var out = []
            for (var i = 0; i < all.length; i++) {
                if (!have[String(all[i] || "").toLowerCase()])
                    out.push(all[i])
            }
            return out
        }

        function addTag(name) {
            name = String(name || "").replace(/^\s+|\s+$/g, "")
            if (!name)
                return
            if (choiceKind === "genre") {
                syncing = true
                input.text = name
                syncing = false
                edited(name)
                picksOpen = false
                pillOpen = false
                return
            }
            if (pill && choiceKind === "tags") {
                if (chosenKeys()[name.toLowerCase()])
                    return
                var have = tokens()
                have.push(name)
                edited(have.join("; "))
                syncing = true
                input.text = ""
                syncing = false
                pillIndex = -1
                pillOpen = true
                picksOpen = true
                input.forceActiveFocus()
                return
            }
            if (chosenKeys()[name.toLowerCase()])
                return
            var parts = String(input.text || "").split(/[;,]/)
            var kept = []
            for (var i = 0; i < parts.length; i++) {
                var bit = parts[i].replace(/^\s+|\s+$/g, "")
                if (bit)
                    kept.push(bit)
            }
            kept.push(name)
            var next = kept.join("; ")
            syncing = true
            input.text = next
            syncing = false
            edited(next)
            picksOpen = true
            input.forceActiveFocus()
        }

        function openPill(index) {
            pillIndex = index
            pillOpen = true
            var list = tokens()
            syncing = true
            input.text = choiceKind === "tags"
                ? (index >= 0 && index < list.length ? list[index] : "")
                : String(value || "")
            syncing = false
            Qt.callLater(function() {
                input.forceActiveFocus()
                input.selectAll()
            })
        }

        function commitPill() {
            if (!pillOpen)
                return
            var draft = String(input.text || "").replace(/^\s+|\s+$/g, "")
            if (choiceKind === "tags") {
                var list = tokens()
                if (pillIndex >= 0 && pillIndex < list.length) {
                    if (draft)
                        list[pillIndex] = draft
                    else
                        list.splice(pillIndex, 1)
                } else if (draft) {
                    var exists = false
                    for (var n = 0; n < list.length; n++) {
                        if (list[n].toLowerCase() === draft.toLowerCase())
                            exists = true
                    }
                    if (!exists)
                        list.push(draft)
                }
                edited(list.join("; "))
            } else {
                edited(draft)
            }
            pillOpen = false
            picksOpen = false
        }

        width: parent.width
        spacing: 6

        Text {
            visible: !field.pill
            textFormat: Text.PlainText
            text: field.label
            color: field.view && field.view.tagFocus === field.index ? Theme.foreground : Theme.muted
            font.family: Theme.fontFamily
            font.pixelSize: Theme.fontSizeS
        }

        Row {
            id: line
            width: parent.width
            spacing: field.pill ? 8 : 0

            Item {
                id: lineLabel
                visible: field.pill
                width: visible ? Math.max(lineLabelText.implicitWidth, labelGauge.implicitWidth) : 0
                height: control.height

                Text {
                    id: labelGauge
                    visible: false
                    text: "genre"
                    font.family: Theme.fontFamily
                    font.pixelSize: Theme.fontSizeS
                }

                Text {
                    id: lineLabelText
                    anchors.verticalCenter: parent.verticalCenter
                    textFormat: Text.PlainText
                    text: field.label
                    color: field.view && field.view.tagFocus === field.index ? Theme.foreground : Theme.muted
                    font.family: Theme.fontFamily
                    font.pixelSize: Theme.fontSizeS
                }
            }

            Item {
                id: control
                width: Math.max(0, line.width - lineLabel.width - line.spacing)
                height: field.pill && !field.pillOpen ? Math.max(22, pillFlow.implicitHeight) : inputBox.height

                Flow {
                    id: pillFlow
                    visible: field.pill && !field.pillOpen
                    width: parent.width
                    spacing: 6

                    Repeater {
                        model: {
                            if (field.choiceKind === "tags")
                                return field.tokens()
                            var shown = String(field.value || "").replace(/^\s+|\s+$/g, "")
                            return [shown || "add"]
                        }

                        delegate: Chip {
                            required property var modelData
                            required property int index
                            text: String(modelData)
                            onActivated: field.openPill(field.choiceKind === "tags" ? index : 0)
                        }
                    }

                    Chip {
                        visible: field.choiceKind === "tags"
                        text: "+"
                        onActivated: field.openPill(-1)
                    }
                }

                Rectangle {
                    id: inputBox
                    visible: !field.pill || field.pillOpen
                    width: parent.width
                    height: visible ? 36 : 0
                    radius: field.pill ? 18 : 8
                    color: Theme.foregroundFaint
                    border.width: field.view && field.view.tagFocus === field.index ? 1 : 0
                    border.color: Theme.border

                    TextInput {
                        id: input
                        anchors.fill: parent
                        anchors.leftMargin: 10
                        anchors.rightMargin: 10
                        verticalAlignment: TextInput.AlignVCenter
                        color: Theme.foreground
                        font.family: Theme.fontFamily
                        font.pixelSize: Theme.fontSizeM
                        clip: true
                        selectByMouse: true
                        selectionColor: Theme.good
                        selectedTextColor: Theme.background
                        onTextChanged: {
                            if (field.syncing || field.pill)
                                return
                            field.edited(text)
                        }
                        onActiveFocusChanged: {
                            if (!field.view)
                                return
                            field.view.textCapture = activeFocus
                            if (activeFocus) {
                                field.picksOpen = true
                                if (field.choiceKind === "genre" && field.view.prefetchIndex)
                                    field.view.prefetchIndex("genre")
                                field.view.tagFocus = field.index
                            } else {
                                pickClose.restart()
                            }
                        }
                        Keys.priority: Keys.BeforeItem
                        Keys.onPressed: function(event) {
                            if (field.pill && (event.key === Qt.Key_Return || event.key === Qt.Key_Enter)) {
                                field.commitPill()
                                event.accepted = true
                                return
                            }
                            if (field.view && field.view.dispatch(event))
                                event.accepted = true
                        }
                    }
                }
            }
        }

        Flickable {
            id: tagPick
            visible: field.suggest && field.picksOpen && tagPick.picks.length > 0
            width: parent.width
            height: visible ? Math.min(tagPick.contentHeight, 132) : 0
            contentHeight: pickFlow.implicitHeight
            clip: true
            boundsBehavior: Flickable.StopAtBounds

            readonly property var picks: {
                var listed = field.view ? field.view.playlists : null
                var genres = field.view ? field.view.indexCache : null
                var typed = input.text
                return listed !== undefined && genres !== undefined && typed !== undefined ? field.suggestChoices() : []
            }

            MouseArea {
                id: pickHover
                anchors.fill: parent
                hoverEnabled: true
                z: 0
                onPressed: function(mouse) { mouse.accepted = false }
            }

            Flow {
                id: pickFlow
                width: tagPick.width
                spacing: 6
                z: 1

                Repeater {
                    model: tagPick.picks

                    delegate: Rectangle {
                        required property var modelData
                        width: pickText.implicitWidth + 16
                        height: 24
                        radius: height / 2
                        color: pickArea.containsMouse ? Theme.foregroundSubtle : Theme.foregroundFaint

                        Text {
                            id: pickText
                            anchors.centerIn: parent
                            textFormat: Text.PlainText
                            text: String(modelData)
                            color: Theme.foreground
                            font.family: Theme.fontFamily
                            font.pixelSize: Theme.fontSizeS
                        }

                        MouseArea {
                            id: pickArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: field.addTag(modelData)
                        }
                    }
                }
            }
        }

        Timer {
            id: pickClose
            interval: 180
            onTriggered: {
                if (pickHover.containsMouse || input.activeFocus)
                    return
                field.picksOpen = false
                if (field.pill && field.pillOpen)
                    field.commitPill()
            }
        }

        function grab() {
            if (pill)
                openPill(choiceKind === "tags" ? -1 : 0)
            else
                input.forceActiveFocus()
        }

        onValueChanged: {
            if (input.text === value)
                return
            if (input.activeFocus && input.text !== "")
                return
            syncing = true
            input.text = value
            syncing = false
        }

        Component.onCompleted: {
            syncing = true
            input.text = value
            syncing = false
        }
    }

    Connections {
        target: view
        function onModeChanged() {
            editor.confirmDelete = false
            formScroll.contentY = 0
            if (view.mode === "tags")
                Qt.callLater(function() { editor.focusIndex(view.tagFocus) })
        }
        function onTagFocusChanged() {
            editor.confirmDelete = false
            if (view.mode === "tags")
                editor.focusIndex(view.tagFocus)
        }
    }
}

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtQuick.Templates as T

import Trestle

// Walks a new person through setting Trestle up: the runner, Claude Code, and runners on other
// computers. Each step shows its live state, so a computer that's set up already has nothing left
// to do. A fixed size, so a tiling window manager floats it.
Window {
    id: window

    required property AppSession session
    readonly property RunnersStore runners: session.runners
    readonly property LocalRunnerService service: session.localRunner
    readonly property RunnerLink local: runners.local
    // Whether the person chose to follow sessions on another computer's runner instead of this
    // computer's, which leaves this one's off until it's turned on in Settings.
    property bool usesOtherRunner: false

    readonly property bool runnerIsReady: service.state === LocalRunnerService.On && local.isConnected
    readonly property bool isSetUp: usesOtherRunner ? runners.hasPaired : runnerIsReady && claudeStep.isReady
    readonly property string pairedSummary: runners.hasPaired ? qsTr("Paired with %1.").arg(runners.pairedNames) : ""
    readonly property int fixedWidth: 620
    readonly property int fittedHeight: Math.min(page.implicitHeight + 56, Screen.desktopAvailableHeight - 80)

    // What the current step offers, which has the keyboard so Space or Return goes through the steps.
    readonly property T.AbstractButton nextButton: [turnOnButton, findRunnerButton, claudeStep.nextButton, usesOtherRunner ? pairButton : null, startButton].find(button => button?.visible && button.enabled) ?? null

    // A control the person moved to keeps the keyboard, so a step that finishes meanwhile doesn't
    // change what the next key does.
    function focusNextButton() {
        const isControl = activeFocusItem instanceof T.AbstractButton || activeFocusItem instanceof TextInput;
        // A button keeps the keyboard after its step hides it.
        if (nextButton !== null && !(isControl && activeFocusItem.visible)) {
            nextButton.forceActiveFocus(Qt.TabFocusReason);
        }
    }

    // A held key goes on repeating as the next step's button takes the keyboard.
    function pressFocusedButton(event: KeyEvent) {
        const button = activeFocusItem as T.AbstractButton;
        if (button !== null && !event.isAutoRepeat) {
            button.click();
        }
    }

    onNextButtonChanged: Qt.callLater(focusNextButton)

    function pair() {
        (addRunnerSheet.createObject(window.contentItem) as AddRunnerSheet).open();
    }

    width: fixedWidth
    height: fittedHeight
    minimumWidth: fixedWidth
    maximumWidth: fixedWidth
    minimumHeight: fittedHeight
    maximumHeight: fittedHeight
    title: qsTr("Welcome to Trestle")
    color: Theme.window
    flags: Qt.Dialog

    // Controls made after the window opens, such as a login's steps, otherwise take Qt Quick's light
    // system palette.
    palette.window: Theme.window
    // Text colors are set a group at a time, since `palette.text` alone would replace the disabled one.
    palette.active.windowText: Theme.text
    palette.inactive.windowText: Theme.text
    palette.disabled.windowText: Theme.tertiaryText
    palette.base: Theme.content
    palette.active.text: Theme.text
    palette.inactive.text: Theme.text
    palette.disabled.text: Theme.tertiaryText
    palette.button: Theme.fill
    palette.active.buttonText: Theme.text
    palette.inactive.buttonText: Theme.text
    palette.disabled.buttonText: Theme.tertiaryText
    palette.highlight: Theme.accent
    palette.highlightedText: Theme.accentText
    palette.placeholderText: Theme.tertiaryText

    onActiveChanged: {
        if (active) {
            service.refresh();
        }
    }

    Shortcut {
        sequences: [StandardKey.Close]
        onActivated: window.close()
    }

    Component {
        id: addRunnerSheet

        AddRunnerSheet {
            runners: window.runners
        }
    }

    ScrollView {
        id: scroll

        anchors.fill: parent
        contentWidth: availableWidth

        Item {
            implicitWidth: scroll.availableWidth
            implicitHeight: page.implicitHeight + 56

            ColumnLayout {
                id: page

                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.margins: 28
                spacing: 12
                Keys.onReturnPressed: event => window.pressFocusedButton(event)
                Keys.onEnterPressed: event => window.pressFocusedButton(event)

                RowLayout {
                    Layout.fillWidth: true
                    Layout.bottomMargin: 8
                    spacing: 14

                    Image {
                        Layout.preferredWidth: 56
                        Layout.preferredHeight: 56
                        source: "qrc:/trestle.svg"
                        sourceSize: Qt.size(56 * Screen.devicePixelRatio, 56 * Screen.devicePixelRatio)
                    }

                    TwoLines {
                        first: qsTr("Welcome to Trestle")
                        second: qsTr("Trestle runs your Claude Code sessions in the background, on this computer and your others, and you follow them from here or from your phone.")
                    }
                }

                FirstRunStep {
                    number: 1
                    title: qsTr("Run the runner at login")
                    progress: window.usesOtherRunner ? FirstRunStep.Skipped : window.runnerIsReady ? FirstRunStep.Done : FirstRunStep.Current

                    Label {
                        Layout.fillWidth: true
                        text: {
                            if (window.usesOtherRunner) {
                                return qsTr("Skipped. Sessions run on another computer’s runner. Turn this computer’s on later from its page in Settings.");
                            }
                            switch (window.service.state) {
                            case LocalRunnerService.Off:
                                return qsTr("The runner keeps sessions going in the background, even while Trestle is closed, and starts with this computer.");
                            case LocalRunnerService.On:
                                return window.local.isConnected ? qsTr("On, and Trestle is connected to it.") : qsTr("Connecting to the runner…");
                            default:
                                return window.service.summary;
                            }
                        }
                        color: Theme.secondaryText
                        wrapMode: Text.Wrap
                    }

                    RowLayout {
                        visible: !window.usesOtherRunner && !window.runnerIsReady
                        spacing: 8

                        Button {
                            id: turnOnButton

                            visible: window.service.state === LocalRunnerService.Off || window.service.state === LocalRunnerService.Stopped
                            enabled: !window.service.isInstalling
                            text: qsTr("Turn On")
                            highlighted: true
                            onClicked: window.service.install()
                        }

                        Button {
                            id: findRunnerButton

                            visible: window.service.state === LocalRunnerService.MissingCommand
                            text: qsTr("Check Again")
                            onClicked: window.service.refresh()
                        }

                        Button {
                            enabled: !window.service.isInstalling
                            text: qsTr("Skip, and Use Another Computer’s Runner")
                            onClicked: window.usesOtherRunner = true
                        }

                        BusyIndicator {
                            Layout.preferredWidth: 24
                            Layout.preferredHeight: 24
                            visible: window.service.isInstalling
                        }
                    }

                    Button {
                        visible: window.usesOtherRunner
                        text: qsTr("Use This Computer’s Runner Instead")
                        onClicked: window.usesOtherRunner = false
                    }

                    FailureLabel {
                        text: window.usesOtherRunner ? "" : window.service.failure
                    }
                }

                ClaudeCodeStep {
                    id: claudeStep

                    visible: !window.usesOtherRunner
                    number: 2
                    link: window.local
                    isReachable: window.runnerIsReady
                }

                FirstRunStep {
                    number: window.usesOtherRunner ? 2 : 3
                    title: window.usesOtherRunner ? qsTr("Pair with a runner") : qsTr("Optional: a runner on another computer")
                    progress: window.runners.hasPaired ? FirstRunStep.Done : window.usesOtherRunner || window.runnerIsReady ? FirstRunStep.Current : FirstRunStep.Waiting

                    Label {
                        Layout.fillWidth: true
                        text: {
                            if (window.pairedSummary !== "") {
                                return window.pairedSummary;
                            }
                            return window.usesOtherRunner ? qsTr("On a computer whose runner is on, open a pairing window: Pair a Device in Trestle there, or trestle pair in its terminal. Then paste its code here.") : qsTr("Follow sessions on another computer too, such as a server.");
                        }
                        textFormat: Text.PlainText
                        color: Theme.secondaryText
                        wrapMode: Text.Wrap
                    }

                    Button {
                        id: pairButton

                        text: window.runners.hasPaired ? qsTr("Pair Another…") : qsTr("Pair…")
                        highlighted: window.usesOtherRunner && !window.runners.hasPaired
                        onClicked: window.pair()
                    }
                }

                FirstRunStep {
                    number: window.usesOtherRunner ? 3 : 4
                    title: qsTr("Start a session")
                    progress: window.isSetUp ? FirstRunStep.Current : FirstRunStep.Waiting

                    Label {
                        Layout.fillWidth: true
                        text: qsTr("Choose a folder and tell Claude what to do in it.")
                        color: Theme.secondaryText
                        wrapMode: Text.Wrap
                    }

                    Button {
                        id: startButton

                        text: qsTr("Start a Session")
                        highlighted: true
                        onClicked: {
                            window.session.firstRun.finish();
                            window.close();
                            window.session.tabs.newSession(window.usesOtherRunner ? window.runners.firstPairedId : window.local.linkId, "");
                        }
                    }
                }

                Button {
                    Layout.alignment: Qt.AlignRight
                    Layout.topMargin: 4
                    text: window.isSetUp ? qsTr("Done") : qsTr("Set Up Later")
                    onClicked: {
                        window.session.firstRun.finish();
                        window.close();
                    }
                }
            }
        }
    }
}

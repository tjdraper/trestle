pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtQuick.Templates as T

import Trestle

// Claude Code on this computer's runner, from its line's state (§5 of the plan): installed, new
// enough, and logged in, with what fixes whichever isn't.
FirstRunStep {
    id: step

    required property RunnerLink link
    // Whether the runner step before it is done, without which there's nothing to check.
    required property bool isReachable

    // The Claude line, or the runner's first line should it ship without one.
    readonly property var line: isReachable ? (link.lines.find(line => line.lineId === "claude") ?? link.lines[0] ?? null) : null
    readonly property bool needsLogin: line?.needsLogin ?? false
    readonly property bool isRunning: line?.isRunning ?? false
    readonly property bool isReady: isRunning && !needsLogin
    readonly property bool isCrashed: line?.isCrashed ?? false
    readonly property bool isMissing: line?.isHarnessMissing ?? false
    readonly property bool isTooOld: line?.isHarnessTooOld ?? false
    // A login that just ended stays until the person is done with it.
    readonly property bool showsLogin: isReachable && link.login !== null

    readonly property T.AbstractButton nextButton: [logInButton, loginSteps.doneButton, installButton, checkButton].find(button => button?.visible) ?? null

    readonly property string explanation: {
        if (!isReachable) {
            return qsTr("Trestle runs your installed Claude Code, with your own login and settings.");
        }
        if (isMissing) {
            if (line.loginShellFailed) {
                return qsTr("The runner couldn’t read your login shell’s PATH, so it can’t find Claude Code. Check that your login shell starts without asking anything.");
            }
            if (line.loginShell !== "") {
                return qsTr("Claude Code wasn’t found on the PATH %1 sets up at login, or where its installer puts it. Install it, or add its folder to %1’s PATH in a file %1 reads at login.").arg(line.loginShell);
            }
            return qsTr("Claude Code wasn’t found on this computer. Install it, and Trestle checks again.");
        }
        if (isTooOld) {
            return qsTr("Trestle needs Claude Code %1 or later, and this computer has %2. Run claude update in a terminal, or update it with your package manager.").arg(line.harnessMinimum).arg(line.harnessVersion === "" ? qsTr("an older one") : line.harnessVersion);
        }
        if (isCrashed) {
            return qsTr("Claude Code’s agent keeps crashing on this computer. Trestle tries again when a session starts.");
        }
        if (needsLogin) {
            return qsTr("Log in to Claude Code, and sessions on this computer use that login.");
        }
        return isRunning ? line.summary : qsTr("Checking Claude Code…");
    }

    title: qsTr("Claude Code")
    progress: !isReachable ? FirstRunStep.Waiting : isReady ? FirstRunStep.Done : FirstRunStep.Current

    // The runner checks again each time its lines are listed, so installing or updating Claude Code
    // shows here without a click.
    Timer {
        interval: 5000
        repeat: true
        running: step.visible && (step.isMissing || step.isTooOld)
        onTriggered: step.link.recheckLines()
    }

    Label {
        Layout.fillWidth: true
        visible: !step.showsLogin
        text: step.explanation
        textFormat: Text.PlainText
        color: step.isCrashed ? Theme.orange : Theme.secondaryText
        wrapMode: Text.Wrap
    }

    RowLayout {
        visible: step.isMissing || step.isTooOld
        spacing: 8

        Button {
            id: installButton

            visible: step.isMissing && !step.line?.loginShellFailed
            text: qsTr("Install Claude Code…")
            onClicked: Qt.openUrlExternally("https://code.claude.com/docs/en/setup")
        }

        Button {
            id: checkButton

            text: qsTr("Check Again")
            onClicked: step.link.recheckLines()
        }
    }

    Button {
        id: logInButton

        visible: step.needsLogin && !step.showsLogin
        text: qsTr("Log In…")
        highlighted: true
        onClicked: step.link.startLogin(step.line.lineId)
    }

    LineLoginSteps {
        id: loginSteps

        Layout.fillWidth: true
        visible: step.showsLogin
        link: step.link
    }

    FailureLabel {
        text: step.isReachable ? step.link.loginFailure : ""
    }
}

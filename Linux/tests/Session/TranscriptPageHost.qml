import QtQuick
import QtWebChannel
import QtWebEngine

WebEngineView {
    id: page
    property var source
    property var port
    // The transcript's page unless it names another.
    property url address
    readonly property string loaded: address.toString() !== "" ? address.toString() : source.url.toString()
    property var results: ({})
    property var navigations: []
    width: 600
    height: 400
    property WebEngineProfilePrototype prototype: WebEngineProfilePrototype {}
    webChannel: WebChannel { id: channel }
    function start() {
        const made = prototype.instance();
        source.install(made);
        profile = made;
        channel.registerObject("port", port);
        const host = WebEngine.script();
        host.injectionPoint = WebEngineScript.DocumentCreation;
        host.worldId = WebEngineScript.MainWorld;
        host.sourceCode = source.hostScript;
        userScripts.insert(host);
        url = loaded;
    }
    function run(script) { runJavaScript(script); }
    function ask(name, script) {
        runJavaScript(script, answer => { const all = results; all[name] = String(answer); results = all; });
    }
    onNavigationRequested: request => {
        if (request.url.toString() !== loaded) {
            navigations = navigations.concat(request.url.toString());
            request.reject();
        }
    }
}

import Foundation

/// Lets the TUI use the app's pairings. They're in a keychain group that only a program with an
/// Apple profile can read, which has to be in an app of its own, so `trestle` starts this, and this
/// starts `trestle` again with a socket to ask on.
@main
enum TerminalKeys {
    static func main() async {
        // Writing to a TUI that has quit fails instead of ending this before it can pass on the exit code.
        signal(SIGPIPE, SIG_IGN)
        do {
            let interface = try TerminalInterface()
            let requests = KeyRequests(person: AccountOwner(), store: DeviceKeychain())
            let socket = FileHandle(fileDescriptor: interface.socket, closeOnDealloc: true)
            var received = Data()
            while true {
                let more = socket.availableData
                if more.isEmpty { break }
                received.append(more)
                while let end = received.firstIndex(of: UInt8(ascii: "\n")) {
                    let line = Data(received[..<end])
                    received = Data(received[received.index(after: end)...])
                    try? socket.write(contentsOf: await requests.answer(line))
                }
            }
            exit(interface.exitCode())
        } catch {
            let problem = "trestle: the terminal interface couldn't start (\(error)). Reinstalling Trestle may fix it.\n"
            FileHandle.standardError.write(Data(problem.utf8))
            exit(1)
        }
    }
}

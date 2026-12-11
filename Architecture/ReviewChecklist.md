# Architecture Review Checklist

- Does this change improve or preserve locality of behavior?
- Is the code grouped by user flow or use case rather than by technical concern?
- Did we keep related UI, state, and behavior close together?
- Was a new abstraction introduced because it represents a real feature boundary rather than generic reuse pressure?
- Should this code remain feature-local instead of moving to `Shared/`?
- Did we avoid creating or expanding vague buckets such as `Services`, `Managers`, `Helpers`, or `Utilities`?
- If a large file was touched, did we consider extracting one or more small named collaborators instead of extending the file?
- Are the names concrete and role-based, such as `Workflow`, `Coordinator`, `Navigator`, `Store`, `Factory`, `Resolver`, `Builder`, or `Runner`?
- If code was promoted upward, does at least one other distinct flow clearly need it?
- Does the resulting structure make the feature easier to understand by reading a small nearby cluster of files?

## Trestle

- Does Trestle keep a copy of anything the harness owns, such as a transcript, a setting, or a login?
- If the protocol changed, did the spec and the fixtures in `Protocol/` change with it?
- Does the Linux build of `trestle` still build with `CGO_ENABLED=0`?

## Security

- Does this make anything reachable without authentication, or on an address the user didn't turn on?
- Could anything but a person answer a permission request or form, or switch a session to a more permissive mode?
- Could content in the transcript run script, load from the network, or act for the user?
- Could a secret, token, pairing code, prompt, or path end up in a log, a response, an error message, or a plaintext file?
- Is it still safe if the runner's port is open to the internet?
- Does each refusal it adds have a test?
- Does it add any bypass, even one meant only for testing or Debug builds?

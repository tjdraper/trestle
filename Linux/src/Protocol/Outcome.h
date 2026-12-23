#pragma once

#include <QJsonValue>
#include <QString>

#include <utility>
#include <variant>

// Why something asked of a runner didn't happen.
struct Failure {
    enum class Kind : quint8 {
        // The runner answered with an error, in `code`, `message`, and `data` (spec §14).
        Refused,
        // The connection closed, or was never made.
        Closed,
        // None of the runner's addresses answered.
        Unreachable,
        // The runner showed a key other than the one paired with, so nothing was sent (spec §4).
        WrongKey,
        // The runner answered `hello` with a protocol version this client doesn't speak, in `code`.
        UnsupportedVersion,
        // The runner sent something that isn't the protocol.
        Malformed,
        // This device couldn't make or use its own key.
        DeviceKey,
        // The desktop's keyring couldn't keep the pairing.
        Keyring,
        // The account password a person gave is wrong.
        Password,
        // The computer can't check an account password.
        PasswordCheck,
    };

    Kind kind = Kind::Closed;
    int code = 0;
    // A short sentence for a person, from the runner.
    QString message;
    QJsonValue data;

    [[nodiscard]] bool isRefusal(int refusal) const { return kind == Kind::Refused && code == refusal; }
};

// The runner's error codes the app acts on (spec §14). Any other is a general failure.
namespace ErrorCode {
inline constexpr int methodNotFound = -32601;
inline constexpr int invalidParams = -32602;
inline constexpr int unsupportedVersion = 1000;
inline constexpr int signInFailed = 1002;
inline constexpr int notFound = 1010;
inline constexpr int heldByTerminal = 1012;
inline constexpr int alreadyAnswered = 1013;
inline constexpr int loginRequired = 1023;
inline constexpr int harnessUpdateFailed = 1025;
inline constexpr int fileUnreadable = 1031;
} // namespace ErrorCode

// What was asked for, or why it didn't happen.
template <typename T> class Outcome {
public:
    // Both implicit, so a function returns either as it is.
    Outcome(T value) : m_result(std::move(value)) {}           // NOLINT(misc-explicit-constructor)
    Outcome(Failure failure) : m_result(std::move(failure)) {} // NOLINT(misc-explicit-constructor)

    [[nodiscard]] bool succeeded() const { return std::holds_alternative<T>(m_result); }
    [[nodiscard]] const T& value() const { return std::get<T>(m_result); }
    [[nodiscard]] const Failure& failure() const { return std::get<Failure>(m_result); }

private:
    std::variant<T, Failure> m_result;
};
